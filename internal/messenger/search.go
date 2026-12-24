package messenger

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Search, as the Web API answers it: search.messages, search.files and
// search.all read what the person typed with its modifiers — words, "a phrase",
// -a word left out, in:#channel, in:@person (a direct message) or a section of
// the person's own sidebar (in:<!section^ID>), from:@person
// or from:me, to:@person or to:me (said to them in a direct message),
// with:@person (naming them, in their direct messages or in threads they
// replied in), before:, after:, on: and during: a day (YYYY-MM-DD, today,
// yesterday), a month (YYYY-MM, or by its name, the last one of it) or a year,
// has:link, has:reaction, has:pin, has:file, has::emoji: and hasmy::emoji:,
// is:thread, is:dm, is:saved, is:todo, in:activity, type: a kind of file
// (search_kept.go) — and answer a page (count, page) by relevance (sort=score,
// the shared search engine's ranking) or time (sort=timestamp, sort_dir asc or
// desc), with how many in all.

func (w *web) registerSearch(api *slackapi.API) {
	api.Handle(searchMessagesMethod, reading(w.searchMessages))
	api.Handle(searchFilesMethod, reading(w.searchFiles))
	api.Handle(searchAllMethod, reading(w.searchAll))
}

// queryPart is one piece of what was typed: "a phrase", or a word with its
// modifier before a colon.
var queryPart = regexp.MustCompile(`-?"[^"]*"|\S+`)

// typed is what a search's words and modifiers say, read (parseQuery), for
// its messages and its files alike.
type typed struct {
	query store.Query
	// none is a modifier that names nothing the person may see: nothing is
	// found.
	none bool
}

// dayOf reads a day, month or year as the times it spans, where the person
// is: a month by its English name is the last one of it, this one among them.
func dayOf(text string, now time.Time) (time.Time, time.Time, bool) {
	loc := now.Location()
	switch strings.ToLower(text) {
	case "today":
		day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		return day, day.AddDate(0, 0, 1), true
	case "yesterday":
		day := time.Date(now.Year(), now.Month(), now.Day()-1, 0, 0, 0, 0, loc)
		return day, day.AddDate(0, 0, 1), true
	}
	for month := time.January; month <= time.December; month++ {
		if !strings.EqualFold(text, month.String()) {
			continue
		}
		year := now.Year()
		if month > now.Month() {
			year--
		}
		start := time.Date(year, month, 1, 0, 0, 0, 0, loc)
		return start, start.AddDate(0, 1, 0), true
	}
	for _, form := range []struct {
		layout string
		step   func(time.Time) time.Time
	}{
		{"2006-01-02", func(at time.Time) time.Time { return at.AddDate(0, 0, 1) }},
		{"2006-01", func(at time.Time) time.Time { return at.AddDate(0, 1, 0) }},
		{"2006", func(at time.Time) time.Time { return at.AddDate(1, 0, 0) }},
	} {
		if at, err := time.ParseInLocation(form.layout, text, loc); err == nil {
			return at, form.step(at), true
		}
	}
	return time.Time{}, time.Time{}, false
}

// searchedPerson is whom a modifier names: "me", <@ID> as the screens' chips
// write one, or a name — whole, else the start of one person's.
func (w *web) searchedPerson(ctx context.Context, me caller, name string) (store.Person, bool, error) {
	id, chip := strings.CutPrefix(name, "<@")
	name = strings.TrimSuffix(strings.TrimPrefix(id, "@"), ">")
	name, _, _ = strings.Cut(name, "|")
	if name == "me" {
		return store.Person{PK: me.user.PK, ID: me.user.ID}, true, nil
	}
	one, err := me.data.PersonByID(ctx, me.workspace, name)
	if err == nil || chip || !errors.Is(err, store.ErrNotFound) {
		if errors.Is(err, store.ErrNotFound) {
			return one, false, nil
		}
		return one, err == nil, err
	}
	people, err := w.people.named(ctx, me)
	if err != nil {
		return store.Person{}, false, err
	}
	started := []store.Person{}
	for _, one := range people {
		if strings.EqualFold(one.Name(), name) || strings.EqualFold(strings.ReplaceAll(one.Name(), " ", ""), name) || strings.EqualFold(one.RealName, name) {
			return one, true, nil
		}
		if strings.HasPrefix(strings.ToLower(one.Name()), strings.ToLower(name)) {
			started = append(started, one)
		}
	}
	if len(started) == 1 {
		return started[0], true, nil
	}
	return store.Person{}, false, nil
}

