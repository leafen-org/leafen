package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What a channel's line says as its topic or description is set, before it.
const (
	topicSet   = "set the channel topic: "
	purposeSet = "set the channel description: "
)

// maxTopic is how long a channel's topic or description may be, as Slack's.
const maxTopic = 250

// maxGroup is how many people a group direct message may have besides the
// one who opens it, as Slack's (nine in all).
const maxGroup = 8

func (w *web) registerChannels(api *slackapi.API) {
	api.Handle(conversationsOpenMethod, changing(w.conversationsOpen))
	api.Handle(conversationsLeaveMethod, changing(w.conversationsLeave))
	api.Handle(conversationsRenameMethod, changing(w.conversationsRename))
	api.Handle(conversationsSetTopicMethod, changing(w.conversationsSetTopic))
	api.Handle(conversationsSetPurposeMethod, changing(w.conversationsSetPurpose))
	api.Handle(conversationsKickMethod, changing(w.conversationsKick))
	w.registerChannelRoles(api)
}

// mayManage says whether the caller may manage a channel's people: a
// workspace admin or owner, or one of its channel managers — who on Slack
// remove people and make channel managers.
func (w *web) mayManage(ctx context.Context, me caller, channel store.Channel) (bool, error) {
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return false, err
	}
	if self.Role == "primary_owner" || self.Role == "owner" || self.Role == "admin" {
		return true, nil
	}
	managers, err := me.data.Managers(ctx, channel.PK)
	return slices.Contains(managers, me.user.ID), err
}

// conversationsKick takes someone else out of a channel. As on Slack, a line
// says they left where leaving says one (store.JoinLineSaid); they and its
// people hear of it on the live line.
func (w *web) conversationsKick(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.channelOf(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if channel.General {
		return nil, slackapi.Refuse("cant_kick_from_general")
	}
	target, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user"))
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("user_not_found")
	} else if err != nil {
		return nil, err
	}
	if target.PK == me.user.PK {
		return nil, slackapi.Refuse("cant_kick_self")
	}
	// Anyone of a private channel takes people out of it, as Slack's account
	// types have it (a guest never: guests.go); a public channel's people,
	// its managers and the workspace's administrators.
	if channel.Kind == "private" && channel.IsMember {
		return slackapi.Result{}, w.takeOut(ctx, me, channel, target)
	}
	if may, err := w.mayManage(ctx, me, channel); err != nil {
		return nil, err
	} else if !may {
		return nil, slackapi.Refuse("restricted_action")
	}
	return slackapi.Result{}, w.takeOut(ctx, me, channel, target)
}

// takeOut takes someone out of a channel; they and its people hear of it,
// and a line says so where leaving says one — Slack's channel_leave, as when
// they leave by themselves; a channel another server keeps says it there.
func (w *web) takeOut(ctx context.Context, me caller, channel store.Channel, target store.Person) error {
	shown, err := joinLinesShown(ctx, me.data, me.workspace.ID)
	if err != nil {
		return err
	}
	_, elsewhere := w.hostElsewhere(ctx, me.data, channel)
	var left bool
	var line int64
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		if left, err = writer.Leave(channel.PK, target.PK); err != nil || !left || elsewhere {
			return err
		}
		if said, err := writer.JoinLineSaid(channel.PK, false, shown); err != nil || !said {
			return err
		}
		line, err = writer.Post(store.Message{Conversation: channel.PK, User: target.PK, Subtype: "channel_leave", At: w.now()})
		return err
	})
	if err != nil {
		return err
	}
	if !left {
		return slackapi.Refuse("not_in_channel")
	}
	if line > 0 {
		w.sendMessage(ctx, me, channel, map[string]any{"type": "message", "subtype": "channel_leave", "user": target.ID, "text": "", "ts": store.TS(line)})
	}
	w.canvases.recheckPerson(target.PK)
	if target.Kind != "remote" {
		w.tellLeft(ctx, me.data, channel, target.ID)
	}
	gone := leftEvent(channel, target.ID, me.user.ID)
	if target.AccountID != "" {
		w.live.Send([]string{target.AccountID}, gone)
	} else {
		// A bot has no screens: its app hears it all the same.
		w.live.Send(nil, gone)
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "member_left_channel", "user": target.ID, "channel": channel.ID,
			"channel_type": memberChannelType(channel.Kind), "team": me.workspace.ID})
	}
	return nil
}

