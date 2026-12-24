package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/typedvalues"
)

// The Activity tab (the activity.* methods, the messenger's own, as the Web API
// has none): what calls on the person — mentions by name or of everyone,
// replies in their threads, direct messages, reactions to their messages,
// invitations to channels and their to-dos' reminders, and the newest post of
// each channel they hear every post of — newest first; activity.feed pages
// through it (types picks kinds, "app" what apps say directly; from "people" or
// "apps" alone; vips their VIPs'; channels some conversations'; unread_only the
// unread ones, cleared the cleared ones) and says how many are unread, and
// which channels' posts are among them; activity.mark
// marks items by their keys read, unread or cleared (through clears an item and
// all older), or restores cleared ones, read; subscriptions.thread.mark notes
// how far a thread is read. The person's windows hear activity_changed with the
// new unread count — not of a channel's new post, which each of its people's
// screens hears of as a message already.
func (w *web) registerActivity(api *slackapi.API) {
	api.Handle("activity.feed", reading(w.activityFeed))
	api.Handle("activity.mark", changing(w.activityMark))
	api.Handle("subscriptions.thread.mark", changing(w.threadMark))
	api.Handle("subscriptions.thread.getView", reading(w.threadsView))
	api.Handle("subscriptions.thread.get", reading(w.threadFollowed))
	api.Handle("subscriptions.thread.add", changing(w.threadFollow(true)))
	api.Handle("subscriptions.thread.remove", changing(w.threadFollow(false)))
}

// activityKinds are the kinds activity.feed knows.
var activityKinds = map[string]bool{
	store.ActivityMention: true, store.ActivityChannel: true, store.ActivityEveryone: true, store.ActivityThread: true,
	store.ActivityDM: true, store.ActivityReaction: true, store.ActivityInvite: true, store.ActivityReminder: true,
	store.ActivityKeyword: true, store.ActivityAllPosts: true, store.ActivityListItem: true, store.ActivityComment: true,
	store.ActivityCanvas: true, store.ActivityListUpdate: true, store.ActivityApp: true,
}

