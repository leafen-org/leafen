package messenger

import (
	"context"
	"errors"
	"math"
	"strconv"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The threads someone follows, as Slack's Threads view reads them
// (subscriptions.thread.*, the names Slack's own client calls): those begun,
// replied in, named in or chosen, the one last replied in first, each with
// its first message and its latest replies.

const (
	// threadsAtOnce are the threads of a page, repliesShown the replies a
	// thread shows there, unread ones added up to repliesMost.
	threadsAtOnce = 15
	repliesShown  = 2
	repliesMost   = 20
)

func (w *web) threadsView(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	before, limit := int64(math.MaxInt64), threadsAtOnce
	if cursor := arg(call, "current_ts"); cursor != "" {
		var ok bool
		if before, ok = store.ParseTS(cursor); !ok {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	if asked := arg(call, "limit"); asked != "" {
		if limit, err = strconv.Atoi(asked); err != nil || limit < 1 || limit > 50 {
			return nil, slackapi.Refuse("invalid_limit")
		}
	}
	followed, err := me.data.FollowedThreads(ctx, me.user.PK, before, limit+1)
	if err != nil {
		return nil, err
	}
	more := len(followed) > limit
	if more {
		followed = followed[:limit]
	}
	threads := []map[string]any{}
	for _, one := range followed {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, one.Conversation)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		thread, err := w.followedThread(ctx, me, channel, one)
		if err != nil {
			return nil, err
		}
		threads = append(threads, thread)
	}
	next := ""
	if more {
		next = store.TS(followed[len(followed)-1].Latest)
	}
	return slackapi.Result{"threads": threads, "has_more": more, "max_ts": next}, nil
}

func (w *web) followedThread(ctx context.Context, me caller, channel store.Channel, one store.FollowedThread) (map[string]any, error) {
	parent, err := me.data.Message(ctx, channel.PK, one.Thread)
	if err != nil {
		return nil, err
	}
	replies, err := me.data.LastReplies(ctx, channel.PK, one.Thread, repliesMost)
	if err != nil {
		return nil, err
	}
	// What one wrote is read up to there, whether or not it was marked.
	read := one.Read
	for _, reply := range replies {
		if reply.User == me.user.PK {
			read = max(read, reply.TS)
		}
	}
	first := len(replies)
	for first > 0 && replies[first-1].TS > read {
		first--
	}
	unread := len(replies) - first
	shown := replies[max(0, min(first, len(replies)-repliesShown)):]
	objects, err := w.messageObjects(ctx, me, channel, append([]store.Stored{parent}, shown...), false)
	if err != nil {
		return nil, err
	}
	root := map[string]any{}
	if len(objects) > 0 {
		root = objects[0]
	}
	root["channel"] = channel.ID
	return map[string]any{"root_msg": root, "latest_replies": objects[min(1, len(objects)):], "unread_count": unread, "last_read": store.TS(read)}, nil
}

// threadNamed is the thread a call is about, in a conversation its caller is
// in.
func (w *web) threadNamed(ctx context.Context, call *slackapi.Call) (caller, store.Channel, int64, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.Channel{}, 0, err
	}
	channel, message, err := w.message(ctx, me, call, "thread_ts")
	if err == nil && !channel.IsMember {
		err = slackapi.Refuse("not_in_channel")
	}
	return me, channel, message.TS, err
}

func (w *web) threadFollowed(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, thread, err := w.threadNamed(ctx, call)
	if err != nil {
		return nil, err
	}
	follows, err := me.data.Follows(ctx, me.user.PK, channel.PK, thread)
	return slackapi.Result{"subscription": map[string]any{"channel": channel.ID, "thread_ts": store.TS(thread), "subscribed": follows}}, err
}

func (w *web) threadFollow(follow bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, channel, thread, err := w.threadNamed(ctx, call)
		if err != nil {
			return nil, err
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			return writer.FollowThread(me.user.PK, channel.PK, thread, follow, true, w.now())
		}); err != nil {
			return nil, err
		}
		w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "thread_subscribed", "channel": channel.ID, "thread_ts": store.TS(thread), "subscribed": follow})
		return slackapi.Result{}, nil
	}
}
