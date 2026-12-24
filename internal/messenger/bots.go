package messenger

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

func (w *web) registerBots(api *slackapi.API) {
	api.Who = w.who
	api.Handle("bots.info", reading(w.botsInfo))
	api.Handle(usersConversationsMethod, reading(w.usersConversations))
	api.Handle(usersLookupByEmailMethod, reading(w.usersLookupByEmail))
	api.Handle(usersIdentityMethod, reading(w.usersIdentity))
	api.Handle(reactionsGetMethod, reading(w.reactionsGet))
	api.Handle(reactionsListMethod, reading(w.reactionsList))
	api.Handle(conversationsCloseMethod, changing(w.conversationsClose))
	api.Handle(bookmarksAddMethod, changing(w.bookmarksAdd))
	api.Handle(bookmarksEditMethod, changing(w.bookmarksEdit))
	api.Handle(bookmarksRemoveMethod, changing(w.bookmarksRemove))
	api.Handle(bookmarksListMethod, reading(w.bookmarksList))
	w.registerFolders(api)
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
	if call.Token != nil && call.Token.Config {
		// The Slack CLI keeps the organization beside each app of a project, by
		// which a login to the whole organization goes on with an app put in one
		// workspace.
		who["enterprise_id"], who["is_enterprise_install"] = me.workspace.Org, me.orgLogin
		if me.orgLogin {
			who["team"], who["team_id"] = w.orgNamed(ctx, me), me.workspace.Org
		}
	}
	if me.app != "" {
		who["app_id"], who["enterprise_id"], who["is_enterprise_install"] = me.app, me.workspace.Org, me.installation.ID != "" && me.installation.Workspace == ""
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

// handleOf is the short name the Web API's answers call a person or a bot by:
// an app's bot by the username its display name makes (appdoc.Username).
func handleOf(person store.Person) string {
	if person.Kind == "bot" && person.App != "" {
		return appdoc.Username(person.Name())
	}
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(person.Name())), " ", "_")
}

func (w *web) botsInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "bot")
	// With no bot named, an app's bot is told of itself, and anyone else of
	// none: the call goes well and says no bot.
	if id == "" {
		if id = me.bot; id == "" {
			return slackapi.Result{}, nil
		}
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
		"app_id": installation.App, "user_id": bot.ID, "icons": botIcons(bot)}}, nil
}

func (w *web) usersLookupByEmail(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	email := strings.ToLower(arg(call, "email"))
	found, err := me.data.PeopleByEmail(ctx, me.workspace, email)
	if err != nil {
		return nil, err
	}
	if len(found) > 0 {
		call.Args["user"] = found[0].ID
		return foundByEmail(w.usersInfo(ctx, call))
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
// (the Web API's older sign-in).
func (w *web) usersIdentity(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{me.user.PK})
	if err != nil {
		return nil, err
	}
	person := people[me.user.PK]
	user := identityUserWire{ID: me.user.ID, Name: person.Name()}
	if call.Token == nil || call.Token.Scopes["identity.email"] {
		user.Email = &person.Profile.Email
	}
	return slackapi.Answer(usersIdentityAnswer{User: user, Team: identityTeamWire{ID: me.workspace.ID, Name: me.workspace.Name}}), nil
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
	return slackapi.Answer(reactionsGetAnswer{Type: "message", Channel: channel.ID, Message: objects[0]}), nil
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
	items := []reactedItemWire{}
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
		items = append(items, reactedItemWire{Type: "message", Channel: channel.ID, Message: objects[0]})
	}
	return slackapi.Answer(reactionsListAnswer{Items: items, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

// readable says whether a caller reads a conversation: one they are in, or
// a public one — which a bot reads only once it is in it.
func readable(me caller, channel store.Channel) bool {
	return channel.IsMember || channel.Kind == "public" && me.bot == ""
}

// conversationsClose puts a direct message, or an agent's code channel, away
// from its caller's list.
func (w *web) conversationsClose(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if channel.Kind != "im" && channel.Kind != "mpim" && !(channel.Agent && channel.IsMember) {
		return nil, slackapi.Refuse("method_not_supported_for_channel_type")
	}
	if me.bot != "" {
		return slackapi.Result{}, nil
	}
	return slackapi.Result{}, w.putAway(ctx, me, channel, true)
}

// putAway takes a direct message or a code channel from its caller's list, or
// has it there again, on all their screens.
func (w *web) putAway(ctx context.Context, me caller, channel store.Channel, away bool) error {
	if channel.Closed == away {
		return nil
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.CloseDM(channel.PK, me.user.PK, !away) }); err != nil {
		return err
	}
	kind := channel.Kind
	if channel.Agent {
		kind = "code_channel"
	}
	w.sayOpen(me, kind, channel.ID, !away)
	return nil
}

// sayOpen tells all the caller's screens a direct message is on their list
// now (open), or off it, as Slack's im_open and im_close — and the apps that
// hear of it, by the caller's own token alone (selfKey). A code channel's is
// the messenger's own word (code_channel_open), which no app hears.
func (w *web) sayOpen(me caller, kind, id string, open bool) {
	said := kind + "_close"
	if open {
		said = kind + "_open"
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": said, "channel": id, "user": me.user.ID, selfKey: me.user.ID})
	// A group direct message also goes by the Web API's older name for it, a
	// group.
	if kind == "mpim" {
		w.live.Send([]string{me.account.UserID}, realtime.Event{"type": strings.Replace(said, "mpim_", "group_", 1), "channel": id, "user": me.user.ID, selfKey: me.user.ID})
	}
}

// bookmarkObject is a channel's bookmark as the Web API answers it.
func bookmarkObject(one store.Bookmark, channel store.Channel) bookmarkWire {
	return bookmarkWire{ID: one.ID, ChannelID: channel.ID, Title: one.Title, Link: one.Link, Emoji: one.Emoji, Type: one.Type, EntityID: entityOf(one), ParentID: one.Parent,
		DateCreated: one.CreatedAt, DateUpdated: one.UpdatedAt, Rank: one.Position, LastUpdatedByUserID: one.UpdatedBy}
}

// bookmarking is the conversation a call names, when its caller may change
// its folders or what they hold so.
func (w *web) bookmarking(ctx context.Context, call *slackapi.Call, what topChange) (caller, store.Channel, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.Channel{}, err
	}
	channel, err := w.tabChannel(ctx, me, arg(call, "channel_id"), what)
	return me, channel, err
}

// bookmarked is the conversation a call names, when its caller may read what
// is at its top.
func (w *web) bookmarked(ctx context.Context, call *slackapi.Call) (caller, store.Channel, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.Channel{}, err
	}
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, arg(call, "channel_id"))
	if err != nil || !readable(me, channel) {
		return me, channel, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
	}
	return me, channel, nil
}