// leftEvent tells whoever left a channel that they did — Slack's
// channel_left, group_left for a private channel —, and no one else: an app
// hears it of its own bot, or by the token of the person who left (selfKey).
// actor is who took them out, "" when they left by themselves.
func leftEvent(channel store.Channel, user, actor string) realtime.Event {
	event := realtime.Event{"type": "channel_left", "channel": channel.ID, selfKey: user}
	if channel.Kind == "private" {
		event["type"] = "group_left"
	}
	if actor != "" {
		event["actor_id"] = actor
	}
	return event
}

// conversationsOpen opens a direct message with one person, or a group
// direct message with two to eight: the one they already have, else a new
// one.
func (w *web) conversationsOpen(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if channel := arg(call, "channel"); channel != "" {
		found, err := w.conversation(ctx, me, call)
		if err != nil {
			return nil, err
		}
		if err := w.putAway(ctx, me, found, false); err != nil {
			return nil, err
		}
		return opened(found.ID, true), nil
	}
	// One person of another server: direct messages shared with it.
	if one := strings.TrimSpace(arg(call, "users")); one != "" && !strings.Contains(one, ",") {
		if pk, kind, err := me.data.UserPK(ctx, one); err == nil && kind == "remote" {
			server, theirs, err := me.data.RemotePerson(ctx, one)
			if err != nil {
				return nil, slackapi.Refuse("user_not_found")
			}
			return w.openRemoteDM(ctx, me, pk, server, theirs, call)
		}
	}
	// Some of them of other servers: a group shared with theirs.
	if named := strings.Split(arg(call, "users"), ","); len(named) > 1 && remoteInGroup(ctx, me.data, named) {
		return w.openRemoteGroup(ctx, me, named, call)
	}
	others := []int64{}
	for _, id := range strings.Split(arg(call, "users"), ",") {
		if id = strings.TrimSpace(id); id == "" {
			continue
		}
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) || (err == nil && !person.Here()) {
			return nil, slackapi.Refuse("user_not_found")
		}
		if err != nil {
			return nil, err
		}
		// One who has left — their account deleted or switched off, or gone
		// from the workspace — takes no new conversation, as Slack's.
		if person.Deactivated {
			return nil, slackapi.Refuse("user_disabled")
		}
		if person.PK != me.user.PK && !slices.Contains(others, person.PK) {
			others = append(others, person.PK)
		}
	}
	// Neither a conversation nor anyone named: none is found, as Slack's.
	if len(others) == 0 && !strings.Contains(arg(call, "users"), me.user.ID) {
		return nil, slackapi.Refuse("channel_not_found")
	}
	if len(others) > maxGroup {
		return nil, slackapi.Refuse("too_many_users")
	}
	kind := "im"
	var found string
	if len(others) > 1 {
		kind = "mpim"
		found, err = me.data.GroupMessage(ctx, me.workspace.Org, append([]int64{me.user.PK}, others...))
	} else {
		other := me.user.PK
		if len(others) == 1 {
			other = others[0]
		}
		found, err = me.data.DirectMessage(ctx, me.workspace.Org, me.user.PK, other)
	}
	if err == nil {
		if there, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, found); err == nil && arg(call, "prevent_creation") == "" {
			if err := w.putAway(ctx, me, there, false); err != nil {
				return nil, err
			}
		}
		return opened(found, true), nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	// prevent_creation only asks whether it is there, as Slack's (its
	// new-message screen showing a conversation so far before anything is sent).
	if arg(call, "prevent_creation") == "true" || arg(call, "prevent_creation") == "1" {
		return slackapi.Answer(conversationsOpenAnswer{NoOp: true}), nil
	}
	if err := w.unparted(ctx, me, kind, append([]int64{me.user.PK}, others...)); err != nil {
		return nil, err
	}
	var made store.Made
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		made, err = writer.Conversation(store.Conversation{
			Kind: kind, Org: me.workspace.Org, CreatedBy: me.user.PK, At: w.now(), Members: append([]int64{me.user.PK}, others...),
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	if made.There {
		return opened(made.ID, true), nil
	}
	// Made now: the opener's other screens put it on their list too.
	w.sayOpen(me, kind, made.ID, true)
	return opened(made.ID, false), nil
}

// channelOf is a channel the caller is in, for a method that changes it.
func (w *web) channelOf(ctx context.Context, me caller, call *slackapi.Call) (store.Channel, error) {
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return channel, err
	}
	switch {
	case channel.Kind != "public" && channel.Kind != "private":
		return channel, slackapi.Refuse("method_not_supported_for_channel_type")
	case channel.Archived:
		return channel, slackapi.Refuse("is_archived")
	case !channel.IsMember:
		return channel, slackapi.Refuse("not_in_channel")
	}
	return channel, nil
}

