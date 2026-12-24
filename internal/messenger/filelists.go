package messenger

import (
	"context"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The files and links a person may look through, as Slack's files.list
// (in a conversation, by a person, of kinds — images, videos, pdfs —
// count a page, page from 1) and a conversation's links for its "파일 및
// 링크" tab (conversations.links — the Web API has no method for it; this one's
// name and shape are ours).

// fileKinds are files.list's types, and the kinds a search names (type:), as
// the mimetypes they start with: the Web API's spaces (canvases), snippets,
// images, gdocs, zips and pdfs, and those the screens pick by.
var fileKinds = map[string][]string{
	"canvas": {store.CanvasMimetype}, "canvases": {store.CanvasMimetype}, "spaces": {store.CanvasMimetype},
	"list": {store.ListMimetype}, "lists": {store.ListMimetype},
	"snippets": {"text/", "application/json", "application/javascript", "application/xml", "application/x-sh", "application/x-httpd-php", "application/sql"},
	"zips":     {"application/zip", "application/x-zip", "application/gzip", "application/x-gzip", "application/x-tar", "application/x-7z", "application/vnd.rar", "application/x-rar", "application/x-bzip"},
	"gdocs":    {"application/vnd.google-apps"},
	"documents": {"application/msword", "application/vnd.openxmlformats-officedocument.wordprocessingml", "application/vnd.oasis.opendocument.text",
		"application/rtf", "text/rtf", "application/x-hwp", "application/vnd.hancom", "application/haansoft"},
	"images": {"image/"}, "videos": {"video/"}, "pdfs": {"application/pdf"}, "audio": {"audio/"}, "emails": {"message/rfc822"},
	"spreadsheets": {"text/csv", "application/vnd.ms-excel", "application/vnd.openxmlformats-officedocument.spreadsheetml",
		"application/vnd.oasis.opendocument.spreadsheet"},
	"presentations": {"application/vnd.ms-powerpoint", "application/vnd.openxmlformats-officedocument.presentationml",
		"application/vnd.oasis.opendocument.presentation"},
}

func (w *web) filesList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	query := store.FileQuery{Viewer: me.user.PK, Org: me.workspace.Org}
	// A conversation and a person, as in the Web API; the Files tab's filters
	// ask of several at once, by their IDs between commas (ours).
	for _, id := range listed(call, "channel") {
		channel, err := w.conversation(ctx, me, with(call, map[string]any{"channel": id}))
		if err != nil {
			return nil, err
		}
		if !channel.IsMember && channel.Kind != "public" {
			return nil, slackapi.Refuse("channel_not_found")
		}
		query.In = append(query.In, channel.PK)
	}
	for _, id := range listed(call, "user") {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil {
			return nil, slackapi.Refuse("user_not_found")
		}
		query.By = append(query.By, person.PK)
	}
	// Made from and to, Unix seconds, both among them (Slack's ts_from and
	// ts_to).
	for name, bound := range map[string]*int64{"ts_from": &query.After, "ts_to": &query.Before} {
		if text := arg(call, name); text != "" && text != "0" && text != "now" {
			at, err := strconv.ParseInt(text, 10, 64)
			if err != nil || at < 0 {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			*bound = at
		}
	}
	if query.After > 0 {
		query.After--
	}
	if query.Before > 0 {
		query.Before++
	}
	for _, kind := range strings.Split(arg(call, "types"), ",") {
		if kind = strings.TrimSpace(kind); kind == "" || kind == "all" {
			continue
		}
		prefixes, ok := fileKinds[kind]
		if !ok {
			return nil, slackapi.Refuse("invalid_types")
		}
		query.Kinds = append(query.Kinds, prefixes...)
	}
	count, page := 100, 1
	if text := arg(call, "count"); text != "" {
		if count, err = strconv.Atoi(text); err != nil || count < 1 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		count = min(count, 1000)
	}
	if text := arg(call, "page"); text != "" {
		if page, err = strconv.Atoi(text); err != nil || page < 1 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	query.Limit, query.Offset = count, (page-1)*count
	// What the lists find by name, and their order: ours, as the Web API has no
	// method for it.
	if text := arg(call, "query"); text != "" {
		query.Words = strings.Fields(text)
	}
	query.Oldest = arg(call, "sort_dir") == "asc"
	// The Files tab's orders: seen last, and changed last.
	switch arg(call, "sort") {
	case "", "timestamp":
	case "viewed", "updated":
		query.Order = arg(call, "sort")
	default:
		return nil, slackapi.Refuse("invalid_sort")
	}
	query.Templates = flag(call, "templates")
	found, err := me.data.Files(ctx, query)
	if err != nil {
		return nil, err
	}
	files := found.Files
	users := []int64{}
	for _, file := range files {
		users = append(users, file.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return nil, err
	}
	pks := make([]int64, len(files))
	for at, file := range files {
		pks[at] = file.PK
	}
	times, err := me.data.TimesOf(ctx, me.user.PK, pks)
	if err != nil {
		return nil, err
	}
	words, err := me.data.CanvasWordCounts(ctx, pks)
	if err != nil {
		return nil, err
	}
	templates, err := me.data.TemplatesAmong(ctx, pks)
	if err != nil {
		return nil, err
	}
	objects := make([]fileWire, 0, len(files))
	for _, file := range files {
		object := w.fileRecord(ctx, file, people)
		// When it last changed, and when the caller last opened it (ours).
		updated := times[file.PK].Updated
		object.Updated, object.LastViewed = &updated, max(0, times[file.PK].Viewed)
		// A canvas, how long it takes to read, which its line says.
		if count, canvas := words[file.PK]; canvas {
			object.MinutesToRead = minutesToRead(count)
		}
		// One made a template, as the Files tab's line marks it (ours).
		object.IsTemplate = templates[file.PK]
		objects = append(objects, object)
	}
	paging := searchGroup(nil, count, page, found.Total, false).Paging
	return slackapi.Answer(filesListAnswer{Files: objects,
		Paging: filesPagingWire{Count: paging.Count, Page: paging.Page, Pages: paging.Pages, Total: paging.Total, TotalMore: found.More}}), nil
}

func (w *web) conversationsLinks(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if !channel.IsMember && channel.Kind != "public" {
		return nil, slackapi.Refuse("channel_not_found")
	}
	before := int64(0)
	if cursor := arg(call, "cursor"); cursor != "" {
		ts, ok := store.ParseTS(cursor)
		if !ok {
			return nil, slackapi.Refuse("invalid_cursor")
		}
		before = ts
	}
	links, next, err := me.data.Links(ctx, channel.PK, before, 100)
	if err != nil {
		return nil, err
	}
	users := []int64{}
	for _, link := range links {
		users = append(users, link.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return nil, err
	}
	objects := make([]conversationLinkWire, 0, len(links))
	for _, link := range links {
		object := conversationLinkWire{URL: unescaped.Replace(link.URL), TS: store.TS(link.TS), Title: unescaped.Replace(link.Words)}
		// With no words of its own, it is called as its preview calls it.
		if title, said := unfurlsOf(link.Attachments)[link.URL]["title"].(string); said && (object.Title == "" || object.Title == object.URL) {
			object.Title = title
		}
		if person, ok := people[link.User]; ok {
			object.User = person.ID
		}
		objects = append(objects, object)
	}
	cursor := ""
	if next != 0 {
		cursor = store.TS(next)
	}
	return slackapi.Answer(conversationsLinksAnswer{Links: objects, ResponseMetadata: conversationsCursorWire{NextCursor: cursor}}), nil
}

// wordsAMinute is how many words someone reads in a minute, as a canvas's
// line counts the minutes it takes: one at the least.
const wordsAMinute = 200

func minutesToRead(words int) int {
	return max(1, (words+wordsAMinute-1)/wordsAMinute)
}
