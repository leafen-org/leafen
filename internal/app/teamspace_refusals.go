package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// What a refused teamspace change says to fix (request_refusal.go): the
// field and why after "Check the teamspace request.", and for a teamspace,
// member or request in a state the change can't start from, that state after
// "The teamspace changed. Check it again." A route keeps its status and code.

// teamspaceRefused refuses a teamspace change for the reason given.
func teamspaceRefused(format string, args ...any) error {
	return refuse(errTeamspaceInvalid, format, args...)
}

// teamspaceStateRefused refuses a teamspace change for the state given.
func teamspaceStateRefused(format string, args ...any) error {
	return refuse(errTeamspaceConflict, format, args...)
}

// Refusals more than one change or list says.
var (
	errTeamspaceIconNotHeld   = teamspaceRefused("icon names no image file of the workspace: upload it first, or send an emoji")
	errTeamspaceNotMember     = teamspaceStateRefused("principalId isn't in the teamspace: add_member adds them")
	errTeamspaceCursorInvalid = teamspaceRefused("the list's cursor isn't one it gave: leave it out to read from the start")
)

// teamspaceConflictMessage is a refused change's words: the state it can't
// start from, or that what it was read at changed since, with where the
// action's expectedRevision is read again — the workspace's teamspace
// settings for the actions on them, else the teamspace's own (2026-12-02: an
// agent sent the list's snapshotRevision for set_defaults and was told only
// to check the teamspace). A read, which names no action, says it changed.
func teamspaceConflictMessage(err error, action string) string {
	if reason := refusalReason(err); reason != "" {
		return refusalMessage("The teamspace can't be changed this way now.", reason)
	}
	switch action {
	case "", teamspaceActionCreate:
		return "The teamspace changed. Check it again."
	case teamspaceActionSetDefaults, teamspaceActionUpdateSettings:
		return "The workspace's teamspace settings changed since they were read: expectedRevision is settings.revision " +
			"as GET /workspaces/{workspaceId}/teamspaces reads it now, not its snapshotRevision. Read it again, then send the change."
	}
	return "The teamspace changed since it was read: expectedRevision is the teamspace's revision as it reads now — " +
		"teamspace.revision in GET /workspaces/{workspaceId}/teamspaces/{teamspaceId}, or teamspaces[].revision in GET /workspaces/{workspaceId}/teamspaces. " +
		"Read it again, then send the change."
}

var teamspaceActions = []string{
	teamspaceActionCreate, teamspaceActionUpdate, teamspaceActionJoin, teamspaceActionRequest, teamspaceActionRespond,
	teamspaceActionAddMember, teamspaceActionUpdateMember, teamspaceActionRemoveMember, teamspaceActionLeave,
	teamspaceActionUpdateSettings, teamspaceActionSetDefault, teamspaceActionSetDefaults, teamspaceActionArchive,
	teamspaceActionRestore, teamspaceActionOpenArchived, teamspaceActionKeepArchivedShut, teamspaceActionDelete,
}

