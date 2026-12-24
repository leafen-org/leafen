package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Huddles: one to a conversation, begun and joined by anyone in it, over when
// the last of them leaves. A message stands for it in the conversation
// (huddle_thread, its room as the Web API's message has it), saying who is in
// it and, after, how long it went on; what is written in it is that message's
// thread — or, one begun in a thread, that thread, its message a reply there
// also sent to the conversation (huddles_thread.go). Who is in one lives with
// the sound's relay (package huddle); the file keeps who came and went.

func (w *web) registerHuddles(api *slackapi.API) {
	api.Handle("huddles.join", changing(w.huddlesJoin))
	api.Handle("huddles.leave", changing(w.huddlesLeave))
	api.Handle("huddles.list", reading(w.huddlesList))
	api.Handle("huddles.setTopic", changing(w.huddlesSetTopic))
	api.Handle("huddles.setTheme", changing(w.huddlesSetTheme))
	api.Handle("huddles.invite", changing(w.huddlesInvite))
}

const huddleSubtype = "huddle_thread"

// roomObject is a huddle as the Web API's messages carry it.
func (w *web) roomObject(ctx context.Context, data *store.Store, workspace store.Workspace, channel string, one store.Huddle) (map[string]any, error) {
	all, now, err := data.HuddlePeople(ctx, one.ID)
	if err != nil {
		return nil, err
	}
	people, err := data.PeopleByPK(ctx, workspace, append(slices.Clone(all), one.CreatedBy))
	if err != nil {
		return nil, err
	}
	named := func(pks []int64) []string {
		list := []string{}
		for _, pk := range pks {
			list = append(list, people[pk].ID)
		}
		return list
	}
	return map[string]any{"id": one.ID, "call_family": "huddle", "name": one.Topic, "created_by": people[one.CreatedBy].ID, "date_start": one.StartedAt, "date_end": one.EndedAt,
		"participants": named(now), "participant_history": named(all), "has_ended": one.EndedAt != 0, "channels": []string{channel}, "thread_root_ts": store.TS(one.ThreadRoot()),
		"theme": w.huddles.Theme(one.ID)}, nil
}

// huddlePlace is the conversation a call's huddle is in, its caller in it.
func (w *web) huddlePlace(ctx context.Context, call *slackapi.Call) (caller, store.Channel, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.Channel{}, err
	}
	if me.app != "" {
		return me, store.Channel{}, slackapi.Refuse("not_allowed_token_type")
	}
	channel, err := w.conversation(ctx, me, call)
	if err == nil && !channel.IsMember {
		err = slackapi.Refuse("not_in_channel")
	}
	if err == nil && channel.Archived {
		err = slackapi.Refuse("is_archived")
	}
	return me, channel, err
}

// huddlesJoin joins the huddle of a conversation, beginning one where none
// goes on, and answers the ticket its sound and pictures open with. Someone
// whose lines were cut comes back to the one they were in (room), or to none
// where it is over: they begin no other. One begun with a thread named
// (thread_ts) begins in that thread; where one goes on already, that one is
// joined, as a conversation has one at a time.
func (w *web) huddlesJoin(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.huddlePlace(ctx, call)
	if err != nil {
		return nil, err
	}
	// The media server starts before the person is counted in: from then on
	// they are out again unless their lines open soon (huddle.Grace).
	w.media.Ready()
	answer, huddle, err := w.joinHuddle(ctx, me, channel, arg(call, "room"), arg(call, "thread_ts"))
	if err != nil {
		return nil, err
	}
	// LiveKit carries it, but where it fell to its own lines or this server
	// can't run it: without a place there a screen takes the lines.
	if !w.huddles.Own(huddle) {
		if origin, err := w.api.Origin(call); err == nil {
			if place, err := w.media.Join(huddle, me.user.ID, me.account.Name, origin); err == nil {
				answer["media"] = place
			}
		}
	}
	return answer, nil
}