func (w *web) activityFeed(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	query := store.ActivityQuery{UnreadOnly: flag(call, "unread_only"), Cleared: flag(call, "cleared"), From: arg(call, "from"), VIPs: flag(call, "vips"),
		Channels: typedvalues.Split(arg(call, "channels"))}
	if !slices.Contains([]string{"", "people", "apps"}, query.From) || len(query.Channels) > 1000 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	for _, kind := range strings.Split(arg(call, "types"), ",") {
		if kind = strings.TrimSpace(kind); kind == "" {
			continue
		}
		if !activityKinds[kind] {
			return nil, slackapi.Refuse("invalid_types")
		}
		query.Kinds = append(query.Kinds, kind)
	}
	if text := arg(call, "limit"); text != "" {
		if query.Limit, err = strconv.Atoi(text); err != nil || query.Limit < 1 {
			return nil, slackapi.Refuse("invalid_limit")
		}
	}
	if cursor := arg(call, "cursor"); cursor != "" {
		var ok bool
		if query.BeforeAt, query.BeforeID, ok = store.ParseActivityCursor(cursor); !ok {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	page, more, err := me.data.ActivityPage(ctx, me.user.PK, query, w.now())
	if err != nil {
		return nil, err
	}
	unread, err := me.data.UnreadCalls(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	posts, err := me.data.UnreadPosts(ctx, me.user.PK, w.now())
	if err != nil {
		return nil, err
	}
	items, err := w.activityItems(ctx, me, page)
	if err != nil {
		return nil, err
	}
	next := ""
	if more && len(page) > 0 {
		next = store.ActivityCursor(page[len(page)-1])
	}
	return slackapi.Result{"items": items, "unread_count": unread + len(posts), "unread_posts": posts, "response_metadata": map[string]any{"next_cursor": next}}, nil
}

// activityItems writes a page of items as the tab reads them: each with its
// message as the conversation shows it, who reacted with what, the to-do a
// reminder is for, or who invited. Items whose message or to-do is gone are
// left out.
func (w *web) activityItems(ctx context.Context, me caller, page []store.Activity) ([]map[string]any, error) {
	channels := map[int64]store.Channel{}
	var todos map[string]store.Todo
	messages := map[int64]store.Stored{}
	users := []int64{}
	for _, item := range page {
		if item.Actor != 0 {
			users = append(users, item.Actor)
		}
		if item.Kind == store.ActivityReminder {
			if todos == nil {
				all, err := me.data.Todos(ctx, me.user.PK)
				if err != nil {
					return nil, err
				}
				todos = map[string]store.Todo{}
				for _, todo := range all {
					todos[todo.ID] = todo
				}
			}
			continue
		}
		if item.Conversation == 0 {
			continue
		}
		if _, ok := channels[item.Conversation]; !ok {
			channel, err := me.data.ChannelByPK(ctx, me.user.PK, item.Conversation)
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			channels[item.Conversation] = channel
		}
		if item.TS != 0 {
			message, err := me.data.Message(ctx, item.Conversation, item.TS)
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			messages[item.ID] = message
			users = append(users, usersOf([]store.Stored{message})...)
		}
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(page))
	for _, item := range page {
		body := map[string]any{"type": item.Kind}
		if actor, ok := people[item.Actor]; ok {
			body["user"] = actor.ID
		}
		if item.Kind == store.ActivityReminder {
			var detail struct {
				Todo string `json:"todo"`
				Due  int64  `json:"due"`
			}
			_ = json.Unmarshal([]byte(item.Detail), &detail)
			todo, ok := todos[detail.Todo]
			if !ok {
				continue
			}
			body["todo"] = todoObject(todo, "", w.now())
			body["due"] = detail.Due
		} else if item.Kind == store.ActivityListItem || item.Kind == store.ActivityListUpdate {
			record, err := w.assignedRecord(ctx, me, item)
			if err != nil {
				return nil, err
			}
			if record == nil {
				continue
			}
			body["list_record"] = record
		} else if item.Kind == store.ActivityComment {
			comment, err := w.commentItem(ctx, me, item)
			if err != nil {
				return nil, err
			}
			if comment == nil {
				continue
			}
			body["file_comment"] = comment
		} else if item.Kind == store.ActivityCanvas {
			named, err := w.canvasMentionItem(ctx, me, item)
			if err != nil {
				return nil, err
			}
			if named == nil {
				continue
			}
			body["canvas_mention"] = named
		} else {
			channel, ok := channels[item.Conversation]
			if !ok {
				continue
			}
			body["channel"] = channel.ID
			body["channel_type"] = channelType(channel.Kind)
			if item.TS != 0 {
				message, ok := messages[item.ID]
				if !ok || message.Deleted {
					continue
				}
				object := w.messageWithFiles(ctx, message, people, me.workspace.ID)
				object["channel"] = channel.ID
				body["message"] = object
			}
			if item.Kind == store.ActivityReaction {
				var detail struct {
					Name string `json:"name"`
				}
				_ = json.Unmarshal([]byte(item.Detail), &detail)
				body["reaction"] = detail.Name
			}
		}
		more, err := me.data.ActivityMore(ctx, me.user.PK, item)
		if err != nil {
			return nil, err
		}
		one := map[string]any{"key": item.Key, "feed_ts": store.TS(item.At), "is_unread": !item.Read, "is_cleared": item.Cleared, "unread_count": more.Unread, "item": body}
		if more.AnsweredTS != 0 {
			one["answered"] = map[string]any{"ts": store.TS(more.AnsweredTS), "text": more.Answered}
		}
		items = append(items, one)
	}
	return items, nil
}

func (w *web) activityMark(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	how := arg(call, "mark")
	if !slices.Contains([]string{"read", "unread", "clear", "restore"}, how) {
		return nil, slackapi.Refuse("invalid_mark")
	}
	keys := []string{}
	for _, key := range strings.Split(arg(call, "keys"), ",") {
		if key = strings.TrimSpace(key); key != "" {
			keys = append(keys, key)
		}
	}
	through := arg(call, "through")
	if through != "" && how != "clear" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if len(keys) == 0 && through == "" {
		return nil, slackapi.Refuse("no_keys")
	}
	if len(keys) > 1000 {
		return nil, slackapi.Refuse("too_many_keys")
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.MarkActivity(me.user.PK, keys, how, through, w.now())
	})
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

func (w *web) threadMark(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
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
	thread, ok := store.ParseTS(arg(call, "thread_ts"))
	if !ok {
		return nil, slackapi.Refuse("invalid_thread_ts")
	}
	ts, ok := store.ParseTS(arg(call, "ts"))
	if !ok {
		return nil, slackapi.Refuse("invalid_timestamp")
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.MarkThreadRead(me.user.PK, channel.PK, thread, ts, w.now())
	})
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

// remindDue puts the to-dos whose reminders came on their people's
// activity.
func (w *web) remindDue(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	w.channelRemindersDue(ctx, data)
	w.repeatingDue(ctx, data)
	due, err := data.DueReminders(ctx, w.now())
	if err != nil || len(due) == 0 {
		return
	}
	_ = data.Write(ctx, func(writer *store.Writer) error {
		for _, one := range due {
			if err := writer.Remind(one); err != nil {
				return err
			}
		}
		return nil
	})
}

// noticeActivity tells people whose activity changed how many of their
// items are now unread, on their live line.
func (service *Service) noticeActivity(users []int64) {
	service.mu.RLock()
	data, live := service.data, service.live
	service.mu.RUnlock()
	if data == nil || live == nil {
		return
	}
	ctx := context.Background()
	accounts, err := data.AccountsOf(ctx, users)
	if err != nil {
		return
	}
	for user, account := range accounts {
		// Someone with no screen open reads their count as one opens.
		if !live.Connected(account) {
			continue
		}
		unread, err := data.UnreadCalls(ctx, user)
		if err != nil {
			continue
		}
		posts, err := data.UnreadPosts(ctx, user, time.Now())
		if err != nil {
			continue
		}
		live.Send([]string{account}, realtime.Event{"type": "activity_changed", "unread_count": unread + len(posts), "unread_posts": posts})
	}
}
