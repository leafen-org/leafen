package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// Finding imported people and mapping them reach the pages that name them
// wherever those stand, as the move or migration that brought them did: a
// page in the trash (the mapping's AllowTrashedPage), and so a database's
// page whose row is in the trash or whose database is — its database's page
// in the trash, or the database deleted from its page — which people's edits
// can't reach. One restored later then names the member as the rest do
// (2026-12-02: a trashed database's pages were passed over, kept the
// imported person's name and, restored, listed them again). Who may map such
// a page is who may change it once it is out of the trash.

// authorizeImportedPeopleMappingPage authorizes principalID to map the
// imported people a page names: as they may change its body
// (authorizePageBody), a database's page in the trash as if it were out.
// The scan lists, and the mapping changes, the pages it admits.
func authorizeImportedPeopleMappingPage(app core.App, principalID, pageID string) (pageAuthorization, error) {
	authorization, err := authorizePageBody(app, principalID, pageID, importedPeopleMappingPermission)
	if !isPermissionDenied(err) {
		return authorization, err
	}
	trashed, trashedErr := authorizeImportedPeopleTrashedRowPage(app, principalID, pageID)
	if trashedErr != nil {
		return pageAuthorization{}, refusedUnlessStorage(err, trashedErr)
	}
	return trashed, nil
}

// authorizeImportedPeopleTrashedRowPage authorizes a database's page as
// authorizePageBody does (authorizeDatabaseRowBodyAt), its row, its
// database's page or its database in the trash or not.
func authorizeImportedPeopleTrashedRowPage(app core.App, principalID, pageID string) (pageAuthorization, error) {
	if row, err := isDatabaseRowPageRoom(app, pageID); err != nil || !row {
		return pageAuthorization{}, deniedUnless(err)
	}
	if fenced, err := blockMovePageFenceExceptOwnedCopy(app, principalID, pageID, ""); err != nil || fenced {
		return pageAuthorization{}, deniedUnless(err)
	}
	rowPage, err := findRecordRemembered(app, pagesCollection, pageID)
	if err != nil {
		return pageAuthorization{}, refusedUnlessStorage(permissionDenied(), err)
	}
	// A page of a database in the trash, or deleted from its page, through
	// the page holding the database.
	if inSource, found, err := authorizeRowPageInTrashedSource(app, principalID, rowPage, importedPeopleMappingPermission); err != nil || found {
		return inSource.Row, err
	}
	authority, err := loadDatabaseRowPageAuthority(app, pageID)
	if err != nil {
		return pageAuthorization{}, refusedUnlessStorage(permissionDenied(), err)
	}
	authorization, err := authorizeDatabaseRowPageRecord(app, principalID, authority,
		pageAccessRoleForWorkspaceRequirement(importedPeopleMappingPermission))
	if err != nil {
		return pageAuthorization{}, err
	}
	if authorization.Workspace.OwnerID != authority.OwnerID || authorization.Workspace.WorkspaceID != authority.WorkspaceID {
		return pageAuthorization{}, permissionDenied()
	}
	return authorization, nil
}

// showImportedPeopleEmails leaves the scan's people the addresses its reader
// is shown among the workspace's people anywhere else (peopleEmailShown). The
// member each is likely to be is found by the address before.
func showImportedPeopleEmails(authorization workspaceAuthorization, people []notionImportedPerson) {
	for index := range people {
		if email := people[index].Email; email != nil {
			people[index].Email = importedPeopleOptionalString(
				peopleEmailShown(authorization.Restricted, authorization.PrincipalID, people[index].SourceID, *email))
		}
	}
}