func (w *web) joinHuddle(ctx context.Context, me caller, channel store.Channel, back, thread string) (slackapi.Result, string, error) {
	w.huddleMu.Lock()
	defer w.huddleMu.Unlock()
	one, err := me.data.OpenHuddle(ctx, channel.PK)
	begun := errors.Is(err, store.ErrNotFound)
	if err != nil && !begun {
		return nil, "", err
	}
	if back != "" && (begun || one.ID != back) {
		return nil, "", slackapi.Refuse("room_not_found")
	}
	if err := w.unpartedIn(ctx, me, channel, "call"); err != nil {
		return nil, "", err
	}
	if begun {
		// Its people of the other server could neither hear of it nor come.
		if _, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
			return nil, "", slackapi.Refuse("channel_kept_elsewhere")
		}
		rules, err := me.data.RulesOfChannel(ctx, channel.PK)
		if err != nil {
			return nil, "", err
		}
		if rules.Huddle != nil && !rules.Huddle.Enabled {
			return nil, "", slackapi.Refuse("restricted_action")
		}
		// A frontline member joins one and begins none.
		if err := w.frontlineKept(ctx, me, "restricted_action"); err != nil {
			return nil, "", err
		}
		in, err := w.huddleThread(ctx, me, channel, thread)
		if err != nil {
			return nil, "", err
		}
		if one, err = w.beginHuddle(ctx, me, channel, in); err != nil {
			return nil, "", err
		}
	}
	ticket, room := w.huddles.Join(one.ID, me.user.ID, me.account)
	if !room {
		return nil, "", slackapi.Refuse("huddle_full")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.JoinHuddle(one.ID, me.user.PK, w.now()) }); err != nil {
		w.huddles.Leave(one.ID, me.user.ID)
		return nil, "", err
	}
	object, err := w.huddleChanged(ctx, me, channel, one, begun)
	if err != nil {
		return nil, "", err
	}
	w.tellHuddleState(ctx, me.data, one.ID, me.user.ID, true)
	if begun && channel.Kind != "public" && channel.Kind != "private" {
		w.ring(ctx, me, channel, object, nil)
	}
	return slackapi.Result{"room": object, "ticket": ticket, "channel": channel.ID}, one.ID, nil
}

// What a call's message says as words alone, while it goes on and after; the
// screens say it in the reader's language.
const (
	callStarted  = "A call started"
	callHappened = "There was a call"
)

// beginHuddle begins one, with the message that stands for it: in a thread
// (0 for none), a reply there also sent to the conversation.
func (w *web) beginHuddle(ctx context.Context, me caller, channel store.Channel, thread int64) (store.Huddle, error) {
	id, err := ids.Named("R", 15)
	if err != nil {
		return store.Huddle{}, err
	}
	one := store.Huddle{ID: id, Conversation: channel.PK, Thread: thread, CreatedBy: me.user.PK, StartedAt: w.now().Unix()}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		one.TS, err = writer.Post(store.Message{Conversation: channel.PK, User: me.user.PK, ThreadTS: thread, Broadcast: thread != 0, Subtype: huddleSubtype,
			Text: callStarted, At: w.now()})
		if errors.Is(err, store.ErrNoThread) {
			return slackapi.Refuse("thread_not_found")
		}
		if err != nil {
			return err
		}
		if err := writer.ReadOwn(channel.PK, me.user.PK, 0, one.TS); err != nil {
			return err
		}
		return writer.StartHuddle(one)
	})
	return one, err
}