func validateTeamspaceMutation(input teamspaceMutationInput) error {
	// A requestId at fault is said with the action's own faults, where it
	// names its fields together (teamspaceFieldsRefusal). The checks stay in
	// this function, where the operation list reads what each field takes.
	request := []apiErrorField{}
	problem := func(field apiErrorField) { request = append(request, field) }
	if input.RequestID == "" || utf8.RuneCountInString(input.RequestID) > maxTeamspaceMutationRequestIDRunes {
		errRequest := refuseFields(errTeamspaceInvalid, apiErrorField{Name: "requestId", Problem: fmt.Sprintf(
			"requestId is a new id of yours, 1–%d characters, so the same change sent again isn't made twice", maxTeamspaceMutationRequestIDRunes)})
		if !teamspaceActionSaysAllAtOnce(input.Action) {
			return errRequest
		}
		request = refusalFields(errRequest)
	}
	switch {
	case input.ExpectedRevision < 0:
		return teamspaceRefused("expectedRevision is the teamspace's revision as it was read, 0 or more")
	// Only a join, or a request to, carries an invite link's key.
	case input.InviteToken != "" && input.Action != teamspaceActionJoin && input.Action != teamspaceActionRequest:
		return teamspaceRefused("inviteToken goes only with action join or request")
	// Only a request to join says why.
	case input.JoinMessage != "" && input.Action != teamspaceActionRequest:
		return teamspaceRefused("joinMessage goes only with action request")
	case utf8.RuneCountInString(input.InviteToken) > workspaceInviteTokenRunes:
		return teamspaceRefused("inviteToken is at most %d characters, the invite link's key", workspaceInviteTokenRunes)
	}
	switch input.Action {
	case teamspaceActionCreate:
		if input.TeamspaceID != "" {
			request = append(request, apiErrorField{Name: "teamspaceId", Problem: "teamspaceId is left out to create one: the new teamspace's id is given back"})
		}
		if input.ExpectedRevision != 0 {
			request = append(request, apiErrorField{Name: "expectedRevision", Problem: "expectedRevision is 0 to create a teamspace"})
		}
		return teamspaceSettingsRefusal(input, request...)
	case teamspaceActionUpdate:
		return teamspaceSettingsRefusal(input, append(request, teamspaceTargetFields(input)...)...)
	case teamspaceActionJoin, teamspaceActionLeave, teamspaceActionArchive, teamspaceActionRestore, teamspaceActionDelete,
		teamspaceActionOpenArchived, teamspaceActionKeepArchivedShut:
		return teamspaceFieldsRefusal(append(request, teamspaceTargetFields(input)...))
	case teamspaceActionRequest:
		if _, ok := teamspaceJoinMessage(input.JoinMessage); !ok {
			return teamspaceRefused("joinMessage is at most %d characters of text: why one asks to join, or left out", maxTeamspaceJoinMessageRunes)
		}
		return teamspaceFieldsRefusal(append(request, teamspaceTargetFields(input)...))
	case teamspaceActionRespond:
		request = append(request, teamspaceTargetFields(input)...)
		if input.JoinRequestID == "" {
			problem(apiErrorField{Name: "joinRequestId", Problem: "joinRequestId is empty: it names the request to join to answer"})
		}
		if input.JoinResponse != teamspaceRequestApproved && input.JoinResponse != teamspaceRequestDenied {
			problem(apiErrorField{Name: "joinResponse", Allowed: []string{teamspaceRequestApproved, teamspaceRequestDenied},
				Problem: fmt.Sprintf("joinResponse is %s or %s, not %q", teamspaceRequestApproved, teamspaceRequestDenied, input.JoinResponse)})
		}
		return teamspaceFieldsRefusal(request)
	case teamspaceActionAddMember, teamspaceActionUpdateMember, teamspaceActionRemoveMember:
		// Whom it names, and the role it gives.
		request = append(request, teamspaceTargetFields(input)...)
		if input.PrincipalType != "user" && input.PrincipalType != "group" {
			problem(apiErrorField{Name: "principalType", Allowed: []string{"user", "group"},
				Problem: fmt.Sprintf("principalType is user or group, not %q", input.PrincipalType)})
		}
		if input.PrincipalID == "" {
			problem(apiErrorField{Name: "principalId", Problem: "principalId is empty: it names the person or group"})
		}
		if input.Action != teamspaceActionRemoveMember && !validTeamspaceMemberRole(input.MemberRole) {
			problem(apiErrorField{Name: "memberRole", Allowed: []string{teamspaceMemberRoleOwner, teamspaceMemberRoleMember},
				Problem: fmt.Sprintf("memberRole is %s or %s, not %q", teamspaceMemberRoleOwner, teamspaceMemberRoleMember, input.MemberRole)})
		}
		return teamspaceFieldsRefusal(request)
	case teamspaceActionUpdateSettings:
		switch {
		case input.TeamspaceID != "":
			return teamspaceRefused("teamspaceId is left out: update_settings changes the workspace's teamspace settings")
		case input.OwnersOnlyCreate == nil:
			return teamspaceRefused("ownersOnlyCreate is true or false: whether only workspace owners make teamspaces")
		case input.ExpectedRevision < 1:
			return teamspaceRefused("expectedRevision is settings.revision as GET /workspaces/{workspaceId}/teamspaces reads it, 1 or more")
		}
	case teamspaceActionSetDefault:
		if err := teamspaceTargetRefusal(input); err != nil {
			return err
		}
		if input.DefaultTeamspaceID != input.TeamspaceID {
			return teamspaceRefused("defaultTeamspaceId is the teamspaceId the change names")
		}
	case teamspaceActionSetDefaults:
		// The workspace's whole list, against its settings' revision.
		switch {
		case input.TeamspaceID != "" || input.DefaultTeamspaceID != "":
			return teamspaceRefused("teamspaceId and defaultTeamspaceId are left out: set_defaults names the whole list in defaultTeamspaceIds")
		case input.ExpectedRevision < 1:
			return teamspaceRefused("expectedRevision is settings.revision as GET /workspaces/{workspaceId}/teamspaces reads it, 1 or more")
		}
		seen := make(map[string]struct{}, len(input.DefaultTeamspaceIDs))
		for index, id := range input.DefaultTeamspaceIDs {
			if id == "" {
				return teamspaceRefused("defaultTeamspaceIds[%d] is empty", index)
			}
			if _, again := seen[id]; again {
				return teamspaceRefused("defaultTeamspaceIds[%d] names %s a second time", index, id)
			}
			seen[id] = struct{}{}
		}
	default:
		return teamspaceRefused("action is one of %s, not %q", strings.Join(teamspaceActions, ", "), input.Action)
	}
	return nil
}

// teamspaceTargetRefusal is why a change of one teamspace doesn't name it as
// it was read, or nil.
func teamspaceTargetRefusal(input teamspaceMutationInput) error {
	return teamspaceFieldsRefusal(teamspaceTargetFields(input))
}

