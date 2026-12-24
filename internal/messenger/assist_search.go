package messenger

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What an AI app searches by, as Slack's assistant.search.context answers
// it: messages, files, channels and people whoever it acts for may find, a
// page at a time. What it keeps to — the kinds of conversation (public
// channels when none is said; each other kind needs its scope on a person's
// token), bots' messages, two times — is asked of the search itself, so a
// page holds what it found and its cursor says whether there is more.

// assistScopes are the scopes a person's token needs to search each kind of
// conversation, and assistPlaces the kinds as the messenger keeps them.
var (
	assistScopes = map[string]string{"public_channel": "search:read.public", "private_channel": "search:read.private", "mpim": "search:read.mpim", "im": "search:read.im"}
	assistPlaces = map[string]string{"public_channel": "public", "private_channel": "private", "mpim": "mpim", "im": "im"}
)

// Contents it searches. The Web API's "enterprise" (other companies' tools) has
// nothing behind it here and is said to have failed, as that API says it.
var assistContents = []string{"messages", "files", "channels", "users", "enterprise"}

const (
	// assistPages is how many pages it reads, as a search's screens.
	assistPages = mostPages
	// assistAround is how many messages before and after one come with it.
	assistAround = 3
	// assistClauses is the most lists of words it takes.
	assistClauses = 5
)

// assistAsk is what a call asks, read.
type assistAsk struct {
	contents, kinds []string
	limit, page     int
	read            typed
	recent, oldest  bool
}

func (ask *assistAsk) offset() int { return (ask.page - 1) * ask.limit }

// mayAssist refuses a person's token without the scope a search needs.
func mayAssist(call *slackapi.Call, scope string) error {
	if call.Token != nil && !call.Token.Scopes["search:read"] && !call.Token.Scopes[scope] {
		return &slackapi.Error{Code: "missing_scope", Needed: scope}
	}
	return nil
}

func (w *web) assistAsked(ctx context.Context, me caller, call *slackapi.Call) (assistAsk, error) {
	ask := assistAsk{page: 1, recent: arg(call, "sort") == "timestamp", oldest: arg(call, "sort_dir") == "asc"}
	query := arg(call, "query")
	if query == "" {
		return ask, slackapi.Refuse("missing_query")
	}
	var err error
	if ask.limit, err = strconv.Atoi(arg(call, "limit")); err != nil || ask.limit < 1 || ask.limit > 20 {
		ask.limit = 20
	}
	if cursor := arg(call, "cursor"); cursor != "" {
		if ask.page, err = strconv.Atoi(cursor); err != nil || ask.page < 1 || ask.page > assistPages {
			return ask, slackapi.Refuse("invalid_cursor")
		}
	}
	if ask.contents, err = names(call, "content_types"); err != nil {
		return ask, err
	}
	if len(ask.contents) == 0 {
		ask.contents = []string{"messages"}
	}
	for _, content := range ask.contents {
		if !slices.Contains(assistContents, content) {
			return ask, slackapi.Refuse("invalid_arguments")
		}
	}
	if ask.kinds, err = names(call, "channel_types"); err != nil {
		return ask, err
	}
	if len(ask.kinds) == 0 {
		ask.kinds = []string{"public_channel"}
	}
	places := []string{}
	for _, kind := range ask.kinds {
		if _, known := assistScopes[kind]; !known {
			return ask, slackapi.Refuse("invalid_channel_types")
		}
		if err := mayAssist(call, assistScopes[kind]); err != nil {
			return ask, err
		}
		places = append(places, assistPlaces[kind])
	}
	clauses, err := names(call, "term_clauses")
	if err != nil {
		return ask, err
	}
	if len(clauses) > assistClauses {
		return ask, slackapi.Refuse("invalid_arguments")
	}
	if len(clauses) > 0 {
		// What is looked for is in the clauses, and the query only says it in
		// words: its modifiers come on their own.
		query = arg(call, "modifiers")
	}
	if ask.read, err = w.parseQuery(ctx, me, query); err != nil {
		return ask, err
	}
	search := &ask.read.query
	for _, clause := range clauses {
		search.Clauses = append(search.Clauses, strings.Fields(clause))
	}
	search.NoBots, search.Joined = !flag(call, "include_bots"), flag(call, "only_my_channels")
	search.Live = arg(call, "include_archived_channels") == "false"
	if len(places) < len(assistPlaces) {
		search.Places = places
	}
	if after, err := strconv.ParseFloat(arg(call, "after"), 64); err == nil && after > 0 {
		search.After = max(search.After, int64(after*1_000_000)-1)
	}
	if before, err := strconv.ParseFloat(arg(call, "before"), 64); err == nil && before > 0 {
		end := int64(before*1_000_000) + 1
		search.Before = min(cmp.Or(search.Before, end), end)
	}
	if id := arg(call, "context_channel_id"); id != "" {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) {
			return ask, slackapi.Refuse("context_channel_not_found")
		} else if err != nil {
			return ask, err
		}
		search.First = channel.PK
	}
	return ask, nil
}