// huddleChanged puts how a huddle stands on its message and tells its
// conversation's people.
func (w *web) huddleChanged(ctx context.Context, me caller, channel store.Channel, one store.Huddle, begun bool) (map[string]any, error) {
	object, err := w.roomObject(ctx, me.data, me.workspace, channel.ID, one)
	if err != nil {
		return nil, err
	}
	room, err := json.Marshal(object)
	if err != nil {
		return nil, err
	}
	metadata, _ := json.Marshal(map[string]string{"room": string(room)})
	before, err := me.data.Message(ctx, channel.PK, one.TS)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	text := callStarted
	if one.EndedAt != 0 {
		text = callHappened
	}
	// Its message may have been deleted meanwhile: the huddle goes on.
	if err == nil && !before.Deleted {
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			return writer.SetSaid(channel.PK, one.TS, text, "", string(metadata))
		}); err != nil {
			return nil, err
		}
		after, err := me.data.Message(ctx, channel.PK, one.TS)
		if err != nil {
			return nil, err
		}
		if begun {
			// As said: one begun in a thread with the message it answers.
			_, told, err := w.standing(ctx, me, channel, one.TS)
			if err != nil {
				return nil, err
			}
			w.sendMessage(ctx, me, channel, slackapi.Fields(told))
		} else {
			w.announceChanged(ctx, me, channel, before, after)
		}
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "huddle_changed", "channel": channel.ID, "room": object})
	}
	return object, nil
}

// ring tells people they are wanted in a huddle: a direct message's others
// as one begins there, or those asked.
func (w *web) ring(ctx context.Context, me caller, channel store.Channel, room map[string]any, wanted []int64) {
	if wanted == nil {
		members, err := me.data.ConversationMemberPKs(ctx, channel.PK)
		if err != nil {
			return
		}
		wanted = members
	}
	wanted = slices.DeleteFunc(slices.Clone(wanted), func(user int64) bool { return user == me.user.PK })
	accounts, err := me.data.AccountsOf(ctx, wanted)
	if err != nil {
		return
	}
	for user, account := range accounts {
		// Not whoever keeps their notices quiet.
		prefs, err := me.data.Prefs(ctx, user)
		if err != nil || dndFromPrefs(prefs, w.now()).Paused {
			continue
		}
		w.live.Send([]string{account}, realtime.Event{"type": "huddle_invite", "channel": channel.ID, "room": room, "user": me.user.ID})
	}
}

// huddle is the one a call names, going on, its caller in its conversation.
func (w *web) huddle(ctx context.Context, call *slackapi.Call) (caller, store.Channel, store.Huddle, error) {
	return w.huddleOf(ctx, call, false)
}

// huddleOf is the one a call names, its caller in its conversation; one
// over too where ended allows it, as a topic is still put on a past huddle
// from the Huddles view.
func (w *web) huddleOf(ctx context.Context, call *slackapi.Call, ended bool) (caller, store.Channel, store.Huddle, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.Channel{}, store.Huddle{}, err
	}
	one, err := me.data.HuddleByID(ctx, arg(call, "room"))
	if err != nil {
		return me, store.Channel{}, one, found(err, "room_not_found")
	}
	channel, err := me.data.ChannelByPK(ctx, me.user.PK, one.Conversation)
	if err != nil || !channel.IsMember || (one.EndedAt != 0 && !ended) {
		return me, channel, one, errors.Join(found(err, "room_not_found"), slackapi.Refuse("room_not_found"))
	}
	return me, channel, one, nil
}

func (w *web) huddlesLeave(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, one, err := w.huddle(ctx, call)
	if err != nil {
		return nil, err
	}
	w.huddles.Leave(one.ID, me.user.ID)
	return slackapi.Result{}, nil
}

// huddleLeft is told by the relay that someone is out of a huddle: the last
// one out ends it.
func (w *web) huddleLeft(id, person string) {
	data := w.service.Data()
	if data == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	w.huddleMu.Lock()
	defer w.huddleMu.Unlock()
	one, err := data.HuddleByID(ctx, id)
	if err != nil || one.EndedAt != 0 {
		return
	}
	over := len(w.huddles.Here(id)) == 0
	if over {
		w.media.End(ctx, id)
	} else {
		w.media.Leave(ctx, id, person)
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		user, err := writer.UserNumber(person)
		if err != nil {
			return err
		}
		if err := writer.LeaveHuddle(id, user, w.now()); err != nil || !over {
			return err
		}
		return writer.EndHuddle(id, w.now())
	}); err != nil {
		return
	}
	w.tellHuddle(ctx, data, id)
	w.tellHuddleState(ctx, data, id, person, false)
}

