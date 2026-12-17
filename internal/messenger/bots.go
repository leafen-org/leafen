package messenger

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

func (w *web) registerBots(api *slackapi.API) {
	api.Who = w.who
	api.Handle("bots.info", reading(w.botsInfo))
	api.Handle("users.conversations", reading(w.usersConversations))
	api.Handle("users.lookupByEmail", reading(w.usersLookupByEmail))
	api.Handle("users.identity", reading(w.usersIdentity))
	api.Handle("reactions.get", reading(w.reactionsGet))
	api.Handle("reactions.list", reading(w.reactionsList))
	api.Handle(conversationsCloseMethod, changing(w.conversationsClose))
	api.Handle("bookmarks.add", changing(w.bookmarksAdd))
	api.Handle("bookmarks.edit", changing(w.bookmarksEdit))
	api.Handle("bookmarks.remove", changing(w.bookmarksRemove))
	api.Handle("bookmarks.list", reading(w.bookmarksList))
}

// who adds to auth.test the workspace a call is in and, for an app's token,
// its bot. On a server whose messenger has no workspace yet it says only who
// the person is: they are signed in, and the screens offer to make one.
func (w *web) who(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if refused := (*slackapi.Error)(nil); errors.As(err, &refused) && refused.Code == "team_not_found" {
		return slackapi.Result{}, nil
	}
	if err != nil {
		return nil, err
	}
	who := slackapi.Result{"team": me.workspace.Name, "team_id": me.workspace.ID, "user_id": me.user.ID}
	if me.app != "" {
		who["app_id"], who["enterprise_id"] = me.app, me.workspace.Org
		people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{me.user.PK})
		if err != nil {
			return nil, err
		}
		who["user"] = handleOf(people[me.user.PK])
	}
	if me.bot != "" {
		who["bot_id"] = me.bot
	}
	return who, nil
}

// handleOf is the short name Slack's answers call a person or a bot by.
func handleOf(person store.Person) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(person.Name())), " ", "_")
}

func (w *web) botsInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "bot")
	if id == "" {
		id = me.bot
	}
	installation, err := me.data.InstallationOfBot(ctx, id)
	if err != nil || installation.Org != me.workspace.Org {
		return nil, errors.Join(found(err, "bot_not_found"), slackapi.Refuse("bot_not_found"))
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{installation.BotUser})
	if err != nil {
		return nil, err
	}
	bot := people[installation.BotUser]
	_, err = me.data.InstallationByID(ctx, installation.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	return slackapi.Result{"bot": map[string]any{"id": installation.Bot, "deleted": err != nil, "name": bot.RealName, "updated": installation.InstalledAt,
		"app_id": installation.App, "user_id": bot.ID, "icons": botProfile(installation.Bot, bot)["icons"]}}, nil
}

// usersConversations are the conversations someone is in — the caller, or
// another, as far as the caller sees them.
func (w *web) usersConversations(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	whose := me.user.PK
	if id := arg(call, "user"); id != "" && id != me.user.ID {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil || !person.Here() {
			return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
		}
		// One a guest doesn't see is no one to them (guests_people.go).
		if seen, err := seesPerson(ctx, me, person.PK); err != nil {
			return nil, err
		} else if !seen {
			return nil, slackapi.Refuse("user_not_found")
		}
		whose = person.PK
	}
	if arg(call, "types") == "" {
		call.Args["types"] = "public_channel"
	}
	answer, err := w.conversationsList(ctx, call)
	if err != nil {
		return nil, err
	}
	theirs := map[string]bool{}
	list, err := me.data.Conversations(ctx, whose, me.workspace)
	if err != nil {
		return nil, err
	}
	for _, channel := range list {
		theirs[channel.ID] = channel.IsMember
	}
	in := []conversationWire{}
	for _, channel := range answer["channels"].([]conversationWire) {
		if theirs[channel.ID] {
			in = append(in, channel)
		}
	}
	answer["channels"] = in
	return answer, nil
}

func (w *web) usersLookupByEmail(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	email := strings.ToLower(arg(call, "email"))
	members, err := me.data.People(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	for _, person := range members {
		if email != "" && strings.ToLower(person.Profile.Email) == email && !person.Deactivated {
			call.Args["user"] = person.ID
			return foundByEmail(w.usersInfo(ctx, call))
		}
	}
	// One's own screen finds someone of a connected organization who lets it.
	if call.Token == nil && strings.Contains(email, "@") {
		if found, ok := w.lookupElsewhere(ctx, me, email); ok {
			call.Args["user"] = found.ID
			return foundByEmail(w.usersInfo(ctx, call))
		}
	}
	return nil, slackapi.Refuse("users_not_found")
}

// foundByEmail is users.info's answer as users.lookupByEmail gives it: one
// the caller doesn't see (a guest's — guests_people.go) is no one found.
func foundByEmail(found slackapi.Result, err error) (slackapi.Result, error) {
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) && refusal.Code == "user_not_visible" {
		return nil, slackapi.Refuse("users_not_found")
	}
	return found, err
}