// assistSearch answers assistant.search.context.
func (w *web) assistSearch(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	ask, err := w.assistAsked(ctx, me, call)
	if err != nil {
		return nil, err
	}
	results, more, failed := map[string]any{}, false, []string{}
	for _, content := range ask.contents {
		var found []map[string]any
		left := false
		switch content {
		case "messages":
			found, left, err = w.assistMessages(ctx, me, call, ask)
		case "files":
			found, left, err = w.assistFiles(ctx, me, call, ask)
		case "channels":
			found, left, err = w.assistChannels(ctx, me, call, ask, flag(call, "include_archived_channels"))
		case "users":
			found, left, err = w.assistPeople(ctx, me, call, ask)
		default:
			failed = append(failed, content)
			continue
		}
		if err != nil {
			return nil, err
		}
		results[content], more = found, more || left
	}
	meta, warnings := map[string]any{"next_cursor": ""}, []string{}
	answer := slackapi.Result{"results": results, "response_metadata": meta}
	if more && ask.page < assistPages {
		meta["next_cursor"] = strconv.Itoa(ask.page + 1)
	} else if more {
		answer["page_limit_reached"] = true
		warnings = append(warnings, "search_page_limit_reached")
	}
	if len(failed) > 0 {
		answer["failed_content_types"] = failed
		warnings = append(warnings, "content_type_search_failed")
	}
	if len(warnings) > 0 {
		answer["warning"], meta["warnings"] = strings.Join(warnings, ","), warnings
	}
	return answer, nil
}

// paged are the arguments a page of a search is read by.
func (ask *assistAsk) paged(blocks bool) map[string]any {
	args := map[string]any{"count": strconv.Itoa(ask.limit), "page": strconv.Itoa(ask.page), "brief": !blocks}
	if ask.recent {
		args["sort"] = "timestamp"
	}
	if ask.oldest {
		args["sort_dir"] = "asc"
	}
	return args
}

// leftOf says whether a search's answer has matches past its page.
func (ask *assistAsk) leftOf(box searchGroupWire, page int) bool {
	return box.Total > ask.offset()+ask.limit || box.TotalMore && page > 0
}

func (w *web) assistMessages(ctx context.Context, me caller, call *slackapi.Call, ask assistAsk) ([]map[string]any, bool, error) {
	blocks := flag(call, "include_message_blocks")
	box, err := w.messageMatches(ctx, me, with(call, ask.paged(blocks)), ask.read)
	if err != nil {
		return nil, false, err
	}
	matches := box.Matches
	messages := make([]map[string]any, 0, len(matches))
	for _, match := range matches {
		channel, _ := match["channel"].(map[string]any)
		message := map[string]any{"author_name": match["username"], "author_user_id": match["user"], "team_id": me.workspace.ID, "channel_id": channel["id"],
			"channel_name": channel["name"], "message_ts": match["ts"], "content": match["text"], "is_author_bot": match["bot_id"] != nil, "permalink": match["permalink"]}
		for name, field := range map[string]string{"thread_ts": "thread_ts", "blocks": "blocks"} {
			if match[field] != nil {
				message[name] = match[field]
			}
		}
		if flag(call, "include_context_messages") {
			if message["context_messages"], err = w.assistContext(ctx, me, fmt.Sprint(channel["id"]), match, blocks); err != nil {
				return nil, false, err
			}
		}
		messages = append(messages, message)
	}
	return messages, ask.leftOf(box, len(matches)), nil
}

// assistContext are what was said around a message: in its thread when it is
// in one, else in its conversation.
func (w *web) assistContext(ctx context.Context, me caller, channel string, match map[string]any, blocks bool) (map[string]any, error) {
	place, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, channel)
	if err != nil {
		return nil, err
	}
	ts, _ := store.ParseTS(fmt.Sprint(match["ts"]))
	thread, _ := store.ParseTS(fmt.Sprint(match["thread_ts"]))
	before, after, err := me.data.Around(ctx, place.PK, thread, ts, assistAround)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf(slices.Concat(before, after)))
	if err != nil {
		return nil, err
	}
	said := func(messages []store.Stored) []map[string]any {
		list := make([]map[string]any, 0, len(messages))
		for _, message := range messages {
			object := messageObject(message, people, me.workspace.ID)
			one := map[string]any{"text": object["text"], "ts": object["ts"], "user_id": object["user"]}
			if person, ok := people[message.User]; ok {
				one["author_name"] = person.Name()
			}
			if blocks && object["blocks"] != nil {
				one["blocks"] = object["blocks"]
			}
			list = append(list, one)
		}
		return list
	}
	return map[string]any{"before": said(before), "after": said(after)}, nil
}