// tellHuddle says how a huddle stands now, where no one's call does.
func (w *web) tellHuddle(ctx context.Context, data *store.Store, id string) {
	one, err := data.HuddleByID(ctx, id)
	if err != nil {
		return
	}
	channel, err := data.ChannelByPK(ctx, one.CreatedBy, one.Conversation)
	if err != nil {
		return
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return
	}
	for _, workspace := range workspaces {
		if workspace.Org == channel.Org {
			_, _ = w.huddleChanged(ctx, caller{data: data, workspace: workspace, user: store.User{PK: one.CreatedBy}}, channel, one, false)
			return
		}
	}
}

// endHuddles ends those a server that stopped left going on: their sound
// went with it.
func (w *web) endHuddles() {
	data := w.service.Data()
	for data == nil {
		time.Sleep(2 * time.Second)
		data = w.service.Data()
	}
	ctx := context.Background()
	open, err := data.OpenHuddles(ctx)
	if err != nil {
		return
	}
	for _, one := range open {
		w.huddleMu.Lock()
		if len(w.huddles.Here(one.ID)) == 0 {
			// Those still in it go out of it with it: the status it put on
			// them comes off, as it does when they leave.
			in := w.stillInHuddle(ctx, data, one)
			if data.Write(ctx, func(writer *store.Writer) error { return writer.EndHuddle(one.ID, w.now()) }) == nil {
				w.tellHuddle(ctx, data, one.ID)
				for _, person := range in {
					w.tellHuddleState(ctx, data, one.ID, person, false)
				}
			}
		}
		w.huddleMu.Unlock()
	}
	w.endHuddleStatuses(ctx, data)
}

// stillInHuddle are the IDs of those a huddle has in it by what is stored.
func (w *web) stillInHuddle(ctx context.Context, data *store.Store, one store.Huddle) []string {
	_, now, err := data.HuddlePeople(ctx, one.ID)
	if err != nil || len(now) == 0 {
		return nil
	}
	channel, err := data.ChannelByPK(ctx, one.CreatedBy, one.Conversation)
	if err != nil {
		return nil
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return nil
	}
	for _, workspace := range workspaces {
		if workspace.Org != channel.Org {
			continue
		}
		people, err := data.PeopleByPK(ctx, workspace, now)
		if err != nil {
			return nil
		}
		ids := []string{}
		for _, pk := range now {
			if person, ok := people[pk]; ok {
				ids = append(ids, person.ID)
			}
		}
		return ids
	}
	return nil
}

func (w *web) huddlesSetTopic(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, one, err := w.huddleOf(ctx, call, true)
	if err != nil {
		return nil, err
	}
	if channel.Archived {
		return nil, slackapi.Refuse("is_archived")
	}
	topic := strings.TrimSpace(arg(call, "topic"))
	if utf8.RuneCountInString(topic) > 100 {
		return nil, slackapi.Refuse("too_long")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetHuddleTopic(one.ID, topic) }); err != nil {
		return nil, err
	}
	one.Topic = topic
	room, err := w.huddleChanged(ctx, me, channel, one, false)
	return slackapi.Result{"room": room}, err
}

// huddlesInvite rings people of the conversation for a huddle.
func (w *web) huddlesInvite(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, one, err := w.huddle(ctx, call)
	if err != nil {
		return nil, err
	}
	wanted := []int64{}
	for _, id := range strings.Split(arg(call, "users"), ",") {
		person, err := me.data.PersonByID(ctx, me.workspace, strings.TrimSpace(id))
		if err != nil {
			return nil, found(err, "user_not_found")
		}
		in, err := me.data.ChannelByPK(ctx, person.PK, channel.PK)
		if err != nil || !in.IsMember {
			return nil, errors.Join(found(err, "user_not_in_channel"), slackapi.Refuse("user_not_in_channel"))
		}
		wanted = append(wanted, person.PK)
	}
	room, err := w.roomObject(ctx, me.data, me.workspace, channel.ID, one)
	if err != nil {
		return nil, err
	}
	w.ring(ctx, me, channel, room, wanted)
	return slackapi.Result{}, nil
}
