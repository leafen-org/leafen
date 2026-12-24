package app

import (
	"cmp"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A guest exports a page of the workspace — a database or blocks on it too —
// only where they have the page's full access: "⋯"'s "내보내기" and "페이지
// 내용 복사하기" are dimmed for a guest given edit, comment or read, on for
// one given full access (the menus read the same rule,
// pageReaderChrome.ts's copiesPageContents). They follow, download, retry
// and cancel their own exports as the workspace's people do theirs.

// refuseGuestPageExport refuses a guest's export of a page they don't have
// full access to — a database item's page by its own rule, its database
// page's or its own shares; the workspace's own people export any page they
// read.
func refuseGuestPageExport(app core.App, actorID, workspaceID string, page *core.Record) error {
	guest, err := workspaceGuest(app, actorID, workspaceID)
	if err != nil || !guest {
		return err
	}
	// Whether it is theirs in full, held to read or not (undo_hold_reading.go).
	if isDatabaseRowPageRecord(page) {
		_, err = pageAccessDespiteHold(authorizeRowPageRecord(app, actorID, page, pageAccessRoleFullAccess))
	} else {
		_, err = pageAccessDespiteHold(authorizePageAccessRole(app, actorID, page.Id, pageAccessRoleFullAccess))
	}
	return err
}

// workspaceExportOrganization is the organization whose rules hold the
// exports one follows in a workspace, refused (permission denied) to one who
// is neither its person (authorizeWorkspaceToExport) nor a guest a page of
// it is shared with.
func workspaceExportOrganization(app core.App, actorID, workspaceID string) (string, error) {
	authorization, err := authorizeWorkspaceToExport(app, actorID, workspaceID, permissionWorkspaceRead)
	if !isPermissionDenied(err) {
		return authorization.Organization.OrganizationID, err
	}
	if shared, shareErr := hasBootstrapGuestShare(app, actorID, workspaceID); shareErr != nil || !shared {
		return "", cmp.Or(shareErr, err)
	}
	workspace, err := findRecordRemembered(app, workspacesCollection, workspaceID)
	if err != nil {
		return "", err
	}
	return workspace.GetString("organization"), nil
}
