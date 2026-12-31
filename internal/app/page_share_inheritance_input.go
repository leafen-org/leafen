package app

// What a change of where a page takes its access from may say, by its action
// (page_share_inheritance.go).

// pageShareInheritanceInputRefusal is why a change of where a page takes
// its access from can't be made as sent, or nil.
func pageShareInheritanceInputRefusal(input publicMutationShareInheritanceInput) error {
	if input.ExpectedRevision < 0 {
		return publicMutationRefused("expectedRevision is the sharing settings' revision as GET reads it, 0 or more")
	}
	switch input.Action {
	case pageShareInheritanceRelink:
		if input.PrincipalType != "" || input.PrincipalID != "" || input.Role != "" {
			return publicMutationRefused("relink takes no principalType, principalId or role")
		}
	case pageShareInheritanceDetach:
		if input.PrincipalType != "" || input.PrincipalID != "" || input.Role != "" {
			return publicMutationRefused("detach takes no principalType, principalId or role: everyone keeps the access they have")
		}
	case pageShareInheritanceUnlink:
		switch {
		case input.PrincipalType == "" && input.PrincipalID == "": // whose, said (page_share_unlink_refusal.go)
			return pageShareUnlinkNamesNoOne()
		case !validPublicMutationPrincipal(input.PrincipalType):
			return publicMutationRefused("principalType is user, email, group, integration or workspace, not %q", input.PrincipalType)
		case input.PrincipalID == "" || len(input.PrincipalID) > 255:
			return publicMutationRefused("principalId names whose inherited access changes, up to 255 bytes")
		case input.Role != "" && !validPublicMutationRole(input.Role):
			return publicMutationRefused("role is left out (no access) or %s", publicMutationRoles)
		case input.HideFromSearch != nil && (input.PrincipalType != publicMutationPrincipalWorkspace || input.Role == ""):
			return publicMutationRefused("hideFromSearch goes with everyone in the workspace and the role they keep")
		}
	case pageShareInheritanceWebRole:
		switch {
		case input.PrincipalType != "" || input.PrincipalID != "":
			return publicMutationRefused("web_role takes no principalType or principalId")
		case input.Role != teamspacePageRoleNone && !pageLinkRoles[input.Role]:
			return publicMutationRefused("role is none, view, comment or edit for anyone with the link")
		}
	case pageShareInheritanceTeamspacePerson:
		// A teamspace member with a role of their own (public_mutation_teamspace_invited.go).
		switch {
		case input.PrincipalType != publicMutationPrincipalUser && input.PrincipalType != publicMutationPrincipalGroup:
			return publicMutationRefused("principalType is user or group, a teamspace member's, not %q", input.PrincipalType)
		case input.PrincipalID == "" || len(input.PrincipalID) > 255:
			return publicMutationRefused("principalId names the teamspace member whose role on the page changes, up to 255 bytes")
		case input.Role != "" && !validPublicMutationRole(input.Role):
			return publicMutationRefused("role is left out (no access) or %s", publicMutationRoles)
		}
	case pageShareInheritanceTeamspace:
		// A group may also have no access to the page ("사용 권한 없음"); everyone
		// outside an open teamspace only that (page_teamspace_open_role.go).
		switch {
		case input.PrincipalType != "" || input.PrincipalID != pageTeamspaceGroupOwner && input.PrincipalID != pageTeamspaceGroupMember &&
			input.PrincipalID != pageTeamspaceGroupEveryone:
			return publicMutationRefused("teamspace_role names the teamspace's group in principalId, owner, member or everyone, with no principalType")
		case input.PrincipalID == pageTeamspaceGroupEveryone && input.Role != teamspacePageRoleNone:
			return publicMutationRefused("role is none for everyone: only those invited keep the page, as general access's invited only")
		case !validPublicMutationRole(input.Role) && input.Role != teamspacePageRoleNone:
			return publicMutationRefused("role is none or %s", publicMutationRoles)
		}
	case pageShareInheritancePrivateOwner: // checked against the page (page_private_owner_role.go)
	default:
		return publicMutationRefused("action is unlink, detach, relink, web_role, teamspace_role, teamspace_person or private_owner, not %q", input.Action)
	}
	return nil
}
