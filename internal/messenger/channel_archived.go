package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// An archived channel: its people still give it another name and leave it,
// nothing said in it about either — it takes no more messages —, while its
// topic and description stay as they were. A copy of another server's channel,
// frozen as its sharing ended, keeps its name.

// keptChannelOf is a channel the caller is in, archived or not, for what
// an archived channel's people may still change of it.
func (w *web) keptChannelOf(ctx context.Context, me caller, call *slackapi.Call) (store.Channel, error) {
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return channel, err
	}
	switch {
	case channel.Kind != "public" && channel.Kind != "private":
		return channel, slackapi.Refuse("method_not_supported_for_channel_type")
	case channel.Frozen:
		return channel, slackapi.Refuse("channel_frozen")
	case !channel.IsMember:
		return channel, slackapi.Refuse("not_in_channel")
	}
	return channel, nil
}

// renameArchived gives an archived channel another name with no line in
// it; whoever sees it hears of the name.
func (w *web) renameArchived(ctx context.Context, me caller, channel store.Channel, name string) (slackapi.Result, error) {
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.Rename(channel.PK, name) }); err != nil {
		return nil, err
	}
	w.tellRenamed(ctx, me, channel, name)
	now, err := me.data.ChannelByPK(ctx, me.user.PK, channel.PK)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(conversationsChannelAnswer{Channel: conversationObject(me, now, nil)}), nil
}