func (w *web) bookmarksList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.bookmarked(ctx, call)
	if err != nil {
		return nil, err
	}
	list, err := me.data.Bookmarks(ctx, channel.PK)
	objects := []bookmarkWire{}
	for _, one := range list {
		if one.Type == store.BookmarkLink {
			objects = append(objects, bookmarkObject(one, channel))
		}
	}
	return slackapi.Answer(bookmarksListAnswer{Bookmarks: objects}), err
}

// mostBookmarks is how many a channel has at most.
const mostBookmarks = 100

func (w *web) bookmarksAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.bookmarking(ctx, call, tabInside)
	if err != nil {
		return nil, err
	}
	one := store.Bookmark{Title: arg(call, "title"), Link: arg(call, "link"), Emoji: arg(call, "emoji"), Type: "link", CreatedAt: w.now().Unix(), UpdatedAt: w.now().Unix(), UpdatedBy: me.user.ID}
	var file store.File
	gives := false
	switch {
	case arg(call, "type") == store.BookmarkFile && me.app == "" && me.bot == "":
		// A person's own screen puts a file in a folder; it goes by its own name.
		var access string
		if file, access, err = w.fileHere(ctx, me, channel, arg(call, "entity_id")); err != nil {
			return nil, err
		}
		if gives, err = w.givesAtTop(ctx, me, file, access); err != nil {
			return nil, err
		}
		one.Type, one.Title, one.Link, one.Emoji, one.Entity = store.BookmarkFile, "", "", "", file.ID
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
	if len(kept(now)) >= mostBookmarks {
		return nil, slackapi.Refuse("too_many_bookmarks")
	}
	// The folder it goes in, by its ID.
	if named := arg(call, "parent_id"); named != "" {
		if _, err := folderOf(now, named); err != nil {
			return nil, err
		}
	} else if !slices.ContainsFunc(now, func(one store.Bookmark) bool { return one.Type == store.BookmarkFolder }) {
		// The first one makes the folder it goes in, and so a tab.
		if _, err := w.tabChannel(ctx, me, channel.ID, tabRow); err != nil {
			return nil, err
		}
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if one.Parent, err = folderFor(writer, w, me, channel, arg(call, "parent_id")); err != nil {
			return err
		}
		if one, err = writer.AddBookmark(channel.PK, me.user.PK, one); err != nil || !file.Given() || !gives {
			return err
		}
		return writer.GrantFile(file.PK, store.FileGrant{Conversation: channel.PK, Access: "write"})
	}); err != nil {
		return nil, err
	}
	if file.Given() {
		w.announceGiven(ctx, me, file)
	}
	w.bookmarksChanged(ctx, me, channel)
	return slackapi.Answer(bookmarkAnswer{Bookmark: bookmarkObject(one, channel)}), nil
}

func (w *web) bookmarkAt(ctx context.Context, me caller, channel store.Channel, call *slackapi.Call) (store.Bookmark, error) {
	list, err := me.data.Bookmarks(ctx, channel.PK)
	if err != nil {
		return store.Bookmark{}, err
	}
	for _, one := range kept(list) {
		if one.ID == arg(call, "bookmark_id") {
			return one, nil
		}
	}
	return store.Bookmark{}, slackapi.Refuse("not_found")
}

func (w *web) bookmarksEdit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.bookmarking(ctx, call, tabInside)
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
	return slackapi.Answer(bookmarkAnswer{Bookmark: bookmarkObject(one, channel)}), nil
}

// bookmarksChanged has a channel's screens read its top anew, those of the
// servers it is shared with too: they hear of its tabs.
func (w *web) bookmarksChanged(ctx context.Context, me caller, channel store.Channel) {
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event(slackapi.Fields(bookmarksChangedEventWire{Type: bookmarksChangedEvent, Channel: channel.ID})))
	}
	w.announceTabs(ctx, me, channel)
}

func (w *web) bookmarksRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.bookmarking(ctx, call, tabInside)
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