// conversationsLeave takes the caller out of a channel, with a line that
// says so where one is said (store.JoinLineSaid); its people hear of it on
// the live line.
func (w *web) conversationsLeave(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	switch {
	case channel.Kind != "public" && channel.Kind != "private":
		return nil, slackapi.Refuse("method_not_supported_for_channel_type")
	case channel.General:
		return nil, slackapi.Refuse("cant_leave_general")
	case channel.Archived:
		return nil, slackapi.Refuse("is_archived")
	case !channel.IsMember:
		return slackapi.Answer(conversationsLeaveAnswer{NotInChannel: true}), nil
	}
	shown, err := joinLinesShown(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	// A line says so, where one does (store.JoinLineSaid).
	var line int64
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if _, err := writer.Leave(channel.PK, me.user.PK); err != nil {
			return err
		}
		if said, err := writer.JoinLineSaid(channel.PK, false, shown); err != nil || !said {
			return err
		}
		line, err = writer.Post(store.Message{Conversation: channel.PK, User: me.user.PK, Subtype: "channel_leave", At: w.now()})
		return err
	})
	if err != nil {
		return nil, err
	}
	if line > 0 {
		w.sendMessage(ctx, me, channel, map[string]any{"type": "message", "subtype": "channel_leave", "user": me.user.ID, "text": "", "ts": store.TS(line)})
	}
	w.canvases.recheckPerson(me.user.PK)
	w.tellLeft(ctx, me.data, channel, me.user.ID)
	var mine []string
	if me.account.UserID != "" {
		mine = []string{me.account.UserID}
	}
	w.live.Send(mine, leftEvent(channel, me.user.ID, ""))
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "member_left_channel", "user": me.user.ID, "channel": channel.ID,
			"channel_type": memberChannelType(channel.Kind), "team": me.workspace.ID})
	}
	return slackapi.Result{}, nil
}

// conversationsRename gives a channel a new name, under the rule a new
// channel's name follows; the workspace's general channel is renamed by its
// admins alone.
func (w *web) conversationsRename(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if group, err := w.conversation(ctx, me, call); err == nil && group.Kind == "mpim" {
		return w.nameGroup(ctx, me, call, group)
	}
	channel, err := w.channelOf(ctx, me, call)
	if err != nil {
		return nil, err
	}
	name, err := channelName(call)
	if err != nil {
		return nil, err
	}
	if channel.General {
		self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
		if err != nil {
			return nil, err
		}
		if self.Role != "primary_owner" && self.Role != "owner" && self.Role != "admin" {
			return nil, slackapi.Refuse("not_authorized")
		}
	}
	return w.renameChannel(ctx, me, channel, name)
}

