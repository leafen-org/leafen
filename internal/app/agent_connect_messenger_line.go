package app

import (
	"context"
	"slices"
)

// An agent's connection reaches its person's own routes, the messenger's
// among them (service_agent_tools.go), where it writes in its person's name
// as they would — in channels with guests or joined to Slack too — without
// asking them each message. So allowing one says so, once, while the
// messenger answers on the server: the question an agent puts to its person
// in the conversation (agentConnectEffect), as the screens that ask for the
// same yes do (web/src/lib/agentMessengerLine.ts). Where it doesn't answer —
// a server that doesn't mount it — the question is as it was.

// messengerServiceName is the messenger's name among the services
// (leafen-messenger/messenger.Name).
const messengerServiceName = "messenger"

var agentConnectAskMessenger = mcpWords{
	"메신저에서는 에이전트가 내 이름으로 글을 씁니다. 게스트가 있는 채널이나 Slack과 이어진 채널도 포함됩니다.",
	"In Messenger the agent writes in your name, including in channels with guests or joined to Slack.",
}

// agentConnectMessengerLine is that line in language, or "" where the
// messenger doesn't answer.
func agentConnectMessengerLine(ctx context.Context, language string) string {
	if !slices.Contains(answeringServices(ctx), messengerServiceName) {
		return ""
	}
	return agentConnectAskMessenger.in(language)
}