// searchedChannel is the conversation a modifier names, of those the caller
// reads: <#ID> as the screens' chips write one, its ID, or a channel's name.
func (w *web) searchedChannel(ctx context.Context, me caller, value string) (int64, bool, error) {
	name := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(value, "<#"), "#"), ">")
	id, _, _ := strings.Cut(name, "|")
	if _, label, ok := strings.Cut(name, "|"); ok {
		name = label
	}
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	if err == nil {
		return channel.PK, true, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return 0, false, err
	}
	pk, err := me.data.ChannelNamed(ctx, me.workspace.Org, strings.ToLower(name), append([]string{me.workspace.ID}, me.placeIDs()...)...)
	if errors.Is(err, store.ErrNotFound) || (err == nil && pk == 0) {
		return 0, false, nil
	} else if err != nil {
		return 0, false, err
	}
	channel, err = me.data.ChannelByPK(ctx, me.user.PK, pk)
	if errors.Is(err, store.ErrNotFound) {
		return 0, false, nil
	}
	return channel.PK, err == nil, err
}

// parseQuery reads what a person typed into a search for them.
func (w *web) parseQuery(ctx context.Context, me caller, text string) (typed, error) {
	read := typed{}
	prefs, err := me.data.Prefs(ctx, me.user.PK)
	if err != nil {
		return read, err
	}
	// The channels the person leaves out of their searches (환경설정 › 고급).
	for _, id := range strings.Split(prefs["search_exclude"], ",") {
		if id == "" {
			continue
		}
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id); err == nil {
			read.query.Out = append(read.query.Out, channel.PK)
		}
	}
	person := func(name string) (store.Person, bool, error) { return w.searchedPerson(ctx, me, name) }
	// Days are the person's own.
	now := w.now()
	now = now.In(personZone(prefs, now.Location()))
	for _, part := range queryPart.FindAllString(text, -1) {
		without := strings.HasPrefix(part, "-") && len(part) > 1
		bare := strings.TrimPrefix(part, "-")
		if strings.HasPrefix(bare, `"`) {
			phrase := strings.Trim(bare, `"`)
			if strings.TrimSpace(phrase) == "" {
				continue
			}
			if without {
				read.query.Without = append(read.query.Without, phrase)
			} else {
				read.query.Phrases = append(read.query.Phrases, phrase)
			}
			continue
		}
		modifier, value, found := strings.Cut(part, ":")
		if !found || value == "" || without {
			if without {
				read.query.Without = append(read.query.Without, bare)
			} else {
				read.query.Words = append(read.query.Words, part)
			}
			continue
		}
		switch strings.ToLower(modifier) {
		case "in":
			if strings.EqualFold(value, "activity") {
				read.query.Noticed = true
				continue
			}
			if strings.HasPrefix(value, "@") || strings.HasPrefix(value, "<@") {
				one, ok, err := person(value)
				if err != nil {
					return read, err
				}
				matched := false
				if ok {
					id, err := me.data.DirectMessage(ctx, me.workspace.Org, me.user.PK, one.PK)
					if err != nil && !errors.Is(err, store.ErrNotFound) {
						return read, err
					}
					matched = err == nil && id != ""
					if matched {
						channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
						if err != nil {
							return read, err
						}
						read.query.In = append(read.query.In, channel.PK)
					}
				}
				read.none = read.none || !matched
				continue
			}
			if id, ok := sectionAsked(value); ok {
				inside, err := w.searchedSection(ctx, me, id)
				if err != nil {
					return read, err
				}
				read.query.In = append(read.query.In, inside...)
				read.none = read.none || len(inside) == 0
				continue
			}
			channel, ok, err := w.searchedChannel(ctx, me, value)
			if err != nil {
				return read, err
			}
			if ok {
				read.query.In = append(read.query.In, channel)
			}
			read.none = read.none || !ok
		case "from", "to":
			one, ok, err := person(value)
			if err != nil {
				return read, err
			}
			if !ok {
				read.none = true
				continue
			}
			if strings.EqualFold(modifier, "to") {
				read.query.To = append(read.query.To, one.PK)
				continue
			}
			read.query.From = append(read.query.From, one.PK)
		case "before", "after", "on", "during":
			start, end, ok := dayOf(value, now)
			if !ok {
				read.query.Words = append(read.query.Words, part)
				continue
			}
			switch strings.ToLower(modifier) {
			case "before":
				read.query.Before = start.UnixMicro()
			case "after":
				read.query.After = end.UnixMicro() - 1
			default:
				read.query.After, read.query.Before = start.UnixMicro()-1, end.UnixMicro()
			}
		case "with":
			one, ok, err := person(value)
			if err != nil {
				return read, err
			}
			if !ok {
				read.none = true
				continue
			}
			read.query.With, read.query.WithID = one.PK, one.ID
		case "has", "hasmy", "is", "type":
			// One that says nothing known is a word like any other.
			if !read.keepsTo(strings.ToLower(modifier), strings.ToLower(value)) {
				read.query.Words = append(read.query.Words, part)
			}
		default:
			read.query.Words = append(read.query.Words, part)
		}
	}
	return read, nil
}