// renameChannel gives a channel another name and tells whoever sees it.
func (w *web) renameChannel(ctx context.Context, me caller, channel store.Channel, name string) (slackapi.Result, error) {
	if name == channel.Name {
		return slackapi.Answer(conversationsChannelAnswer{Channel: conversationObject(me, channel, nil)}), nil
	}
	if taken, err := me.data.NameTakenIn(ctx, me.workspace.Org, name, w.channelPlaces(ctx, me, channel), channel.PK); err != nil {
		return nil, err
	} else if taken {
		return nil, slackapi.Refuse("name_taken")
	}
	said, err := w.saySet(ctx, me, channel, func(writer *store.Writer) error { return writer.Rename(channel.PK, name) },
		"channel_name", "renamed the channel from \""+channel.Name+"\" to \""+name+"\"",
		map[string]string{"old_name": channel.Name, "name": name})
	if err != nil {
		return nil, err
	}
	renamed := map[string]any{"id": channel.ID, "name": name, "created": channel.CreatedAt}
	if channel.Kind == "public" {
		w.sendToPlaces(ctx, me, channel, realtime.Event{"type": "channel_rename", "channel": renamed})
	} else if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "group_rename", "channel": renamed})
	}
	return slackapi.Answer(conversationsChannelAnswer{Channel: conversationObject(me, said, nil)}), nil
}

func (w *web) conversationsSetTopic(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.setAbout(ctx, call, "topic")
}

func (w *web) conversationsSetPurpose(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.setAbout(ctx, call, "purpose")
}

// setAbout sets a channel's topic or purpose — anyone in the channel may —
// and says so in it, as Slack does.
func (w *web) setAbout(ctx context.Context, call *slackapi.Call, field string) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	// A group direct message has a topic too, as Slack's (its details' "주제").
	var channel store.Channel
	if group, err := w.conversation(ctx, me, call); err == nil && group.Kind == "mpim" && field == "topic" {
		if !group.IsMember {
			return nil, slackapi.Refuse("not_in_channel")
		}
		channel = group
	} else if channel, err = w.channelOf(ctx, me, call); err != nil {
		return nil, err
	}
	value, _ := call.Args[field].(string)
	if utf8.RuneCountInString(value) > maxTopic {
		return nil, slackapi.Refuse("too_long")
	}
	now := w.now()
	set := func(writer *store.Writer) error { return writer.SetTopic(channel.PK, value, me.user.PK, now) }
	words := topicSet + value
	if channel.Kind == "mpim" {
		words = "set the conversation topic: " + value
	}
	if field == "purpose" {
		set = func(writer *store.Writer) error { return writer.SetPurpose(channel.PK, value, me.user.PK, now) }
		words = purposeSet + value
	}
	said, err := w.saySet(ctx, me, channel, set, "channel_"+field, words, map[string]string{field: value})
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(conversationsChannelAnswer{Channel: conversationObject(me, said, nil)}), nil
}

// saySet changes a channel and posts the line saying so, with its fields,
// to its people; it answers the channel as it now is.
func (w *web) saySet(ctx context.Context, me caller, channel store.Channel, change func(*store.Writer) error,
	subtype, text string, fields map[string]string) (store.Channel, error) {
	metadata, _ := json.Marshal(fields)
	var ts int64
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := change(writer); err != nil {
			return err
		}
		var err error
		ts, err = writer.Post(store.Message{Conversation: channel.PK, User: me.user.PK, Subtype: subtype, Text: text,
			Metadata: string(metadata), At: w.now()})
		if err != nil {
			return err
		}
		return writer.ReadOwn(channel.PK, me.user.PK, 0, ts)
	})
	if err != nil {
		return channel, err
	}
	now, err := me.data.ChannelByPK(ctx, me.user.PK, channel.PK)
	if err != nil {
		return channel, err
	}
	message := map[string]any{"type": "message", "subtype": subtype, "user": me.user.ID, "text": text, "ts": store.TS(ts)}
	for key, value := range fields {
		message[key] = value
	}
	w.sendMessage(ctx, me, now, message)
	return now, nil
}
