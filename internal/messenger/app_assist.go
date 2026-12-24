package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Apps one talks with: each conversation with one is a thread of its own in its
// direct message, with a title and things to ask it offered, and while it
// thinks its readers see what it is at (assistant.threads.*).

// assistStatus is what an app says it is at in a thread; it goes when the
// app writes there, or after two minutes.
type assistStatus struct {
	words   string
	loading []string
	until   time.Time
}

const statusLasts = 2 * time.Minute

func (w *web) registerAssist(api *slackapi.API) {
	api.Handle(assistantThreadsSetStatusMethod, changing(w.assistSetStatus))
	api.Handle(assistantThreadsSetTitleMethod, changing(w.assistSetTitle))
	api.Handle(assistantThreadsSetSuggestedPromptsMethod, changing(w.assistSetPrompts))
	api.Handle(appsThreadsStartMethod, changing(w.assistStart))
	api.Handle(appsThreadsListMethod, reading(w.assistList))
	api.Handle("chat.startStream", changing(w.chatStartStream))
	api.Handle("chat.appendStream", changing(w.chatAppendStream))
	api.Handle("chat.stopStream", changing(w.chatStopStream))
	api.Handle("chat.unfurl", changing(w.chatUnfurl))
}

// assistThread is the thread an app's call is about: in a conversation its
// bot is in, by channel_id and thread_ts.
func (w *web) assistThread(ctx context.Context, call *slackapi.Call) (caller, store.Channel, store.Stored, error) {
	me, err := appMe(call)
	if err != nil {
		return me, store.Channel{}, store.Stored{}, err
	}
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, arg(call, "channel_id"))
	if err != nil || !readable(me, channel) {
		return me, channel, store.Stored{}, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
	}
	ts, ok := store.ParseTS(arg(call, "thread_ts"))
	if !ok {
		return me, channel, store.Stored{}, slackapi.Refuse("invalid_thread_ts")
	}
	parent, err := me.data.Message(ctx, channel.PK, ts)
	if err != nil {
		return me, channel, parent, found(err, "invalid_thread_ts")
	}
	return me, channel, parent, nil
}

func (w *web) assistSetStatus(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, parent, err := w.assistThread(ctx, call)
	if err != nil {
		return nil, err
	}
	words := strings.TrimSpace(arg(call, "status"))
	if words == "" {
		w.statusOver(ctx, me, channel, parent.TS)
		return slackapi.Result{}, nil
	}
	var loading []string
	if _, err := structured(call, "loading_messages", &loading); err != nil || len(loading) > 10 || utf8.RuneCountInString(words) > 200 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	one := assistStatus{words: words, loading: loading, until: w.now().Add(statusLasts)}
	w.apps.mu.Lock()
	for key, old := range w.apps.statuses {
		if old.until.Before(w.now()) {
			delete(w.apps.statuses, key)
		}
	}
	w.apps.statuses[me.bot+"/"+streamKey(channel, parent.TS)] = one
	w.apps.mu.Unlock()
	w.sayStatus(ctx, me, channel, parent.TS, one)
	return slackapi.Result{}, nil
}

func (w *web) sayStatus(ctx context.Context, me caller, channel store.Channel, thread int64, one assistStatus) {
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event(slackapi.Fields(assistantStatusEventWire{Type: assistantStatusEvent, Channel: channel.ID, ThreadTS: store.TS(thread),
			User: me.user.ID, Status: one.words, LoadingMessages: append([]string{}, one.loading...), Expires: one.until.Unix()})))
	}
}

// statusOver takes away what an app said it was at: it wrote.
func (w *web) statusOver(ctx context.Context, me caller, channel store.Channel, thread int64) {
	key := me.bot + "/" + streamKey(channel, thread)
	w.apps.mu.Lock()
	_, was := w.apps.statuses[key]
	delete(w.apps.statuses, key)
	w.apps.mu.Unlock()
	if was {
		w.sayStatus(ctx, me, channel, thread, assistStatus{until: w.now()})
	}
}

// assisted is what a thread with an app is beside its messages: its title,
// and what it offers to be asked. It is kept with the thread's first
// message.
type assisted struct {
	Title   string           `json:"title,omitempty"`
	Offers  string           `json:"prompts_title,omitempty"`
	Prompts []assistedPrompt `json:"prompts,omitempty"`
}

type assistedPrompt struct {
	Title   string `json:"title"`
	Message string `json:"message"`
}

// assistedOf reads it from a message, and says whether the message begins
// such a thread.
func assistedOf(message store.Stored) (kept map[string]string, one assisted, is bool) {
	kept = map[string]string{}
	if message.Metadata != "" {
		_ = json.Unmarshal([]byte(message.Metadata), &kept)
	}
	if message.Subtype != assistSubtype {
		return kept, one, false
	}
	_ = json.Unmarshal([]byte(kept["assistant"]), &one)
	return kept, one, true
}

const assistSubtype = "assistant_app_thread"

// changeAssisted changes what a thread with an app is, and says so to its
// readers.
func (w *web) changeAssisted(ctx context.Context, call *slackapi.Call, change func(*assisted) error) (slackapi.Result, error) {
	me, channel, parent, err := w.assistThread(ctx, call)
	if err != nil {
		return nil, err
	}
	kept, one, is := assistedOf(parent)
	if !is || channel.Kind != "im" {
		return nil, slackapi.Refuse("not_allowed")
	}
	if err := change(&one); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(one)
	kept["assistant"] = string(raw)
	metadata, _ := json.Marshal(kept)
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetSaid(channel.PK, parent.TS, parent.Text, parent.Blocks, string(metadata))
	}); err != nil {
		return nil, err
	}
	if after, err := me.data.Message(ctx, channel.PK, parent.TS); err == nil {
		w.announceChanged(ctx, me, channel, parent, after)
	}
	return slackapi.Result{}, nil
}

