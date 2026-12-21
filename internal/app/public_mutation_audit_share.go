package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// publicMutationAuditShare is whose share a change of who has a page touched
// and its role before and after ("" none), as the organization's audit line
// names them: an auditor asks who was given what, by whom and when, and the
// line said only that the page's sharing changed (2026-12-03: a guest's
// edit → view → comment, made for a deadline, was found in no log).
type publicMutationAuditShare struct {
	PrincipalType string `json:"principalType"`
	PrincipalID   string `json:"principalId"`
	// Name is the person's name or address, the group's name, as the page's
	// share window showed it then.
	Name string `json:"name"`
	// UserID is the account a person's share names, by its id or its address.
	UserID string `json:"userId,omitempty"`
	From   string `json:"from"`
	To     string `json:"to"`
}

// loadPublicMutationAuditShare reads a share of the page as the share window
// names it, or nothing when the page has no such share.
func loadPublicMutationAuditShare(app core.App, pageID, where string, params dbx.Params) (*publicMutationAuditShare, error) {
	row := storedPublicMutationPermission{}
	params["pageId"] = pageID
	err := app.DB().NewQuery(`
		SELECT [[permission]].[[id]],[[permission]].[[principal_type]],[[permission]].[[principal_id]],
			` + publicMutationPrincipalColumnsSQL + `, [[permission]].[[role]]
		FROM {{leafen_page_permissions}} [[permission]]
		` + publicMutationPrincipalJoinsSQL + `
		WHERE [[permission]].[[page_id]]={:pageId} AND ` + where + `
		ORDER BY [[permission]].[[created_at]],[[permission]].[[id]] LIMIT 1
	`).Bind(params).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	share := &publicMutationAuditShare{PrincipalType: row.PrincipalType, PrincipalID: row.PrincipalID,
		Name: row.PrincipalLabel, UserID: row.PrincipalUser, From: row.Role}
	switch row.PrincipalType {
	case publicMutationPrincipalUser:
		share.UserID = row.PrincipalID
	case publicMutationPrincipalWorkspace:
		// Everyone in the workspace, named by the workspace's name.
		share.Name = ""
		// dropped read: names the workspace on the audit line only; unread, its everyone is named without it
		_ = app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_workspaces}} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": row.PrincipalID}).Row(&share.Name)
	}
	return share, nil
}

// publicMutationAuditShareBefore is the share a change of who has the page
// names, as it was before the change: the one a role change or a removal
// names, or the one a share with someone the page already has changes.
func publicMutationAuditShareBefore(app core.App, workspaceID, pageID string, input publicMutationInput) (*publicMutationAuditShare, error) {
	switch input.Action {
	case publicMutationActionUpdatePermission, publicMutationActionRemovePermission:
		return loadPublicMutationAuditShare(app, pageID, `[[permission]].[[id]]={:id}`, dbx.Params{"id": input.PermissionID})
	case publicMutationActionGrantPermission:
		principalType, principalID, err := storedSharePrincipal(app, pageShareHolder, workspaceID, pageID, input.PrincipalType, input.PrincipalID)
		if err != nil || principalID == "" {
			return nil, err
		}
		return loadPublicMutationAuditShare(app, pageID, `[[permission]].[[principal_type]]={:type} AND [[permission]].[[principal_id]]={:principal}`,
			dbx.Params{"type": principalType, "principal": principalID})
	}
	return nil, nil
}

// publicMutationAuditShareAfter completes the share a change touched with
// the role it gives now: the role asked for, or none once removed; a new
// share is read as it was made.
func publicMutationAuditShareAfter(
	app core.App, workspaceID, pageID string, input publicMutationInput, before *publicMutationAuditShare,
) (*publicMutationAuditShare, error) {
	if input.Action == publicMutationActionRemovePermission {
		if before != nil {
			before.To = ""
		}
		return before, nil
	}
	if before != nil {
		before.To = input.Role
		return before, nil
	}
	if input.Action != publicMutationActionGrantPermission {
		return nil, nil
	}
	share, err := publicMutationAuditShareBefore(app, workspaceID, pageID, input)
	if err != nil || share == nil {
		return share, err
	}
	share.From, share.To = "", input.Role
	return share, nil
}

// publicMutationAuditShareMetadata puts the share a change touched on its
// audit line: who (the account's id beside the name, so a deleted account's
// name leaves the line as other people's do), and its role before and after.
func publicMutationAuditShareMetadata(metadata map[string]any, share *publicMutationAuditShare) {
	if share == nil {
		return
	}
	metadata["principalType"], metadata["principalId"], metadata["member"] = share.PrincipalType, share.PrincipalID, share.Name
	if share.UserID != "" {
		metadata["memberId"] = share.UserID
	}
	metadata["from"], metadata["to"] = share.From, share.To
}
