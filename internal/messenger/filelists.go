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
// 링크" tab (conversations.links — Slack's client reads these by a method
// it doesn't publish; this one's name and shape are ours).

// fileKinds are files.list's types, and the kinds a search names (type:), as
// the mimetypes they start with: Slack's spaces (its canvases), snippets,
// images, gdocs, zips and pdfs, and those its screens pick by.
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
	if arg(call, "channel") != "" {
		channel, err := w.conversation(ctx, me, call)
		if err != nil {
			return nil, err
		}
		if !channel.IsMember && channel.Kind != "public" {
			return nil, slackapi.Refuse("channel_not_found")
		}
		query.In = []int64{channel.PK}
	}
	if id := arg(call, "user"); id != "" {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil {
			return nil, slackapi.Refuse("user_not_found")
		}
		query.By = []int64{person.PK}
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
	// What the lists find by name, and their order: ours, as Slack's client
	// asks for them by a method it doesn't publish.
	if text := arg(call, "query"); text != "" {
		query.Words = strings.Fields(text)
	}
	query.Oldest = arg(call, "sort_dir") == "asc"
	// The Files tab's orders, Slack's "최근에 확인함" and "마지막으로 업데이트함".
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
	objects := make([]map[string]any, 0, len(files))
	for _, file := range files {
		object := w.fileObject(ctx, file, people)
		// When it last changed, and when the caller last opened it (ours).
		object["updated"] = times[file.PK].Updated
		if viewed := times[file.PK].Viewed; viewed > 0 {
			object["last_viewed"] = viewed
		}
		objects = append(objects, object)
	}
	paging := searchGroup(nil, count, page, found.Total, false)["paging"].(map[string]any)
	paging["total_more"] = found.More
	return slackapi.Result{"files": objects, "paging": paging}, nil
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
	objects := make([]map[string]any, 0, len(links))
	for _, link := range links {
		object := map[string]any{"url": link.URL, "ts": store.TS(link.TS)}
		if link.Words != "" {
			object["title"] = link.Words
		}
		if person, ok := people[link.User]; ok {
			object["user"] = person.ID
		}
		objects = append(objects, object)
	}
	cursor := ""
	if next != 0 {
		cursor = store.TS(next)
	}
	return slackapi.Result{"links": objects, "response_metadata": map[string]any{"next_cursor": cursor}}, nil
}
