package messenger

import (
	"context"
	"errors"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// registerPins adds pinning (pins.*) and saving for later (stars.*, the
// Web API's name for it).
func (w *web) registerPins(api *slackapi.API) {
	api.Handle("pins.add", changing(w.pinsAdd))
	api.Handle("pins.remove", changing(w.pinsRemove))
	api.Handle("pins.list", reading(w.pinsList))
	api.Handle("stars.add", changing(w.starsAdd))
	api.Handle("stars.remove", changing(w.starsRemove))
	api.Handle("stars.list", reading(w.starsList))
}

// marks are what a page of one conversation's messages shows of pins and of
// the reader's saved items.
type marks struct {
	channel string
	pinners map[int64]store.PinMark
	saved   map[int64]bool
	people  map[int64]store.Person
}

func (w *web) marksOf(ctx context.Context, me caller, channel store.Channel) (marks, error) {
	pinners, err := me.data.PinnersOf(ctx, channel.PK)
	if err != nil {
		return marks{}, err
	}
	saved, err := me.data.SavedIn(ctx, me.user.PK, channel.PK)
	if err != nil {
		return marks{}, err
	}
	var pks []int64
	for _, pin := range pinners {
		pks = append(pks, pin.By)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, pks)
	if err != nil {
		return marks{}, err
	}
	return marks{channel: channel.ID, pinners: pinners, saved: saved, people: people}, nil
}

// mark puts a message's pin and the reader's save on it, as Slack's
// message objects carry them (pinned_to, pinned_info, is_starred).
func (m marks) mark(object *messageWire, ts int64) {
	if pin, ok := m.pinners[ts]; ok {
		object.PinnedTo = []string{m.channel}
		object.PinnedInfo = &messagePinWire{Channel: m.channel, PinnedTS: pin.At}
		if person, ok := m.people[pin.By]; ok {
			object.PinnedInfo.PinnedBy = person.ID
		}
	}
	object.IsStarred = m.saved[ts]
}

// pinned is how many of the conversation's messages are pinned, as
// conversations.history says it (pin_count).
func (m marks) pinned() int { return len(m.pinners) }

func (w *web) pin(ctx context.Context, call *slackapi.Call, add bool) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, message, err := w.message(ctx, me, call, "timestamp")
	if err != nil {
		return nil, err
	}
	if !channel.IsMember {
		return nil, slackapi.Refuse("not_in_channel")
	}
	now := w.now()
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if add {
			return writer.Pin(channel.PK, message.TS, me.user.PK, now)
		}
		return writer.Unpin(channel.PK, message.TS)
	})
	switch {
	case errors.Is(err, store.ErrExists):
		return nil, slackapi.Refuse("already_pinned")
	case errors.Is(err, store.ErrNotFound):
		return nil, slackapi.Refuse("no_pin")
	case err != nil:
		return nil, err
	}
	w.tellPinned(ctx, me, channel, message.TS, me.user.ID, add, now)
	return slackapi.Result{}, nil
}

// tellPinned tells a conversation's people a message was pinned, or is no
// more.
func (w *web) tellPinned(ctx context.Context, me caller, channel store.Channel, ts int64, by string, add bool, now time.Time) {
	kind := "pin_added"
	if !add {
		kind = "pin_removed"
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{
			"type": kind, "user": by, "channel_id": channel.ID, "event_ts": store.TS(now.UnixMicro()),
			"item": map[string]any{"type": "message", "channel": channel.ID, "created": now.Unix(), "created_by": by,
				"message": map[string]any{"ts": store.TS(ts)}},
		})
	}
}

func (w *web) pinsAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.pin(ctx, call, true)
}

func (w *web) pinsRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.pin(ctx, call, false)
}

