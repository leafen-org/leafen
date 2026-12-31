package app

import (
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Why joining a teamspace, asking to join it or leaving it is refused to one
// who sees it. A teamspace in a state the change can't start from — they are
// in it already, their request waits already, it is archived, they aren't in
// it to leave — is said as a changed teamspace is (409 with that state), and
// a default one everyone is in as taking no one out; what the teamspace
// doesn't let them do — join one that takes members by request or only those
// added to it, or through a link that no longer lets anyone in; ask to join
// one they may join at once, or one that takes only those added; leave one a
// group keeps them in — is refused as theirs to ask its owners for (403).
// Told "Teamspace not found." while it was in front of them, they couldn't
// tell why nothing changed.
const (
	teamspaceJoinByRequestMessage    = "This teamspace takes members by request: ask to join it."
	teamspaceJoinRequestWaitsMessage = "This teamspace takes members by request, and yours waits for one of its owners."
	teamspacePrivateMembersMessage   = "This teamspace is private: it takes only the members added to it."
	teamspaceJoinLinkMessage         = "This invite link no longer lets anyone in: ask one of the teamspace's owners for a new one."
	teamspaceLinkAsksReason          = "you were taken out of this teamspace after this invite link was made, so it lets you ask to join, not in: action request with the same inviteToken asks its owners"
	teamspaceRequestWaitsReason      = "a request of yours to join it waits for its owners already"
	teamspaceRequestJoinMessage      = "You can join this teamspace without asking: join it."
	teamspaceLeaveGroupMessage       = "You're in this teamspace through %s, so you can't leave it yourself while the group is in it: ask one of its owners."
	teamspaceDefaultMemberMessage    = "Everyone in the workspace is in its default teamspace, so no one is taken out of it."
)

// teamspaceRefusal answers a change refused to one who sees the teamspace:
// its status, code and words, and the input field to blame where one is.
// The zero value refuses nothing.
type teamspaceRefusal struct {
	status  int
	code    string
	message string
	field   string
	problem string
}

func teamspaceDenied(message string) teamspaceRefusal {
	return teamspaceRefusal{status: http.StatusForbidden, code: errorCodeTeamspaceDenied, message: message}
}

// teamspaceStateChanged says the state the change can't start from, as a
// change refused for its teamspace's state is said (teamspaceConflictMessage).
func teamspaceStateChanged(state string) teamspaceRefusal {
	return teamspaceRefusal{status: http.StatusConflict, code: errorCodeTeamspaceConflict,
		message: refusalMessage("The teamspace can't be changed this way now.", state)}
}

// teamspaceMembershipRefusal is why a join, a request to join or a leave the
// teamspace refused (decision, as it reads now) was refused, or the zero
// value where none of these is why.
func teamspaceMembershipRefusal(
	app core.App, authority teamspaceAuthority, teamspace storedTeamspace,
	decision teamspaceAccessDecisionWire, input teamspaceMutationInput,
) (teamspaceRefusal, error) {
	action := strings.TrimSpace(input.Action)
	if action == teamspaceActionJoin || action == teamspaceActionRequest {
		switch {
		case decision.Joined:
			return teamspaceStateChanged("you're in the teamspace already"), nil
		case teamspace.ArchivedAt != 0:
			return teamspaceStateChanged("the teamspace is archived: it takes no one until it is restored"), nil
		}
	}
	switch action {
	case teamspaceActionJoin:
		switch {
		case input.InviteToken != "":
			return teamspaceDenied(teamspaceJoinLinkMessage), nil
		case teamspace.Access == teamspaceAccessClosed && decision.RequestPending:
			return teamspaceDenied(teamspaceJoinRequestWaitsMessage), nil
		case teamspace.Access == teamspaceAccessClosed:
			return teamspaceDenied(teamspaceJoinByRequestMessage), nil
		case teamspace.Access == teamspaceAccessPrivate:
			return teamspaceDenied(teamspacePrivateMembersMessage), nil
		}
	case teamspaceActionRequest:
		switch {
		case decision.RequestPending:
			return teamspaceStateChanged(teamspaceRequestWaitsReason), nil
		case decision.CanJoin:
			return teamspaceDenied(teamspaceRequestJoinMessage), nil
		case teamspace.Access == teamspaceAccessPrivate:
			return teamspaceDenied(teamspacePrivateMembersMessage), nil
		}
	case teamspaceActionLeave:
		if !decision.Joined {
			return teamspaceStateChanged("you aren't in the teamspace, so there's nothing to leave"), nil
		}
		// A default teamspace keeps everyone, a group's member too.
		settings, err := loadTeamspaceSettings(app, authority)
		if err != nil {
			return teamspaceRefusal{}, err
		}
		if decision.MembershipSource == "default" || settings.isDefault(teamspace.ID) {
			return teamspaceRefusal{status: http.StatusConflict, code: errorCodeTeamspaceDefaultMember, message: teamspaceDefaultMemberMessage}, nil
		}
		if decision.MembershipSource == "group" {
			return teamspaceDenied(fmt.Sprintf(teamspaceLeaveGroupMessage, teamspaceGroupsNamed(decision.MembershipGroups))), nil
		}
	}
	return teamspaceRefusal{}, nil
}

// teamspaceGroupsNamed names the groups that keep someone in a teamspace,
// each in quotes.
func teamspaceGroupsNamed(groups []string) string {
	named := make([]string, 0, len(groups))
	for _, group := range groups {
		if strings.TrimSpace(group) != "" {
			named = append(named, `"`+group+`"`)
		}
	}
	switch len(named) {
	case 0:
		return "a group"
	case 1:
		return "the group " + named[0]
	}
	return "the groups " + strings.Join(named, ", ")
}