// teamspaceTargetFields are a change of one teamspace's fields that don't
// name it as it was read, each with why: its id and its revision.
func teamspaceTargetFields(input teamspaceMutationInput) []apiErrorField {
	problems := []apiErrorField{}
	if input.TeamspaceID == "" {
		problems = append(problems, apiErrorField{Name: "teamspaceId",
			Problem: fmt.Sprintf("teamspaceId is empty: it names the teamspace to %s", strings.ReplaceAll(input.Action, "_", " "))})
	}
	if input.ExpectedRevision < 1 {
		problems = append(problems, apiErrorField{Name: "expectedRevision",
			Problem: "expectedRevision is the teamspace's revision as GET /workspaces/{workspaceId}/teamspaces/{teamspaceId} reads it, 1 or more"})
	}
	return problems
}

// teamspaceActionSaysAllAtOnce is whether an action names its fields at
// fault together, its requestId among them (2026-12-03: a closed
// teamspace's create took four refusals, its requestId said alone first).
func teamspaceActionSaysAllAtOnce(action string) bool {
	switch action {
	case teamspaceActionCreate, teamspaceActionUpdate, teamspaceActionJoin, teamspaceActionLeave, teamspaceActionArchive,
		teamspaceActionRestore, teamspaceActionOpenArchived, teamspaceActionKeepArchivedShut, teamspaceActionDelete, teamspaceActionRequest, teamspaceActionRespond,
		teamspaceActionAddMember, teamspaceActionUpdateMember, teamspaceActionRemoveMember:
		return true
	}
	return false
}

// teamspaceFieldsRefusal refuses a change for the fields at fault, or is nil
// for none.
func teamspaceFieldsRefusal(problems []apiErrorField) error {
	if len(problems) == 0 {
		return nil
	}
	return refuseFields(errTeamspaceInvalid, problems...)
}

// teamspaceSettingsRefusal is why a teamspace's name, access, page roles or
// members' rights can't be kept, or nil: every field at fault at once, each
// with why, after any the action found before (2026-12-02: a create made by
// hand learned its required fields one refusal at a time). An open
// teamspace's membersCanInvite is kept as sent and reads true while it is
// open, fixed there (teamspaceMembersInvite); the operations
// list says so beside the operation (2026-12-02: an agent sent false for an
// open one and read true back, with nothing saying why).
func teamspaceSettingsRefusal(input teamspaceMutationInput, before ...apiErrorField) error {
	pageRoles := []string{teamspacePageRoleView, teamspacePageRoleComment, teamspacePageRoleEdit, teamspacePageRoleFullAccess}
	problems := append([]apiErrorField{}, before...)
	add := func(name string, allowed []string, format string, args ...any) {
		problems = append(problems, apiErrorField{Name: name, Problem: fmt.Sprintf(format, args...), Allowed: allowed})
	}
	switch {
	case input.Name == "":
		add("name", nil, "name is empty: a teamspace has a name")
	case utf8.RuneCountInString(input.Name) > maxTeamspaceNameRunes:
		add("name", nil, "name is %d characters, over %d", utf8.RuneCountInString(input.Name), maxTeamspaceNameRunes)
	}
	if utf8.RuneCountInString(input.Description) > maxTeamspaceDescriptionRunes {
		add("description", nil, "description is %d characters, over %d", utf8.RuneCountInString(input.Description), maxTeamspaceDescriptionRunes)
	}
	if access := []string{teamspaceAccessOpen, teamspaceAccessClosed, teamspaceAccessPrivate}; !validTeamspaceAccess(input.Access) {
		add("access", access, "access is %s, %s or %s, not %q", teamspaceAccessOpen, teamspaceAccessClosed, teamspaceAccessPrivate, input.Access)
	}
	if !validTeamspacePageRole(input.MemberPageRole) {
		add("memberPageRole", pageRoles, "memberPageRole is %s, not %q", strings.Join(pageRoles, ", "), input.MemberPageRole)
	}
	if !validTeamspaceOutsideRole(input.OpenPageRole) {
		add("openPageRole", append(slices.Clone(pageRoles), teamspacePageRoleNone),
			"openPageRole is %s or %s, not %q", strings.Join(pageRoles, ", "), teamspacePageRoleNone, input.OpenPageRole)
	}
	if input.MembersCanInvite == nil {
		add("membersCanInvite", nil, "membersCanInvite is true or false: whether its members, not only its owners, add people")
	}
	if input.MembersCanEditSidebar == nil {
		add("membersCanEditSidebar", nil, "membersCanEditSidebar is true or false: whether its members, not only its owners, change its sidebar")
	}
	if len(problems) == 0 {
		return nil
	}
	return refuseFields(errTeamspaceInvalid, problems...)
}

func init() {
	shape := nativeOperationShape("POST " + teamspaceMutationPath)
	note := "An open teamspace, which anyone in the workspace may join, lets its members add people whatever membersCanInvite says, " +
		"and reads membersCanInvite true while it is open; a closed or private one keeps it as sent."
	if held := nativeOperationNotes[shape]; held != "" {
		note = held + " " + note
	}
	nativeOperationNotes[shape] = note
}
