package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// A call by someone in no workspace of the messenger is refused as the Web
// API refuses one about a workspace that isn't there, team_not_found, which
// the screens take for the place to make or join one. A person's agent, calling
// for them, had only the word: three of five took a server whose messenger
// no one had begun to use for a broken one or a workspace they had named
// wrong (2026-12-22). Their answer says, in the messages its answers give
// more of a refusal in, what it means and what comes next.

const (
	noWorkspaceYet = "[ERROR] The call is fine: no one uses Messenger on this server yet. It has no workspace, so there are no channels, messages or people in it. "
	// The first is for whoever may make it, the server's administrators.
	noWorkspaceMakes = "Your person can make its first workspace: ask them for its name, then call leafen_call with tool messenger-create-workspace."
	noWorkspaceWaits = "An administrator of the server makes its first workspace; until then there is nothing here to read or send."
	inNoWorkspace    = "[ERROR] The call is fine: your person is in none of this server's Messenger workspaces yet, so they have no channels or messages. " +
		"leafen_call with tool messenger-find-workspaces lists those they may join and messenger-join-workspace joins one; into any other, its administrators invite them."
)

// refuseInNone is that refusal: why is errNoWorkspace or errOutside.
func (p *people) refuseInNone(ctx context.Context, call *slackapi.Call, why error) error {
	refusal := &slackapi.Error{Code: "team_not_found"}
	if call.Token != nil || !call.Person.Key() {
		return refusal
	}
	said := inNoWorkspace
	if errors.Is(why, errNoWorkspace) {
		makes, err := p.joins(ctx, call.Person.UserID)
		if err != nil {
			return err
		}
		if said = noWorkspaceYet + noWorkspaceWaits; makes {
			said = noWorkspaceYet + noWorkspaceMakes
		}
	}
	refusal.Messages = []string{said}
	return refusal
}
