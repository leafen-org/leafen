package messenger

import (
	"slices"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What an agent's person is told before a channel here is bridged to one
// elsewhere, or goes on with it.

func (asked *question) bridged() error {
	if err := asked.administers(); err != nil {
		return err
	}
	if id := arg(asked.call, "channel"); id != "" {
		channel, err := asked.web.anyChannel(asked.ctx, asked.me, id)
		if err != nil {
			return err
		}
		asked.to = "#" + short(channel.Name, 80)
	}
	links, err := asked.me.data.SlackLinks(asked.ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(links, func(one store.SlackLink) bool { return one.Workspace == asked.me.workspace.ID })
	if at < 0 {
		return slackapi.Refuse("not_connected")
	}
	asked.add("이제부터 이 채널의 글이 외부(연결된 Slack ‘%s’)에도 보입니다.", "From then on what is said in it is read outside too: the connected Slack workspace ‘%s’.", short(links[at].TeamName, 80))
	return nil
}

// resumed tells which bridged channel goes on, and whether what was said on
// either side meanwhile comes over too.
func (asked *question) resumed() error {
	if err := asked.administers(); err != nil {
		return err
	}
	link, err := linkOf(asked.ctx, asked.me)
	if err != nil {
		return found(err, "not_connected")
	}
	bridge, err := bridgeAsked(asked.ctx, asked.me, link, asked.call)
	if err != nil {
		return err
	}
	channel, err := asked.me.data.ChannelByPK(asked.ctx, 0, bridge.Conversation)
	if err != nil {
		return err
	}
	asked.to = "#" + short(channel.Name, 80)
	asked.add("이제부터 이 채널의 글이 외부(연결된 Slack ‘%s’)에도 보입니다.", "From then on what is said in it is read outside too: the connected Slack workspace ‘%s’.", short(link.TeamName, 80))
	if arg(asked.call, "missed") == "true" {
		asked.add("멈춰 있던 동안 양쪽에서 쓴 글도 서로 전해집니다.", "What was said on either side meanwhile comes over too.")
	}
	return nil
}
