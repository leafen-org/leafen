package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Where a page is asked to be made, whether its maker may make one there now
// (page_creation_admission.go), and whom its making is told to.

// pageCreationWorkspace is the workspace a page is asked to be made in, as
// the person may write there.
func pageCreationWorkspace(app core.App, principalID string, input pageCreationAdmissionInput) (workspaceAuthorization, error) {
	authorization, err := authorizeWorkspace(app, principalID, input.WorkspaceID, permissionWorkspaceWrite)
	if isPermissionDenied(err) && input.TeamspaceID == "" {
		// A guest waiting to be a member makes private pages meanwhile
		// (pending_guest_private_pages.go); a sub-page still needs its parent.
		authorization, err = pendingGuestPageCreationWorkspace(app, principalID, input.WorkspaceID)
	}
	if isPermissionDenied(err) && input.ParentID != "" {
		// A guest who may edit a page adds sub-pages to it (2026-11-06: "/페이지"
		// in a shared page failed for one); the parent's own check below holds
		// them to it.
		authorization, err = pageGrantCreationWorkspace(app, principalID, input.WorkspaceID)
	}
	if isPermissionDenied(err) && input.AwaitsRow != "" {
		authorization, err = authorizeWorkspaceImportWriter(app, principalID, input.WorkspaceID, input.AwaitsRow)
	}
	return authorization, err
}

// pageCreationPlace is the teamspace a page made where asked is in, "" for a
// private page, or why none is made there now.
func pageCreationPlace(
	app core.App, principalID string, authorization workspaceAuthorization, input pageCreationAdmissionInput,
) (string, pageCreationAdmissionStatus, error) {
	teamspaceID := input.TeamspaceID
	if input.ParentID == "" && teamspaceID == "" && input.AwaitsRow == "" {
		// A private page, which a restricted member makes only while the
		// organization lets them (organization_request_controls.go).
		if refused, err := restrictedPrivatePagesRefused(app, authorization); err != nil || refused {
			return "", pageCreationParentDenied, err
		}
	}
	if input.ParentID != "" {
		// A sub-page is part of its parent's body, a database page's included.
		parent, err := authorizePageBody(app, principalID, input.ParentID, permissionWorkspaceWrite)
		if err == nil && parent.Workspace.WorkspaceID != authorization.WorkspaceID {
			return "", pageCreationParentConflict, nil
		}
		// Never inside the trash, the parent's or a page's above it.
		if trashed, trashErr := pageCreationParentTrashed(
			app, principalID, authorization.WorkspaceID, input.ParentID, err,
		); trashErr != nil {
			return "", pageCreationApplied, trashErr
		} else if trashed {
			return "", pageCreationParentInTrash, nil
		}
		if isPermissionDenied(err) || isPageInTrashRefusal(err) {
			return "", pageCreationParentRefusal(app, principalID, input.ParentID), nil
		}
		if err != nil {
			return "", pageCreationApplied, err
		}
		fenced, err := wikiMutationFenceActive(app, input.ParentID)
		if err != nil {
			return "", pageCreationApplied, err
		}
		// A locked page still takes new sub-pages from the sidebar's "+"; its lock
		// guards its own body and title. A
		// full-page database holds only its database; its pages are rows.
		if fenced || isFullPageDatabase(parent.Page) {
			return "", pageCreationParentConflict, nil
		}
		parentTeamspaceID := parent.Page.GetString("teamspace_id")
		if teamspaceID != "" && teamspaceID != parentTeamspaceID {
			return "", pageCreationParentConflict, nil
		}
		teamspaceID = parentTeamspaceID
	} else if teamspaceID != "" {
		teamspaceWorkspace, role, err := effectiveTeamspacePageAccessRole(
			app, principalID, authorization.WorkspaceID, teamspaceID,
		)
		if err != nil && !isPermissionDenied(err) {
			return "", pageCreationApplied, err
		}
		if err != nil || role < pageAccessRoleEdit {
			return "", pageCreationParentDenied, nil
		}
		if teamspaceWorkspace.WorkspaceID != authorization.WorkspaceID {
			return "", pageCreationParentConflict, nil
		}
	}
	return teamspaceID, pageCreationApplied, nil
}

// tellPageCreated tells the rest of the server of a page just made: its
// parent, no longer a draft, the workspace's activity, the legal holds and
// the search index.
func tellPageCreated(
	app core.App, authorization workspaceAuthorization, page *core.Record, principalID string,
	input pageCreationAdmissionInput, createdAt int64,
) error {
	// A draft is told in the workspace's activity once something is put in
	// it, a page made inside it among them (page_drafts.go).
	if input.ParentID != "" {
		if _, err := keepPageDraft(app, input.ParentID); err != nil {
			return err
		}
	}
	if draft, err := recordPageDraft(app, page, principalID, input, createdAt); err != nil {
		return err
	} else if !draft {
		if err := recordWorkspacePageCreated(app, page, principalID, createdAt); err != nil {
			return err
		}
	}
	if err := recordNotionAdminLegalHoldPageInteraction(app, pageCreatedInteraction(
		authorization.Organization.OrganizationID,
		authorization.WorkspaceID, page.Id, principalID, createdAt,
	)); err != nil {
		return err
	}
	if err := markSearchDirty(app, page); err != nil {
		return err
	}
	return nil
}