// usersIdentity is who signed in to an app that asks for nothing more
// (Sign in with Slack's older way).
func (w *web) usersIdentity(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{me.user.PK})
	if err != nil {
		return nil, err
	}
	user := map[string]any{"id": me.user.ID, "name": people[me.user.PK].Name()}
	if call.Token == nil || call.Token.Scopes["identity.email"] {
		user["email"] = people[me.user.PK].Profile.Email
	}
	return slackapi.Result{"user": user, "team": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}}, nil
}

func (w *web) reactionsGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, message, err := w.message(ctx, me, call, "timestamp")
	if err != nil {
		return nil, err
	}
	if !readable(me, channel) {
		return nil, slackapi.Refuse("not_in_channel")
	}
	objects, err := w.messageObjects(ctx, me, channel, []store.Stored{message}, false)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"type": "message", "channel": channel.ID, "message": objects[0]}, nil
}

// reactionsList are the messages someone reacted to, the latest first.
func (w *web) reactionsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	whose := me.user.PK
	if id := arg(call, "user"); id != "" && id != me.user.ID {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil {
			return nil, found(err, "user_not_found")
		}
		whose = person.PK
	}
	most := more(call, 100)
	after := store.Reacted{}
	if at, rest := keyset(call); at != 0 {
		conversation, ts, _ := strings.Cut(rest, "|")
		after.At = at
		after.Conversation, _ = strconv.ParseInt(conversation, 10, 64)
		after.TS, _ = strconv.ParseInt(ts, 10, 64)
	}
	places, err := me.data.ReactedBy(ctx, whose, me.user.PK, after, most+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(places) > most {
		places = places[:most]
		last := places[most-1]
		next = keysetOf(last.At, strconv.FormatInt(last.Conversation, 10)+"|"+strconv.FormatInt(last.TS, 10))
	}
	items := []map[string]any{}
	for _, place := range places {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, place.Conversation)
		if err != nil {
			return nil, err
		}
		if !readable(me, channel) {
			continue
		}
		message, err := me.data.Message(ctx, channel.PK, place.TS)
		if err != nil || message.Deleted {
			continue
		}
		objects, err := w.messageObjects(ctx, me, channel, []store.Stored{message}, false)
		if err != nil {
			return nil, err
		}
		items = append(items, map[string]any{"type": "message", "channel": channel.ID, "message": objects[0]})
	}
	return slackapi.Result{"items": items, "response_metadata": map[string]any{"next_cursor": next}}, nil
}

// readable says whether a caller reads a conversation: one they are in, or
// a public one — which a bot reads only once it is in it, as Slack's bots.
func readable(me caller, channel store.Channel) bool {
	return channel.IsMember || channel.Kind == "public" && me.bot == ""
}

// conversationsClose puts a direct message away from its caller's list, as
// closing one on Slack does.
func (w *web) conversationsClose(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if channel.Kind != "im" && channel.Kind != "mpim" {
		return nil, slackapi.Refuse("method_not_supported_for_channel_type")
	}
	if me.bot != "" {
		return slackapi.Result{}, nil
	}
	return slackapi.Result{}, w.putAway(ctx, me, channel, true)
}

// putAway takes a direct message from its caller's list, or has it there
// again, on all their screens.
func (w *web) putAway(ctx context.Context, me caller, channel store.Channel, away bool) error {
	if channel.Closed == away {
		return nil
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.CloseDM(channel.PK, me.user.PK, !away) }); err != nil {
		return err
	}
	w.sayOpen(me, channel.Kind, channel.ID, !away)
	return nil
}