func (w *web) pinsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	pins, err := me.data.Pins(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	var pks []int64
	for _, pinned := range pins {
		pks = append(pks, pinned.PinnedBy, pinned.Message.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, pks)
	if err != nil {
		return nil, err
	}
	items := []map[string]any{}
	for _, pinned := range pins {
		item := map[string]any{
			"type": "message", "channel": channel.ID, "created": pinned.PinnedAt,
			"message": messageObject(pinned.Message, people, me.workspace.ID),
		}
		if person, ok := people[pinned.PinnedBy]; ok {
			item["created_by"] = person.ID
		}
		items = append(items, item)
	}
	return slackapi.Result{"items": items}, nil
}

func (w *web) star(ctx context.Context, call *slackapi.Call, add bool) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	// A channel alone is the conversation itself starred, as Slack's; a
	// file alone is the file saved for later.
	if arg(call, "timestamp") == "" && arg(call, "file") == "" {
		return w.starConversation(ctx, me, call, add)
	}
	if arg(call, "timestamp") == "" {
		return w.starFile(ctx, me, call, add)
	}
	channel, message, err := w.message(ctx, me, call, "timestamp")
	if err != nil {
		return nil, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if add {
			return writer.Save(me.user.PK, channel.PK, message.TS, w.now())
		}
		return writer.Unsave(me.user.PK, channel.PK, message.TS)
	})
	switch {
	case errors.Is(err, store.ErrExists):
		return nil, slackapi.Refuse("already_starred")
	case errors.Is(err, store.ErrNotFound):
		return nil, slackapi.Refuse("not_starred")
	case err != nil:
		return nil, err
	}
	kind := "star_added"
	if !add {
		kind = "star_removed"
	}
	// The person's own: an app hears it by their token alone, as Slack's.
	w.live.Send([]string{me.account.UserID}, realtime.Event{
		"type": kind, "user": me.user.ID, "event_ts": store.TS(w.now().UnixMicro()), selfKey: me.user.ID,
		"item": map[string]any{"type": "message", "channel": channel.ID, "message": map[string]any{"ts": store.TS(message.TS)}},
	})
	return slackapi.Result{}, nil
}

// starConversation puts a conversation the caller reads in their sidebar's
// starred section, or takes it out, their other windows hearing it.
func (w *web) starConversation(ctx context.Context, me caller, call *slackapi.Call, add bool) (slackapi.Result, error) {
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if add {
			return writer.StarConversation(me.user.PK, me.workspace.Org, channel.PK, w.now())
		}
		return writer.UnstarConversation(me.user.PK, me.workspace.Org, channel.PK)
	})
	switch {
	case errors.Is(err, store.ErrExists):
		return nil, slackapi.Refuse("already_starred")
	case errors.Is(err, store.ErrNotFound):
		return nil, slackapi.Refuse("not_starred")
	case err != nil:
		return nil, err
	}
	kind := "star_added"
	if !add {
		kind = "star_removed"
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event{
		"type": kind, "user": me.user.ID, "event_ts": store.TS(w.now().UnixMicro()), selfKey: me.user.ID,
		"item": map[string]any{"type": channelType(channel.Kind), "channel": channel.ID},
	})
	return slackapi.Result{}, nil
}

func (w *web) starsAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.star(ctx, call, true)
}

func (w *web) starsRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.star(ctx, call, false)
}

func (w *web) starsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	saved, err := me.data.Saved(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	var pks []int64
	for _, item := range saved {
		pks = append(pks, item.Message.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, pks)
	if err != nil {
		return nil, err
	}
	items := []map[string]any{}
	for _, item := range saved {
		items = append(items, map[string]any{
			"type": "message", "channel": item.Conversation, "date_create": item.SavedAt,
			"message": messageObject(item.Message, people, me.workspace.ID),
		})
	}
	files, err := w.savedFileItems(ctx, me)
	if err != nil {
		return nil, err
	}
	items = mergeSaved(items, files)
	return slackapi.Result{"items": items, "paging": map[string]any{"count": len(items), "total": len(items), "page": 1, "pages": 1}}, nil
}
