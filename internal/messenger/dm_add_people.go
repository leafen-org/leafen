package messenger

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Adding people to a direct message or a group one: the group direct message of
// them all opens — made if it isn't there yet —, and the conversation's history
// from the time its adder chose (history: unix seconds, "start" for all of it,
// none if left out) moves into it, the messenger's bot saying so in both; each
// reader's screen says those lines in their language (historyMovedOut,
// historyMovedIn). What moved stays moved. A direct message shared with another
// server moves nothing.

const (
	historyMovedOut = "conversation_history_moved"
	historyMovedIn  = "conversation_history_moved_in"
)

func (w *web) registerAddToDirect(api *slackapi.API) {
	api.Handle(conversationsAddToDirectMethod, slackapi.Method{Authed: true, Effect: slackapi.Changing, Run: w.conversationsAddToDirect})
}

func (w *web) conversationsAddToDirect(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	from, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	switch {
	case from.Kind != "im" && from.Kind != "mpim":
		return nil, slackapi.Refuse("method_not_supported_for_channel_type")
	case !from.IsMember:
		return nil, slackapi.Refuse("not_in_channel")
	}
	added := listed(call, "users")
	if len(added) == 0 {
		return nil, slackapi.Refuse("no_user")
	}
	since, moving, err := historySince(arg(call, "history"))
	if err != nil {
		return nil, err
	}
	if moving && (from.ExtShared || from.Copy) {
		return nil, slackapi.Refuse("method_not_supported_for_channel_type")
	}
	there, err := me.data.MemberIDs(ctx, from.PK)
	if err != nil {
		return nil, err
	}
	// The group of them all, as conversations.open finds or makes it.
	opening := *call
	opening.Method, opening.Args = conversationsOpenMethod, map[string]any{"users": strings.Join(append(there, added...), ",")}
	answer, err := w.conversationsOpen(ctx, &opening)
	if err != nil {
		return nil, err
	}
	opened, _ := answer["channel"].(*conversationOpenedWire)
	if opened == nil {
		return nil, slackapi.Refuse("channel_not_found")
	}
	group, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, opened.ID)
	if err != nil {
		return nil, err
	}
	if group.PK == from.PK {
		return nil, slackapi.Refuse("already_in_channel")
	}
	var moved int64
	if moving && !group.ExtShared && !group.Copy {
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			moved, err = writer.MoveHistory(from.PK, group.PK, since)
			return err
		}); err != nil {
			return nil, err
		}
	}
	if moved > 0 {
		w.sayHistoryMoved(ctx, me, from, group)
		w.tellHistoryChanged(ctx, me.data, from.PK)
		w.tellHistoryChanged(ctx, me.data, group.PK)
	}
	return slackapi.Answer(conversationsAddToDirectAnswer{Channel: conversationOpenedWire{ID: group.ID}, Moved: moved}), nil
}

// historySince is where the history to move begins, in the messages'
// microseconds: none, all of it ("start"), or from a time in unix seconds.
func historySince(history string) (int64, bool, error) {
	switch history {
	case "", "none":
		return 0, false, nil
	case "start":
		return 0, true, nil
	}
	seconds, err := strconv.ParseInt(history, 10, 64)
	if err != nil || seconds < 0 {
		return 0, false, slackapi.Refuse("invalid_arguments")
	}
	return time.Unix(seconds, 0).UnixMicro(), true, nil
}

// sayHistoryMoved has the messenger's bot say in both conversations that
// messages moved: words for readers with no screen of the messenger's, and what
// moved where for its screens to say in each reader's language.
func (w *web) sayHistoryMoved(ctx context.Context, me caller, from, to store.Channel) {
	// The line where they left names the group's people, as the reader's screen calls it.
	people, _ := me.data.MemberIDs(ctx, to.PK)
	say := func(channel store.Channel, event, other, text string, people []string) {
		payload := map[string]any{"user": me.user.ID, "conversation": other}
		if people != nil {
			payload["people"] = people
		}
		about, _ := json.Marshal(map[string]any{"event_type": event, "event_payload": payload})
		metadata, _ := json.Marshal(map[string]string{"slackbot": "1", "event": string(about)})
		var ts, read int64
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			var err error
			ts, err = writer.Post(store.Message{Conversation: channel.PK, Text: text, Metadata: string(metadata), At: w.now()})
			if err != nil {
				return err
			}
			if err := writer.ReadOwn(channel.PK, me.user.PK, 0, ts); err != nil {
				return err
			}
			read, err = writer.ReadCursor(channel.PK, me.user.PK)
			return err
		}); err != nil {
			return
		}
		if posted, err := me.data.Message(ctx, channel.PK, ts); err == nil {
			w.sendMessage(ctx, me, channel, messageObject(posted, nil, me.workspace.ID))
		}
		// The bot's line is of what the caller did: it is no news on their screens.
		if unread, err := me.data.UnreadAfter(ctx, channel.PK, read); err == nil {
			w.tellMarked(me, channel, read, unread)
		}
	}
	say(from, historyMovedOut, to.ID, "<@"+me.user.ID+"> moved some of the messages from this conversation to <#"+to.ID+">.", people)
	say(to, historyMovedIn, from.ID, "<@"+me.user.ID+"> brought messages here from an earlier conversation.", nil)
}

// guestAddsToDirect decides a guest's adding people to a direct message as
// opening the group of them all (guestOpens).
func (w *web) guestAddsToDirect(ctx context.Context, me caller, single bool, call *slackapi.Call) error {
	from, err := w.conversation(ctx, me, call)
	if err != nil {
		// Where there is none, the method answers.
		return nil
	}
	there, err := me.data.MemberIDs(ctx, from.PK)
	if err != nil {
		return err
	}
	opening := *call
	opening.Args = map[string]any{"users": strings.Join(append(there, listed(call, "users")...), ",")}
	return w.guestOpens(ctx, me, single, &opening)
}
