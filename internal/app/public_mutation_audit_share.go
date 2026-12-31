package app

import (
	"database/sql"
	"errors"
	"time"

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
	// Whether its people make pages in the database it is of, before and
	// after (share_page_making.go): that alone turned, the role reads the same.
	FromMakesPages bool `json:"fromMakesPages,omitempty"`
	ToMakesPages   bool `json:"toMakesPages,omitempty"`
	// When the page's own web link ends, before and after a change of it, ""
	// for never: that alone moved, the role reads the same.
	FromExpiresAt string `json:"fromExpiresAt,omitempty"`
	ToExpiresAt   string `json:"toExpiresAt,omitempty"`
}

// loadPublicMutationAuditShare reads a share of the page as the share window
// names it, or nothing when the page has no such share.
func loadPublicMutationAuditShare(app core.App, pageID, where string, params dbx.Params) (*publicMutationAuditShare, error) {
	row := storedPublicMutationPermission{}
	params["pageId"] = pageID
	err := app.DB().NewQuery(`
		SELECT [[permission]].[[id]],[[permission]].[[principal_type]],[[permission]].[[principal_id]],
			` + publicMutationPrincipalColumnsSQL + `, [[permission]].[[role]], [[permission]].[[makes_pages]]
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
	share := auditShareNamed(app, row)
	share.From, share.FromMakesPages = row.Role, row.MakesPages && sharePageMakingRole(row.Role)
	return share, nil
}

// auditShareNamed is whom a share names, as its audit line says it: a person
// by their name or address, a group by its name, everyone in a workspace and
// a teamspace's owners or members by that place's name, a connection by its
// own, and anyone on the web by nothing.
func auditShareNamed(app core.App, row storedPublicMutationPermission) *publicMutationAuditShare {
	share := &publicMutationAuditShare{PrincipalType: row.PrincipalType, PrincipalID: row.PrincipalID,
		Name: row.PrincipalLabel, UserID: row.PrincipalUser}
	named := ""
	switch row.PrincipalType {
	case publicMutationPrincipalUser:
		share.UserID = row.PrincipalID
		return share
	case publicMutationPrincipalWorkspace:
		named = `SELECT [[name]] FROM {{leafen_workspaces}} WHERE [[id]]={:id}`
	case auditSharePrincipalTeamspaceOwners, auditSharePrincipalTeamspaceMembers:
		named = `SELECT [[name]] FROM {{leafen_teamspaces}} WHERE [[id]]={:id}`
	case auditSharePrincipalConnection:
		named = `SELECT [[client_name]] FROM {{leafen_notion_oauth_grants}} WHERE [[id]]={:id}`
	case auditSharePrincipalWeb:
		share.Name = ""
		return share
	default:
		return share
	}
	share.Name = ""
	// dropped read: names the place on the audit line only; unread, whom it is about is said without it
	_ = app.DB().NewQuery(named).Bind(dbx.Params{"id": row.PrincipalID}).Row(&share.Name)
	return share
}

// publicMutationAuditShareBefore is the share a change of who has the page
// names, as it was before the change: the one a role change or a removal
// names, or the one a share with someone the page already has changes.
func publicMutationAuditShareBefore(app core.App, workspaceID, pageID string, input publicMutationInput) (*publicMutationAuditShare, error) {
	switch input.Action {
	case publicMutationActionSetWebSharing:
		// Anyone with the page's link, by its own or the one it opens by.
		ids, err := loadPageAccessAncestorIDs(app, workspaceID, pageID)
		if err != nil {
			return nil, err
		}
		role, err := pageWebLinkRole(app, workspaceID, ids, time.Now().UTC())
		if err != nil {
			return nil, err
		}
		ends := ""
		_, err = queryRow(app.DB().NewQuery(`SELECT [[expires_at]] FROM {{leafen_public_share_links}}
			WHERE [[workspace_id]]={:workspaceId} AND [[root_page_id]]={:pageId} AND [[root_container_id]]='' AND [[web_enabled]]=1`).
			Bind(dbx.Params{"workspaceId": workspaceID, "pageId": pageID}), &ends)
		return &publicMutationAuditShare{PrincipalType: auditSharePrincipalWeb, From: role, FromExpiresAt: ends}, err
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
	if before == nil && input.Action != publicMutationActionGrantPermission {
		return nil, nil
	}
	if input.Action == publicMutationActionSetWebSharing {
		after, err := publicMutationAuditShareBefore(app, workspaceID, pageID, input)
		if err == nil {
			before.To, before.ToExpiresAt = after.From, after.FromExpiresAt
		}
		return before, err
	}
	share, err := publicMutationAuditShareBefore(app, workspaceID, pageID, input)
	if err != nil || share == nil && before == nil {
		return nil, err
	}
	makes := share != nil && share.FromMakesPages
	if before == nil {
		share.From, share.FromMakesPages, before = "", false, share
	}
	before.To, before.ToMakesPages = input.Role, makes
	return before, nil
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
	// A connection has no role on a page but what it may do anywhere.
	if share.PrincipalType == auditSharePrincipalConnection {
		return
	}
	metadata["from"], metadata["to"] = share.From, share.To
	if share.FromExpiresAt != share.ToExpiresAt || share.ToExpiresAt != "" {
		metadata["fromExpiresAt"], metadata["toExpiresAt"] = share.FromExpiresAt, share.ToExpiresAt
	}
	if share.FromMakesPages || share.ToMakesPages {
		metadata["fromMakesPages"], metadata["toMakesPages"] = share.FromMakesPages, share.ToMakesPages
	}
}
