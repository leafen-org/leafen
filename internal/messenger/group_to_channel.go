package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A group direct message made a private channel, as Slack's group's
// Settings › "비공개 채널로 변경": any of its people names it; it can't be
// undone, and whoever is added later reads all it held. Slack's client does
// this by a method it doesn't publish; this one's name is ours.

func (w *web) registerGroupToChannel(api *slackapi.API) {
	api.Handle(conversationsMpimToPrivateMethod, changing(w.groupToChannel))
}

func (w *web) groupToChannel(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if channel.Kind != "mpim" {
		return nil, slackapi.Refuse("method_not_supported_for_channel_type")
	}
	if !channel.IsMember {
		return nil, slackapi.Refuse("not_in_channel")
	}
	name, err := channelName(call)
	if err != nil {
		return nil, err
	}
	if taken, err := me.data.NameTakenIn(ctx, me.workspace.Org, name, []string{me.workspace.ID}, 0); err != nil {
		return nil, err
	} else if taken {
		return nil, slackapi.Refuse("name_taken")
	}
	if _, err := w.saySet(ctx, me, channel, func(writer *store.Writer) error { return writer.GroupToChannel(channel.PK, name, me.workspace.ID) },
		"channel_convert_to_private", "made this conversation a private channel.", map[string]string{"name": name}); err != nil {
		return nil, err
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "group_converted_to_channel", "channel": channel.ID, "name": name, "user": me.user.ID})
	}
	return slackapi.Answer(conversationsMadePrivateAnswer{Channel: conversationMadePrivateWire{ID: channel.ID, Name: name, IsPrivate: true}}), nil
}
