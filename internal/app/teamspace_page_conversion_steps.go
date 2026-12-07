package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The steps a page turned into a teamspace takes after the teamspace is made
// (teamspace_page_conversion.go), in its transaction.

// addPageSharesToTeamspace makes the people and groups the page's share
// window names — its own shares and those of the pages above that its
// sharing follows, a person shared with by address too — members of the new
// teamspace, as Notion's moves "the
// people with access to this page" into it (seen 2026-12-03: a member the
// page was shared with by name joined as a member, its other teamspace's
// members didn't). One who may be in no teamspace — a guest, an integration,
// a restricted member the workspace keeps from teamspaces — keeps only their
// share; the maker is its owner already.
func addPageSharesToTeamspace(txApp core.App, authority teamspaceAuthority, pageID, teamspaceID string, now int64) error {
	workspaceID := authority.Workspace.WorkspaceID
	ids, err := loadPageAccessAncestorIDs(txApp, workspaceID, pageID)
	if err != nil {
		return err
	}
	params, places := dbx.Params{"workspaceId": workspaceID}, make([]string, 0, len(ids))
	for index, id := range ids {
		key := "page" + strconv.Itoa(index)
		params[key] = id
		places = append(places, "{:"+key+"}")
	}
	// A share by address names the account that proved it (pageSharePrincipals).
	shares := []struct {
		Type string `db:"principal_type"`
		ID   string `db:"principal_id"`
	}{}
	pages := strings.Join(places, ",")
	if err := txApp.DB().NewQuery(`
		SELECT [[principal_type]],[[principal_id]] FROM (
			SELECT [[principal_type]],[[principal_id]],MIN([[created_at]]) AS [[first]] FROM {{leafen_page_permissions}}
			WHERE [[workspace_id]]={:workspaceId} AND [[page_id]] IN (` + pages + `) AND [[principal_type]] IN ('user','group')
			GROUP BY [[principal_type]],[[principal_id]]
			UNION ALL
			SELECT 'user',[[account_email]].[[user_id]],MIN([[permission]].[[created_at]]) FROM {{leafen_page_permissions}} [[permission]]
			JOIN {{leafen_account_emails}} [[account_email]] ON [[account_email]].[[email]]=lower(trim([[permission]].[[principal_id]]))
				AND ` + provenAccountEmailInSQL("[[account_email]].", "[[permission]].[[workspace_id]]") + `
			WHERE [[permission]].[[workspace_id]]={:workspaceId} AND [[permission]].[[page_id]] IN (` + pages + `)
				AND [[permission]].[[principal_type]]='email'
			GROUP BY [[account_email]].[[user_id]]
		) ORDER BY [[first]],[[principal_id]]
	`).Bind(params).All(&shares); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, share := range shares {
		if seen[share.Type+":"+share.ID] || share.Type == "user" && share.ID == authority.Workspace.PrincipalID {
			continue
		}
		seen[share.Type+":"+share.ID] = true
		if takes, err := validTeamspacePrincipal(txApp, authority, share.Type, share.ID); err != nil || !takes {
			if err != nil {
				return err
			}
			continue
		}
		if err := enforceRestrictedMemberTeamspaceAdd(txApp, authority, true, share.Type, share.ID); err != nil {
			if errors.Is(err, errOrganizationSharingSecurityBlocked) {
				continue
			}
			return err
		}
		if _, err := upsertTeamspaceMember(txApp, authority, teamspaceID, share.Type, share.ID, teamspaceMemberRoleMember, now); err != nil {
			return err
		}
	}
	return nil
}

// movePageToConvertedTeamspace moves the page, with the pages under it, to
// the new teamspace's top as a person's move takes it (applyPageMetadataInApp:
// its lock, the page it leaves, its sharing), under a change ID of the
// request's own; or why it can't go.
func movePageToConvertedTeamspace(
	txApp core.App, authorization pageAuthorization, teamspaceID, requestID, requestHash string,
) (*pageResponse, error) {
	page, actorID := authorization.Page, authorization.Workspace.PrincipalID
	position, err := nextPageSiblingPosition(txApp, authorization.Workspace.WorkspaceID, "")
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte("leafen:teamspace-page-conversion-move:v1\x00" + actorID + "\x00" + requestID))
	input := normalizePageMetadataInput(pageMetadataInput{
		Title: page.GetString("title"), TeamspaceID: &teamspaceID, InTrash: page.GetBool("in_trash"), Position: &position,
		MutationID: "teamspace-conversion-" + hex.EncodeToString(digest[:]), BaseCursor: page.GetInt("cursor"),
	})
	moved, status, err := applyPageMetadataInApp(txApp, actorID, page.Id, input, requestHash)
	if err != nil {
		return nil, err
	}
	if status == pageMetadataApplied {
		return &moved.Page, nil
	}
	switch status {
	case pageMetadataPageMissing:
		return nil, errPageConversionPageMissing
	case pageMetadataPageLocked:
		return nil, pageConversionRefused(http.StatusConflict, "it is locked: unlock it first")
	case pageMetadataReplacementLocked:
		return nil, pageConversionRefused(http.StatusConflict, "its content is being replaced: try again once that is done")
	case pageMetadataParentConflict:
		if refusal := pageParentConflictReason(txApp, actorID, page.Id, input, pageLockEnforced); refusal != nil {
			if refusal.denied {
				return nil, pageConversionRefused(http.StatusForbidden, refusal.reason)
			}
			return nil, pageConversionRefused(http.StatusConflict, refusal.reason)
		}
	}
	return nil, pageConversionRefused(http.StatusConflict, "it changed meanwhile: read it again, then turn it")
}