func (w *web) assistFiles(ctx context.Context, me caller, call *slackapi.Call, ask assistAsk) ([]map[string]any, bool, error) {
	if err := mayAssist(call, "search:read.files"); err != nil {
		return nil, false, err
	}
	box, err := w.fileMatches(ctx, me, with(call, ask.paged(false)), ask.read)
	if err != nil {
		return nil, false, err
	}
	matches := box.Matches
	files := make([]map[string]any, 0, len(matches))
	for _, file := range matches {
		files = append(files, map[string]any{"file_id": file["id"], "title": file["title"], "file_type": file["filetype"], "team_id": me.workspace.ID,
			"author_user_id": file["user"], "uploader_user_id": file["user"], "date_created": file["created"], "permalink": file["permalink"]})
	}
	return files, ask.leftOf(box, len(matches)), nil
}

// asked are the words a name is looked for by: each in it somewhere.
func (ask *assistAsk) asked(name string) bool {
	name = strings.ToLower(name)
	has := func(word string) bool { return strings.Contains(name, strings.ToLower(strings.Trim(word, "*#@"))) }
	search := ask.read.query
	for _, word := range slices.Concat(search.Words, search.Phrases) {
		if !has(word) {
			return false
		}
	}
	for _, clause := range search.Clauses {
		if len(clause) > 0 && !slices.ContainsFunc(clause, has) {
			return false
		}
	}
	return !ask.read.none && !slices.ContainsFunc(search.Without, has) && len(search.Words)+len(search.Phrases)+len(search.Clauses) > 0
}

// pageOf is a page of what was found, and whether there is more.
func pageOf[T any](ask assistAsk, found []T) ([]T, bool) {
	from := min(ask.offset(), len(found))
	to := min(from+ask.limit, len(found))
	return found[from:to], to < len(found)
}

// assistChannels finds channels by name; archived ones only when asked for.
func (w *web) assistChannels(ctx context.Context, me caller, call *slackapi.Call, ask assistAsk, archived bool) ([]map[string]any, bool, error) {
	origin, err := w.api.Origin(call)
	if err != nil {
		return nil, false, err
	}
	all, err := me.data.ConversationsIn(ctx, me.user.PK, me.workspace.Org, me.placeIDs())
	if err != nil {
		return nil, false, err
	}
	search, found := ask.read.query, []store.Channel{}
	for _, channel := range all {
		made := channel.CreatedAt * 1_000_000
		if (channel.Kind != "public" && channel.Kind != "private") || !slices.ContainsFunc(ask.kinds, func(kind string) bool { return assistPlaces[kind] == channel.Kind }) ||
			channel.Archived && !archived || search.Joined && !channel.IsMember || made <= search.After || made >= cmp.Or(search.Before, math.MaxInt64) || !ask.asked(channel.Name) {
			continue
		}
		found = append(found, channel)
	}
	page, more := pageOf(ask, found)
	channels := make([]map[string]any, 0, len(page))
	for _, channel := range page {
		kind := "public_channel"
		if channel.Kind == "private" {
			kind = "private_channel"
		}
		object := map[string]any{"team_id": me.workspace.ID, "channel_id": channel.ID, "creator_user_id": channel.Creator, "date_created": channel.CreatedAt, "name": channel.Name,
			"topic": channel.Topic, "purpose": channel.Purpose, "permalink": origin + Prefix + "archives/" + channel.ID, "is_archived": channel.Archived, "channel_type": kind}
		if maker, err := me.data.PersonByID(ctx, me.workspace, channel.Creator); err == nil {
			object["creator_name"] = maker.Name()
		}
		channels = append(channels, object)
	}
	return channels, more, nil
}

// assistPeople finds people by their names, titles and addresses, as far as
// the workspace shows them; deactivated ones only when asked for.
func (w *web) assistPeople(ctx context.Context, me caller, call *slackapi.Call, ask assistAsk) ([]map[string]any, bool, error) {
	if err := mayAssist(call, "search:read.users"); err != nil {
		return nil, false, err
	}
	origin, err := w.api.Origin(call)
	if err != nil {
		return nil, false, err
	}
	people, err := w.people.named(ctx, me)
	if err != nil {
		return nil, false, err
	}
	found := []map[string]any{}
	for _, person := range people {
		if person.Kind == "bot" || person.Deactivated && !flag(call, "include_deleted_users") {
			continue
		}
		object := userRecord(me.workspace, person)
		email := object.Profile.Email
		if !ask.asked(strings.Join([]string{person.RealName, person.DisplayName, person.Profile.Title, email}, " ")) {
			continue
		}
		one := map[string]any{"user_id": person.ID, "full_name": cmp.Or(person.RealName, person.Name()), "title": person.Profile.Title, "timezone": object.TZ,
			"permalink": origin + Prefix + "team/" + person.ID}
		if photo := object.Profile.Image512; photo != "" {
			one["profile_pic_permalink"] = photo
		}
		if email != "" {
			one["email"] = email
		}
		found = append(found, one)
	}
	page, more := pageOf(ask, found)
	return page, more, nil
}
