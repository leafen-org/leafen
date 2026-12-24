package messenger

import (
	"context"
	"encoding/json"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// How far a person has read their conversations, as the Web API sets it
// (conversations.mark) and as ⇧Esc does for all of them.

func (w *web) conversationsMark(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if !channel.IsMember {
		return nil, slackapi.Refuse("not_in_channel")
	}
	ts, ok := store.ParseTS(arg(call, "ts"))
	if !ok {
		return nil, slackapi.Refuse("invalid_timestamp")
	}
	// The cursor goes where it is told, back too (marking a message unread) —
	// unless the call says only to go on (forward), as a screen showing a
	// message does, whose word may come late.
	stood := false
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if !flag(call, "forward") {
			return writer.MarkRead(channel.PK, me.user.PK, ts)
		}
		was, err := writer.ReadCursor(channel.PK, me.user.PK)
		if err != nil {
			return err
		}
		stood = was == ts
		if err := writer.ReadUpTo([]store.ReadPosition{{Conversation: channel.PK, User: me.user.PK, TS: ts}}); err != nil {
			return err
		}
		ts, err = writer.ReadCursor(channel.PK, me.user.PK)
		return err
	})
	if err != nil {
		return nil, err
	}
	unread, err := me.data.UnreadAfter(ctx, channel.PK, ts)
	if err != nil {
		return nil, err
	}
	// The person's other windows hear where it is and how many are left unread —
	// nothing where a conversation read to its end before was opened again.
	if stood && unread == 0 {
		return slackapi.Result{}, nil
	}
	w.tellMarked(me, channel, ts, unread)
	return slackapi.Result{}, nil
}

// tellMarked has a person's windows know how far they have read a
// conversation, and how many are left unread in it.
func (w *web) tellMarked(me caller, channel store.Channel, ts int64, unread int) {
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": channelType(channel.Kind) + "_marked", "channel": channel.ID, "ts": store.TS(ts),
		"unread_count": unread, "unread_count_display": unread})
}

// markAll reads every conversation of the caller's to its end, and all their
// activity, on ⇧Esc (the Web API has no method for it; this one's name is
// ours). It answers what takes that back, and given it as undo does: the
// person's other windows hear that all is read, or isn't after all.
func (w *web) markAll(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if undo := arg(call, "undo"); undo != "" {
		return w.unmarkAll(ctx, me, undo)
	}
	at := w.now()
	var before []store.ReadBefore
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		before, err = writer.ReadAll(me.user.PK, at)
		return err
	})
	if err != nil {
		return nil, err
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "all_marked"})
	undo, err := json.Marshal(markedAll{At: at.UnixMicro(), Read: before})
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(conversationsMarkAllAnswer{Undo: string(undo)}), nil
}

// markedAll is what markAll was: when, and how far each conversation that had
// something unread had been read.
type markedAll struct {
	At   int64              `json:"at"`
	Read []store.ReadBefore `json:"read"`
}

func (w *web) unmarkAll(ctx context.Context, me caller, undo string) (slackapi.Result, error) {
	marked := markedAll{}
	if json.Unmarshal([]byte(undo), &marked) != nil || marked.At <= 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.UnreadAll(me.user.PK, time.UnixMicro(marked.At), marked.Read)
	})
	if err != nil {
		return nil, err
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "all_unmarked"})
	return slackapi.Result{}, nil
}
