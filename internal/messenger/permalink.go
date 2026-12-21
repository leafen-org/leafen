package messenger

import (
	"context"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// registerPermalink adds message links, as Slack's chat.getPermalink: the
// address that opens a message in its conversation for someone who reads
// it — <server>/messenger/archives/<channel>/p<its time without the dot>,
// a reply kept in its thread with the thread and its channel after it
// (?thread_ts=…&cid=…), as Slack's links are.
func (w *web) registerPermalink(api *slackapi.API) {
	api.Handle(chatGetPermalinkMethod, slackapi.Method{Authed: true, Effect: slackapi.Reading, Run: func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		return w.permalink(ctx, api, call)
	}})
}

func (w *web) permalink(ctx context.Context, api *slackapi.API, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if !channel.IsMember && channel.Kind != "public" {
		return nil, slackapi.Refuse("channel_not_found")
	}
	ts, ok := store.ParseTS(arg(call, "message_ts"))
	if !ok {
		return nil, slackapi.Refuse("message_not_found")
	}
	message, err := me.data.Message(ctx, channel.PK, ts)
	if errors.Is(err, store.ErrNotFound) || (err == nil && message.Deleted) {
		return nil, slackapi.Refuse("message_not_found")
	} else if err != nil {
		return nil, err
	}
	origin, err := api.Origin(call)
	if err != nil {
		return nil, err
	}
	link := origin + Prefix + "archives/" + channel.ID + "/p" + strings.ReplaceAll(store.TS(message.TS), ".", "")
	if message.ThreadTS != 0 && message.ThreadTS != message.TS && message.Subtype != "thread_broadcast" && !message.Broadcast {
		link += "?thread_ts=" + store.TS(message.ThreadTS) + "&cid=" + channel.ID
	}
	return slackapi.Answer(chatGetPermalinkAnswer{Channel: channel.ID, Permalink: link}), nil
}
