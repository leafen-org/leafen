package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// registerScheduled adds sending later (chat.scheduleMessage and its list
// and deletion) and starts what sends them when their time comes.
func (w *web) registerScheduled(api *slackapi.API) {
	api.Handle(chatScheduleMessageMethod, changing(w.scheduleMessage))
	api.Handle(chatScheduledMessagesListMethod, reading(w.scheduledList))
	api.Handle(chatDeleteScheduledMessageMethod, changing(w.deleteScheduled))
}

// scheduleWindow is how far ahead a message may be scheduled, as Slack's.
const scheduleWindow = 120 * 24 * time.Hour

// scheduledID is a scheduled message's ID, Q and fifteen letters and digits
// as Slack's.
func scheduledID() (string, error) { return ids.Named("Q", 15) }

func (w *web) scheduleMessage(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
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
	blocks, _, err := blocksArg(call)
	if err != nil {
		return nil, err
	}
	text := textArg(call)
	if strings.TrimSpace(text) == "" && blocks != "" {
		text = richtext.Words(blocks)
	}
	if strings.TrimSpace(text) == "" {
		return nil, slackapi.Refuse("no_text")
	}
	answers, _ := store.ParseTS(arg(call, "thread_ts"))
	if err := w.mayWait(ctx, me, channel, saying{text: text, blocks: blocks, thread: answers, broadcast: flag(call, "reply_broadcast")}); err != nil {
		return nil, err
	}
	now := w.now()
	postAt, err := postAtArg(call, now)
	if err != nil {
		return nil, err
	}
	id, err := scheduledID()
	if err != nil {
		return nil, err
	}
	item := store.Scheduled{ID: id, Conversation: channel.PK, User: me.user.PK, PostAt: postAt, Text: text, Blocks: blocks,
		Broadcast: flag(call, "reply_broadcast")}
	if thread := arg(call, "thread_ts"); thread != "" {
		ts, ok := store.ParseTS(thread)
		if !ok {
			return nil, slackapi.Refuse("invalid_thread_ts")
		}
		parent, err := me.data.Message(ctx, channel.PK, ts)
		if errors.Is(err, store.ErrNotFound) || (err == nil && parent.ThreadTS != 0 && parent.ThreadTS != parent.TS) {
			return nil, slackapi.Refuse("thread_not_found")
		}
		if err != nil {
			return nil, err
		}
		item.ThreadTS = ts
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.Schedule(item, now) }); err != nil {
		return nil, err
	}
	return w.scheduledAnswer(ctx, me, channel, item)
}

// postAtArg reads when a message is to go (post_at, unix seconds): later
// than now and within the scheduling window, as Slack's.
func postAtArg(call *slackapi.Call, now time.Time) (int64, error) {
	postAt, err := strconv.ParseInt(arg(call, "post_at"), 10, 64)
	switch {
	case err != nil:
		return 0, slackapi.Refuse("invalid_time")
	case postAt <= now.Unix():
		return 0, slackapi.Refuse("time_in_past")
	case postAt > now.Add(scheduleWindow).Unix():
		return 0, slackapi.Refuse("time_too_far")
	}
	return postAt, nil
}

// scheduledAnswer is chat.scheduleMessage's answer: where and when a
// message is to go, its ID, and the message it will be — its writer's, an
// app's bot said as its messages say it.
func (w *web) scheduledAnswer(ctx context.Context, me caller, channel store.Channel, item store.Scheduled) (slackapi.Result, error) {
	message := chatMessageToBeWire{Type: "message", User: me.user.ID, Text: item.Text, Team: me.workspace.ID}
	if me.bot != "" {
		people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{me.user.PK})
		if err != nil {
			return nil, err
		}
		message.BotID = me.bot
		if bot, ok := people[me.user.PK]; ok {
			message.AppID, message.BotProfile = bot.App, botProfileRecord(me.bot, bot, me.workspace.ID)
		}
	}
	if item.ThreadTS != 0 {
		message.ThreadTS = store.TS(item.ThreadTS)
	}
	message.Blocks, message.Attachments = rawOrNone(item.Blocks), rawOrNone(item.Attachments)
	return slackapi.Answer(chatScheduleMessageAnswer{Channel: channel.ID, ScheduledMessageID: item.ID, PostAt: item.PostAt, Message: message}), nil
}

// rawOrNone is JSON kept as text, none where there is none.
func rawOrNone(kept string) json.RawMessage {
	if kept == "" {
		return nil
	}
	return json.RawMessage(kept)
}