// paging reads a search's count (default 20, at most 100) and page (from 1).
func paging(call *slackapi.Call) (int, int, error) {
	count, page := 20, 1
	if text := arg(call, "count"); text != "" {
		var err error
		if count, err = strconv.Atoi(text); err != nil || count < 1 {
			return 0, 0, slackapi.Refuse("invalid_arguments")
		}
		count = min(count, 100)
	}
	if text := arg(call, "page"); text != "" {
		var err error
		if page, err = strconv.Atoi(text); err != nil || page < 1 || page > mostPages {
			return 0, 0, slackapi.Refuse("invalid_arguments")
		}
	}
	return count, page, nil
}

// mostPages is how many pages of a search may be read.
const mostPages = 100

// messageMatches finds a search's messages and writes them as Slack's
// search.messages does.
func (w *web) messageMatches(ctx context.Context, me caller, call *slackapi.Call, read typed) (searchGroupWire, error) {
	count, page, err := paging(call)
	if err != nil {
		return searchGroupWire{}, err
	}
	if read.none {
		return searchGroup(nil, count, page, 0, false), nil
	}
	query := read.query
	query.Limit, query.Offset = count, (page-1)*count
	query.Order = store.SearchRelevant
	// A short list under the search box shows no total and asks for none.
	query.Count = arg(call, "total") != "false"
	if arg(call, "sort") == "timestamp" {
		query.Order = store.SearchRecent
		query.Oldest = arg(call, "sort_dir") == "asc"
	}
	found, err := me.data.SearchPage(ctx, me.user.PK, query)
	if err != nil {
		return searchGroupWire{}, err
	}
	if err := me.data.Gather(ctx, found.Messages); err != nil {
		return searchGroupWire{}, err
	}
	users := usersOf(found.Messages)
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return searchGroupWire{}, err
	}
	channels := map[int64]store.Channel{}
	matches := make([]map[string]any, 0, len(found.Messages))
	for _, message := range found.Messages {
		channel, ok := channels[message.Conversation]
		if !ok {
			if channel, err = me.data.ChannelByPK(ctx, me.user.PK, message.Conversation); err != nil {
				continue
			}
			channels[message.Conversation] = channel
		}
		object := w.messageWithFiles(ctx, message, people, me.workspace.ID)
		if person, ok := people[message.User]; ok {
			object["username"] = person.Name()
		}
		link := messageLink(channel.ID, message.TS)
		if message.ThreadTS != 0 && message.ThreadTS != message.TS && message.Subtype != "thread_broadcast" && !message.Broadcast {
			link += "?thread_ts=" + store.TS(message.ThreadTS) + "&cid=" + channel.ID
		}
		maps.Copy(object, slackapi.Fields(searchMessageMatchWire{Channel: matchChannel(channel), IID: matchID(channel.ID, message.TS),
			Score: matchScore(query.Offset + len(matches)), Permalink: link}))
		if flag(call, "brief") {
			object = briefed(object, nil)
		}
		matches = append(matches, object)
	}
	return searchGroup(matches, count, page, found.Total, found.More), nil
}