// sayOpen tells all the caller's screens a direct message is on their list
// now (open), or off it, as Slack's im_open and im_close.
func (w *web) sayOpen(me caller, kind, id string, open bool) {
	said := kind + "_close"
	if open {
		said = kind + "_open"
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": said, "channel": id, "user": me.user.ID})
	// A group direct message also goes by Slack's older name for it, a group.
	if kind == "mpim" {
		w.live.Send([]string{me.account.UserID}, realtime.Event{"type": strings.Replace(said, "mpim_", "group_", 1), "channel": id, "user": me.user.ID})
	}
}

// bookmark is a channel's bookmark as Slack's methods answer it.
func bookmarkObject(one store.Bookmark, channel store.Channel) map[string]any {
	return map[string]any{"id": one.ID, "channel_id": channel.ID, "title": one.Title, "link": one.Link, "emoji": one.Emoji, "icon_url": nil, "type": one.Type, "entity_id": nil,
		"date_created": one.CreatedAt, "date_updated": one.UpdatedAt, "rank": one.Position, "last_updated_by_user_id": one.UpdatedBy, "last_updated_by_team_id": "", "shortcut_id": nil, "app_id": nil}
}

// bookmarked is the channel a call names, when its caller may change what
// is at its top.
func (w *web) bookmarked(ctx context.Context, call *slackapi.Call, change bool) (caller, store.Channel, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.Channel{}, err
	}
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, arg(call, "channel_id"))
	if err != nil || !readable(me, channel) {
		return me, channel, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
	}
	if change && !channel.IsMember {
		return me, channel, slackapi.Refuse("not_in_channel")
	}
	if change && channel.Archived {
		return me, channel, slackapi.Refuse("is_archived")
	}
	return me, channel, nil
}

func (w *web) bookmarksList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.bookmarked(ctx, call, false)
	if err != nil {
		return nil, err
	}
	list, err := me.data.Bookmarks(ctx, channel.PK)
	objects := []map[string]any{}
	for _, one := range list {
		objects = append(objects, bookmarkObject(one, channel))
	}
	return slackapi.Result{"bookmarks": objects}, err
}

// mostBookmarks is how many a channel has, as Slack's.
const mostBookmarks = 100

func (w *web) bookmarksAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.bookmarked(ctx, call, true)
	if err != nil {
		return nil, err
	}
	one := store.Bookmark{Title: arg(call, "title"), Link: arg(call, "link"), Emoji: arg(call, "emoji"), Type: "link", CreatedAt: w.now().Unix(), UpdatedAt: w.now().Unix(), UpdatedBy: me.user.ID}
	switch {
	case arg(call, "type") != "link":
		return nil, slackapi.Refuse("invalid_bookmark_type")
	case one.Title == "":
		return nil, slackapi.Refuse("invalid_arguments")
	case !richtext.Opens(one.Link):
		return nil, slackapi.Refuse("invalid_link")
	}
	now, err := me.data.Bookmarks(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	if len(now) >= mostBookmarks {
		return nil, slackapi.Refuse("too_many_bookmarks")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		one, err = writer.AddBookmark(channel.PK, me.user.PK, one)
		return err
	}); err != nil {
		return nil, err
	}
	w.bookmarksChanged(ctx, me, channel)
	return slackapi.Result{"bookmark": bookmarkObject(one, channel)}, nil
}

func (w *web) bookmarkAt(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) (store.Bookmark, error) {
	list, err := me.data.Bookmarks(ctx, channel.PK)
	if err != nil {
		return store.Bookmark{}, err
	}
	for _, one := range list {
		if one.ID == arg(call, "bookmark_id") {
			return one, nil
		}
	}
	return store.Bookmark{}, slackapi.Refuse("not_found")
}

func (w *web) bookmarksEdit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.bookmarked(ctx, call, true)
	if err != nil {
		return nil, err
	}
	one, err := w.bookmarkAt(ctx, me, channel, call)
	if err != nil {
		return nil, err
	}
	for name, field := range map[string]*string{"title": &one.Title, "link": &one.Link, "emoji": &one.Emoji} {
		if _, given := call.Args[name]; given {
			*field = arg(call, name)
		}
	}
	if one.Title == "" || one.Link != "" && !richtext.Opens(one.Link) {
		return nil, slackapi.Refuse("invalid_link")
	}
	one.UpdatedAt, one.UpdatedBy = w.now().Unix(), me.user.ID
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.EditBookmark(one, me.user.PK) }); err != nil {
		return nil, err
	}
	w.bookmarksChanged(ctx, me, channel)
	return slackapi.Result{"bookmark": bookmarkObject(one, channel)}, nil
}

// bookmarksChanged has a channel's screens read its top anew.
func (w *web) bookmarksChanged(ctx context.Context, me caller, channel store.Channel) {
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "bookmarks_changed", "channel": channel.ID})
	}
}

func (w *web) bookmarksRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.bookmarked(ctx, call, true)
	if err != nil {
		return nil, err
	}
	one, err := w.bookmarkAt(ctx, me, channel, call)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.RemoveBookmark(one.ID) }); err != nil {
		return nil, err
	}
	w.bookmarksChanged(ctx, me, channel)
	return slackapi.Result{}, nil
}
