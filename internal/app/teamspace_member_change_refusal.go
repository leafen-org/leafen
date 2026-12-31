package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Why a change to a teamspace is refused to someone who sees the teamspace
// but may not make it, by the change: theirs to ask its owners for, not one
// on a teamspace that isn't there.
const (
	teamspaceMembersRefusedMessage  = "You can't change this teamspace's members: ask one of its owners."
	teamspaceSettingsRefusedMessage = "You can't change this teamspace's settings or delete it: ask one of its owners."
	teamspaceAccessRefusedMessage   = "Only this teamspace's owners change its access level: ask one of them."
	teamspaceArchiveRefusedMessage  = "Only this teamspace's owners archive it or restore it: ask one of them."
	teamspaceDefaultRefusedMessage  = "Only a workspace owner who owns this teamspace makes it a default teamspace."
	teamspaceAccessRefusedField     = "only the teamspace's owners change it"
)

// teamspaceChangeRefusal is how a change to a teamspace — who is in it or
// with which role (adding, a role, taking out, a request answered), its
// settings, its access level, archiving or restoring it, making it a
// default, deleting it, joining it, asking to join it, leaving it — is
// refused to someone who sees the teamspace: why, with the field it refuses
// where one is to blame (an access level the change sets), or the zero
// value for any other refusal. Told "Teamspace not found." while it was open
// in front of them, they couldn't tell why nothing changed (2026-12-11: a
// member who doesn't manage it, its window offering a role; its archiving,
// restoring, access level and default the same; one in it through a group
// leaving it, a join or a request it doesn't take the same). One who can't
// see the teamspace still hears it isn't there, and one who holds what the
// change takes, refused for another cause, hears that cause as before.
func teamspaceChangeRefusal(app core.App, actorID, workspaceID string, input teamspaceMutationInput, err error) teamspaceRefusal {
	if !errors.Is(err, errTeamspaceNotFound) && !isPermissionDenied(err) {
		return teamspaceRefusal{}
	}
	teamspaceID := strings.TrimSpace(input.TeamspaceID)
	if teamspaceID == "" {
		return teamspaceRefusal{}
	}
	// In a workspace on another server by now that is why, whatever else would be (movedWorkspaceFailureAnswer).
	if _, moved := workspaceMovedTo(app, workspaceID); moved {
		return teamspaceRefusal{}
	}
	action := strings.TrimSpace(input.Action)
	switch action {
	case teamspaceActionAddMember, teamspaceActionUpdateMember, teamspaceActionRemoveMember, teamspaceActionRespond,
		teamspaceActionUpdate, teamspaceActionArchive, teamspaceActionRestore, teamspaceActionSetDefault, teamspaceActionDelete,
		teamspaceActionJoin, teamspaceActionRequest, teamspaceActionLeave:
	default:
		return teamspaceRefusal{}
	}
	authority, teamspace, decision, seen := authorizeTeamspaceInvited(app, actorID, workspaceID, teamspaceID, false, false)
	if seen != nil { // dropped read: the refusal's words only; unread, it stays not found
		return teamspaceRefusal{}
	}
	owner := decision.MembershipRole == teamspaceMemberRoleOwner
	switch action {
	case teamspaceActionJoin, teamspaceActionRequest, teamspaceActionLeave:
		// dropped read: as above, words only
		refusal, _ := teamspaceMembershipRefusal(app, authority, teamspace, decision, input)
		return refusal
	case teamspaceActionAddMember, teamspaceActionUpdateMember, teamspaceActionRemoveMember, teamspaceActionRespond:
		return teamspaceDenied(teamspaceMembersRefusedMessage)
	case teamspaceActionArchive, teamspaceActionRestore:
		if !owner {
			return teamspaceDenied(teamspaceArchiveRefusedMessage)
		}
	case teamspaceActionSetDefault:
		if !owner || authority.Workspace.Role != workspaceRoleOwner {
			return teamspaceDenied(teamspaceDefaultRefusedMessage)
		}
	case teamspaceActionUpdate, teamspaceActionDelete:
		// dropped read: as above, words only
		manages, err := managesTeamspace(app, authority, teamspace.ID, decision)
		switch {
		case err != nil:
		case !manages:
			return teamspaceDenied(teamspaceSettingsRefusedMessage)
		case action == teamspaceActionUpdate && input.Access != teamspace.Access && !owner:
			refusal := teamspaceDenied(teamspaceAccessRefusedMessage)
			refusal.field, refusal.problem = "access", teamspaceAccessRefusedField
			return refusal
		}
	}
	return teamspaceRefusal{}
}