// fileMatches finds the files a person may see by the same words and
// modifiers: whose names, titles (or a canvas's words) hold them, where they
// were shared, who shared them and when. What a file has no word on — in a
// thread, with a reaction or a pin, with someone — finds none of them.
func (w *web) fileMatches(ctx context.Context, me caller, call *slackapi.Call, read typed) (searchGroupWire, error) {
	count, page, err := paging(call)
	if err != nil {
		return searchGroupWire{}, err
	}
	query, some := fileQuery(me, read)
	if !some {
		return searchGroup(nil, count, page, 0, false), nil
	}
	query.Limit, query.Offset, query.Oldest = count, (page-1)*count, arg(call, "sort_dir") == "asc"
	found, err := me.data.Files(ctx, query)
	if err != nil {
		return searchGroupWire{}, err
	}
	files := found.Files
	users := []int64{}
	for _, file := range files {
		users = append(users, file.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return searchGroupWire{}, err
	}
	// Each whole, as files.info has it.
	matches := make([]map[string]any, 0, len(files))
	for _, file := range files {
		object, err := w.wholeFile(ctx, me, file, people)
		if err != nil {
			return searchGroupWire{}, err
		}
		matches = append(matches, slackapi.Fields(object))
	}
	return searchGroup(matches, count, page, found.Total, found.More), nil
}

// fileQuery is what a search asks of files; some is false where what it
// types can find none.
func fileQuery(me caller, read typed) (query store.FileQuery, some bool) {
	asked := read.query
	nothing := len(asked.Words) == 0 && len(asked.Phrases) == 0 && len(asked.Clauses) == 0 && len(asked.In) == 0 && len(asked.From) == 0 && asked.After == 0 && asked.Before == 0 &&
		asked.Has&store.MarkFile == 0
	nothing = nothing && len(asked.Kinds) == 0
	if read.none || nothing || asked.Threads || asked.With != 0 || len(asked.To) > 0 || asked.Has&^store.MarkFile != 0 || asked.OfMessages() {
		return query, false
	}
	return store.FileQuery{Viewer: me.user.PK, Org: me.workspace.Org, In: asked.In, By: asked.From, Kinds: asked.Kinds,
		Words: asked.Words, Phrases: asked.Phrases, Clauses: asked.Clauses, Without: asked.Without,
		Kept: store.Kept{NoBots: asked.NoBots, Joined: asked.Joined, Live: asked.Live, Places: asked.Places}, After: asked.After / 1_000_000, Before: asked.Before / 1_000_000}, true
}

func (w *web) searchMessages(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, read, err := w.searchCall(ctx, call)
	if err != nil {
		return nil, err
	}
	messages, err := w.messageMatches(ctx, me, call, read)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(searchMessagesAnswer{Query: arg(call, "query"), Messages: messages}), nil
}

func (w *web) searchFiles(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, read, err := w.searchCall(ctx, call)
	if err != nil {
		return nil, err
	}
	files, err := w.fileMatches(ctx, me, call, read)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(searchFilesAnswer{Query: arg(call, "query"), Files: files}), nil
}

func (w *web) searchAll(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, read, err := w.searchCall(ctx, call)
	if err != nil {
		return nil, err
	}
	if flag(call, "kinds") {
		return w.searchKinds(ctx, me, call)
	}
	messages, err := w.messageMatches(ctx, me, call, read)
	if err != nil {
		return nil, err
	}
	files, err := w.fileMatches(ctx, me, call, read)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(searchAllAnswer{Query: arg(call, "query"), Messages: messages, Files: files, Posts: searchPostsWire{Matches: []map[string]any{}}}), nil
}

// searchCall is a search's caller and what they typed, read.
func (w *web) searchCall(ctx context.Context, call *slackapi.Call) (caller, typed, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, typed{}, err
	}
	text := strings.TrimSpace(arg(call, "query"))
	if text == "" {
		return me, typed{}, slackapi.Refuse("no_query")
	}
	read, err := w.parseQuery(ctx, me, text)
	keptTo(call, &read)
	return me, read, err
}

// keptTo is what the results' own filters keep a search to, beside what is
// typed (ours: the Web API has no method that asks for them).
func keptTo(call *slackapi.Call, read *typed) {
	read.query.NoBots, read.query.Joined = flag(call, "exclude_bots"), flag(call, "only_my_channels")
	if flag(call, "exact") {
		read.query.Phrases, read.query.Words = append(read.query.Phrases, read.query.Words...), nil
	}
}