func (w *web) scheduledList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	var conversation int64
	if arg(call, "channel") != "" {
		channel, err := w.conversation(ctx, me, call)
		if err != nil {
			return nil, err
		}
		conversation = channel.PK
	}
	waiting, err := me.data.ScheduledBy(ctx, me.user.PK, conversation)
	if err != nil {
		return nil, err
	}
	list := []chatScheduledMessageWire{}
	for _, item := range waiting {
		listed := chatScheduledMessageWire{ID: item.ID, ChannelID: item.ChannelID, PostAt: item.PostAt, DateCreated: item.CreatedAt, Text: item.Text,
			Blocks: rawOrNone(item.Blocks), Attachments: rawOrNone(item.Attachments)}
		if item.ThreadTS != 0 {
			listed.ThreadTS = store.TS(item.ThreadTS)
		}
		list = append(list, listed)
	}
	return slackapi.Answer(chatScheduledMessagesListAnswer{ScheduledMessages: list}), nil
}

func (w *web) deleteScheduled(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if _, err := w.conversation(ctx, me, call); err != nil {
		return nil, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.Unschedule(arg(call, "scheduled_message_id"), me.user.PK, w.now())
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("invalid_scheduled_message_id")
	}
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

// ownThread is the thread a message a person sends is read in: the one it
// replies to alone, 0 for one that stands in the conversation too.
func ownThread(thread int64, broadcast bool) int64 {
	if broadcast {
		return 0
	}
	return thread
}

const (
	// uploadLife is how long an upload waits to be completed: its address
	// takes its bytes for an hour, and its box may be open a while after.
	uploadLife = 24 * time.Hour
	// uploadsEvery is how many turns of the schedule pass between looks for
	// uploads left behind (an hour).
	uploadsEvery = 720
	// streamsEvery is how often messages left being written are looked for:
	// every minute.
	streamsEvery = 12
)

// forgetUploads lets go of what was uploaded and never sent.
func (w *web) forgetUploads(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	for {
		gone := int64(0)
		if err := data.Write(ctx, func(writer *store.Writer) error {
			var err error
			gone, err = writer.ForgetUploads(w.now().Add(-uploadLife), 500)
			return err
		}); err != nil || gone < 500 {
			return
		}
	}
}

// runSchedule sends due messages every few seconds for as long as the
// messenger's file is open.
func (w *web) runSchedule() {
	ctx, ticker := w.loops.ctx(), time.NewTicker(5*time.Second)
	defer ticker.Stop()
	lasting := false
	for tick := 0; ; tick++ {
		select {
		case <-ticker.C:
		case <-w.loops.over():
			return
		}
		if !lasting {
			lasting = w.longInvites(ctx)
		}
		if tick%uploadsEvery == 0 {
			w.forgetUploads(ctx)
		}
		w.sendDue(ctx)
		w.leaveDue(ctx)
		w.remindDue(ctx)
		w.statusesDue(ctx)
		w.workflows.due(ctx)
		w.guestsDue(ctx)
		w.tellAddress(ctx)
		if tick%streamsEvery == 0 {
			w.closeStale(ctx)
		}
		if tick%rulesEvery == 0 {
			guard.Go("retention kept", w.keepRulesAlone)
			guard.Go("exports scheduled", func() { w.exportsDue(ctx) })
		}
		if tick%uploadsEvery == 0 {
			w.workflows.forget(ctx)
			w.forgetRemoteRuns(ctx)
			w.forgetSent(ctx)
		}
		w.live.Settle()
	}
}

// sentKept is how long what apps were told is kept once it was told or
// given up — the messages' words in it among the rest —, the windows they
// opened, and the tokens their steps were given once run out: a day, to look
// into what went wrong.
const sentKept = 24 * time.Hour

// forgetSent lets go of what apps were told and the windows they opened
// once sentKept has passed, a few hundred at a time.
func (w *web) forgetSent(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	before := w.now().Add(-sentKept)
	for _, forget := range []func(*store.Writer) (int, error){
		func(writer *store.Writer) (int, error) { return writer.ForgetDeliveries(before, 500) },
		func(writer *store.Writer) (int, error) { return writer.ForgetViews(before, 500) },
		func(writer *store.Writer) (int, error) { return writer.ForgetStepTokens(before, 500) },
	} {
		for {
			var gone int
			if err := data.Write(ctx, func(writer *store.Writer) error {
				var err error
				gone, err = forget(writer)
				return err
			}); err != nil || gone < 500 {
				break
			}
		}
	}
}
