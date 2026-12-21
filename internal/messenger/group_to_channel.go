package messenger

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A group direct message made a private channel, as Slack's group's
// Settings › "비공개 채널로 변경": any of its people names it; it can't be
// undone, and whoever is added later reads all it held. Slack's client does
// this by a method it doesn't publish; this one's name is ours. One shared
// with other servers is made so on the server that keeps it, which tells
// the others: each copy becomes a private channel by that name, or by one
// free there.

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
	// One with people of other servers, as its own people's workspace lets
	// them; theirs were asked on their own server.
	if channel.ExtShared && me.remote == "" {
		if err := w.mayMakeGroupPrivate(ctx, me); err != nil {
			return nil, err
		}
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

// takeGroupMadePrivate makes a copy of a group direct message the private
// channel its host made it: by its name there, or by one like it free here.
func (w *web) takeGroupMadePrivate(ctx context.Context, data *store.Store, channel store.Channel, name string) error {
	if channel.Kind != "mpim" || !channelNameRule.MatchString(name) {
		return nil
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return one.Org == channel.Org })
	if at < 0 {
		return nil
	}
	free := name
	for n := 2; ; n++ {
		taken, err := data.NameTakenIn(ctx, channel.Org, free, []string{workspaces[at].ID}, 0)
		if err != nil || !taken {
			break
		}
		free = fmt.Sprintf("%s-%d", strings.TrimSuffix(string([]rune(name)[:min(len([]rune(name)), 76)]), "-"), n)
	}
	if err := data.Write(ctx, func(writer *store.Writer) error { return writer.GroupToChannel(channel.PK, free, workspaces[at].ID) }); err != nil {
		return err
	}
	if accounts, err := data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "group_converted_to_channel", "channel": channel.ID, "name": free})
	}
	return nil
}
