package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

// An automation's Slack step ("Slack 알림") posts through one of this
// server's Slack connections, to a channel its bot sees: the screen offers
// only those (automation_slack_channels.go), and a step naming another is
// refused with why, as one sending email is on a server without mail
// (2026-12-09: an agent saved a step with connection and channel "none",
// shown as "#none" with no word of it, which would fail each time it ran).
// A bot's channels are read from Slack before the change's transaction, and
// a step whose channels can't be read now is kept as sent, as a channel
// saved before reads as its ID. A step an automation already had, unchanged,
// stays as it is: a connection gone since, its other settings still change.

// databaseAutomationSlackRefusal is why one Slack step can't post, with the
// connection and channel it names.
type databaseAutomationSlackRefusal struct {
	connectionID, channelID string
	err                     error
}

// databaseAutomationSlackStepRefusals are why an automation's Slack steps
// can't post: a connection this server hasn't, or a channel its bot
// doesn't see.
func databaseAutomationSlackStepRefusals(actionDocument json.RawMessage) databaseAutomationSlackRefusals {
	return automationSlackStepRefusals(actionDocument, "actionDocument.", func(field, reason string) error {
		return databaseAutomationRefusedField(field, "%s", reason)
	})
}

// giveTurnsBackForSlackSteps gives a request's turns back where its
// automation's steps have Slack asked for a bot's channels, which answers in
// its own time; kept after it is the one automation.
func giveTurnsBackForSlackSteps(request *http.Request, actionDocument json.RawMessage) {
	if len(databaseAutomationSlackSteps(actionDocument)) > 0 {
		giveTurnsBack(request)
	}
}

// automationSlackStepRefusals are why a document's Slack steps can't post,
// each made by refuse with the field (at the document's place in the
// request, at) and why: a database automation's (above) or a button's
// (content_graph_button_slack_steps.go).
func automationSlackStepRefusals(actionDocument json.RawMessage, at string, refuse func(field, reason string) error) databaseAutomationSlackRefusals {
	steps := databaseAutomationSlackSteps(actionDocument)
	if len(steps) == 0 {
		return databaseAutomationSlackRefusals{}
	}
	connections, _ := databaseAutomationSlackConnections(os.Getenv(databaseAutomationSlackConnectionsEnvironment))
	ids := make([]string, 0, len(connections))
	for id := range connections {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	refusals := []databaseAutomationSlackRefusal{}
	for _, step := range steps {
		stepAt := fmt.Sprintf("%sactions[%d].", at, step.index)
		refused := func(field, format string, args ...any) {
			refusals = append(refusals, databaseAutomationSlackRefusal{
				connectionID: step.ConnectionID, channelID: step.ChannelID,
				err: refuse(stepAt+field, stepAt+fmt.Sprintf(format, args...)),
			})
		}
		token, known := connections[step.ConnectionID]
		switch {
		case len(connections) == 0:
			refused("connectionId", "connectionId names a Slack connection, and this server has none: "+
				"an administrator connects Slack to the server before a step can post to it")
			continue
		case !known:
			refused("connectionId", "connectionId is one of this server's Slack connections (%s), not %q: "+
				"GET /workspaces/{workspaceId}/automation-slack-channels lists them with their channels", strings.Join(ids, ", "), step.ConnectionID)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		channels, incomplete, err := automationSlackConnectionChannels(ctx, step.ConnectionID, token)
		cancel()
		if err != nil || incomplete {
			continue
		}
		if !slices.ContainsFunc(channels, func(channel automationSlackChannel) bool { return channel.ID == step.ChannelID }) {
			refused("channelId", "channelId is a channel connection %s's bot sees, not %q: "+
				"GET /workspaces/{workspaceId}/automation-slack-channels lists them by ID and name", step.ConnectionID, step.ChannelID)
		}
	}
	return databaseAutomationSlackRefusals{found: refusals}
}

type databaseAutomationSlackStep struct {
	index                   int
	ConnectionID, ChannelID string
}

// databaseAutomationSlackSteps are an action document's Slack steps, with
// their places.
func databaseAutomationSlackSteps(actionDocument json.RawMessage) []databaseAutomationSlackStep {
	document := struct {
		Actions []struct {
			Type         string `json:"type"`
			ConnectionID string `json:"connectionId"`
			ChannelID    string `json:"channelId"`
			Closed       bool   `json:"closed"`
		} `json:"actions"`
	}{}
	if len(actionDocument) == 0 || json.Unmarshal(actionDocument, &document) != nil {
		return nil
	}
	steps := []databaseAutomationSlackStep{}
	for index, action := range document.Actions {
		// One its writer read closed stays as it is kept (settings_as_written.go).
		if strings.TrimSpace(action.Type) == interactiveAutomationActionSendSlack && !action.Closed {
			steps = append(steps, databaseAutomationSlackStep{
				index: index, ConnectionID: strings.TrimSpace(action.ConnectionID), ChannelID: strings.TrimSpace(action.ChannelID),
			})
		}
	}
	return steps
}

// databaseAutomationSlackRefusals are an automation change's Slack steps'
// refusals, read before its transaction, less those of a step the stored
// steps already had, the same (kept, as read inside it).
type databaseAutomationSlackRefusals struct {
	found []databaseAutomationSlackRefusal
	kept  []databaseAutomationSlackStep
}

// keeping is the refusals less those of the stored steps (storedActionJSON).
func (slack databaseAutomationSlackRefusals) keeping(storedActionJSON string) databaseAutomationSlackRefusals {
	slack.kept = databaseAutomationSlackSteps(json.RawMessage(storedActionJSON))
	return slack
}

// refusals are the refusals said.
func (slack databaseAutomationSlackRefusals) refusals() []error {
	said := []error{}
	for _, refusal := range slack.found {
		if !slices.ContainsFunc(slack.kept, func(step databaseAutomationSlackStep) bool {
			return step.ConnectionID == refusal.connectionID && step.ChannelID == refusal.channelID
		}) {
			said = append(said, refusal.err)
		}
	}
	return said
}