func (w *web) assistSetTitle(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.changeAssisted(ctx, call, func(one *assisted) error {
		title := strings.TrimSpace(arg(call, "title"))
		if title == "" || utf8.RuneCountInString(title) > 255 {
			return slackapi.Refuse("invalid_arguments")
		}
		one.Title = title
		return nil
	})
}

func (w *web) assistSetPrompts(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.changeAssisted(ctx, call, func(one *assisted) error {
		var prompts []assistedPrompt
		given, err := structured(call, "prompts", &prompts)
		if err != nil || !given || len(prompts) > 4 || slices.ContainsFunc(prompts, func(prompt assistedPrompt) bool {
			return strings.TrimSpace(prompt.Title) == "" || strings.TrimSpace(prompt.Message) == "" || utf8.RuneCountInString(prompt.Message) > maxText
		}) {
			return slackapi.Refuse("invalid_arguments")
		}
		one.Prompts, one.Offers = prompts, arg(call, "title")
		return nil
	})
}

// assistStart begins a new conversation with an app one talks with: a
// thread in its direct message, which the app hears of
// (assistant_thread_started) with the conversation the person came from.
func (w *web) assistStart(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	one, err := w.used(ctx, me, arg(call, "app_id"))
	if err != nil {
		return nil, err
	}
	if one.manifest.Features.Assistant == nil {
		return nil, slackapi.Refuse("app_not_assistant")
	}
	channel, err := w.directBetween(ctx, me, one.bot.PK)
	if err != nil {
		return nil, err
	}
	var parent store.Stored
	// One nothing was said in yet is the new one.
	threads, err := me.data.Started(ctx, channel.PK, 1)
	if err != nil {
		return nil, err
	}
	fresh := len(threads) == 0 || threads[0].Subtype != assistSubtype || threads[0].ReplyCount > 0
	if fresh {
		var ts int64
		bot := one.installation
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			ts, err = writer.Post(store.Message{Conversation: channel.PK, User: bot.BotUser, Bot: bot.Bot, Subtype: assistSubtype, Text: "New Assistant Thread", Metadata: `{"assistant":"{}"}`, At: w.now()})
			if err != nil {
				return err
			}
			return writer.ReadOwn(channel.PK, me.user.PK, 0, ts)
		}); err != nil {
			return nil, err
		}
		if parent, err = me.data.Message(ctx, channel.PK, ts); err != nil {
			return nil, err
		}
	} else {
		parent = threads[0]
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{one.bot.PK})
	if err != nil {
		return nil, err
	}
	object := messageObject(parent, people, me.workspace.ID)
	about := map[string]any{}
	if from := arg(call, "context_channel_id"); from != "" {
		// Only a conversation the app may read is told of.
		if place, err := me.data.ConversationByID(ctx, one.bot.PK, me.workspace, from); err == nil && readable(caller{bot: one.installation.Bot}, place) {
			about = map[string]any{"channel_id": place.ID, "team_id": me.workspace.ID, "enterprise_id": me.workspace.Org}
		}
	}
	kind := "assistant_thread_started"
	if !fresh {
		kind = "assistant_thread_context_changed"
	} else {
		w.live.Send([]string{me.account.UserID}, withChannel(object, channel))
	}
	w.tellApp(ctx, one.installation, realtime.Event{"type": kind, "event_ts": store.TS(w.now().UnixMicro()),
		"assistant_thread": map[string]any{"user_id": me.user.ID, "context": about, "channel_id": channel.ID, "thread_ts": store.TS(parent.TS)}})
	return slackapi.Answer(assistantThreadStarted{Channel: channel.ID, ThreadTS: store.TS(parent.TS), Message: object}), nil
}

func withChannel(message map[string]any, channel store.Channel) realtime.Event {
	event := realtime.Event{"channel": channel.ID, "channel_type": channelType(channel.Kind), "event_ts": message["ts"]}
	for name, value := range message {
		event[name] = value
	}
	return event
}

// assistList are the conversations had with an app, the latest first, each
// by its title or what was first asked.
func (w *web) assistList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	one, err := w.used(ctx, me, arg(call, "app_id"))
	if err != nil {
		return nil, err
	}
	channel, err := w.directBetween(ctx, me, one.bot.PK)
	if err != nil {
		return nil, err
	}
	most := more(call, 100)
	before, at := keyset(call)
	beforeTS, _ := strconv.ParseInt(at, 10, 64)
	started, err := me.data.ByLatestActivity(ctx, channel.PK, before, beforeTS, most+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(started) > most {
		started = started[:most]
		last := started[most-1]
		next = keysetOf(max(last.TS, last.LatestReply), strconv.FormatInt(last.TS, 10))
	}
	threads := []assistantThreadWire{}
	for _, parent := range started {
		_, about, is := assistedOf(parent)
		if is && parent.ReplyCount == 0 {
			continue
		}
		title := about.Title
		// What was said beside such a conversation is one of its own.
		if !is {
			title = parent.Text
		}
		if title == "" {
			replies, _, err := me.data.Replies(ctx, channel.PK, parent.TS, 0, 6)
			if err != nil {
				return nil, err
			}
			for _, reply := range replies {
				if reply.User == me.user.PK && reply.TS != parent.TS {
					title = reply.Text
					break
				}
			}
		}
		threads = append(threads, assistantThreadWire{ThreadTS: store.TS(parent.TS), Title: title, LatestReply: store.TS(max(parent.TS, parent.LatestReply)), ReplyCount: parent.ReplyCount})
	}
	return slackapi.Answer(assistantThreadsAnswer{Channel: channel.ID, Threads: threads, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}
