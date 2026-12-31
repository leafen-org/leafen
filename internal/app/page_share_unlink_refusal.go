package app

// Unlinking a page from the pages above is a change of one person's
// inherited access, which the change names: told only "principalType is
// user, email, group, integration or workspace", an agent asking to stop the
// page following the pages above learned nothing of whose (2026-12-03). The
// refusal says what unlink does and where those people are listed.

// pageShareUnlinkNamesNoOne refuses an unlink that names no one.
func pageShareUnlinkNamesNoOne() error {
	return publicMutationFieldsRefused([]string{publicMutationFieldPrincipalType, publicMutationFieldPrincipalID},
		"unlink changes one inherited access, and with it the page stops following the pages above: principalType and "+
			"principalId name whose, as state.inheritedGroups[].people in GET /pages/{pageId}/public-mutations lists them, and role is what they keep, "+
			"left out for none; every other inherited access stays, as the page's own. To stop following the pages above with everyone's "+
			"access as it is, and so leave the site a page above is published as, the action is "+pageShareInheritanceDetach+", which names no one")
}
