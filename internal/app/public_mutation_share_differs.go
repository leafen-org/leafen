package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A linked page that gives someone a role of its own over the one a page
// above gives that same person says at the top of its share window that its
// sharing differs from its parent's, the parent named as a link that opens
// it in the tab, as Notion's says (seen 2026-11-06 raising an inherited
// person on a child page; 2026-12-03 in Chrome, two tabs at different times:
// under the invite field, above the people, with no mark and no menu, unlike
// an unlinked page's band; a database item's page's names its database,
// opening it whole at a view as its path's name does
// (databaseRowSharePlace); setting the person back to what the page above gives, or
// removing them, takes it away). A person shared the page alone, whom no
// page above shares — nor one reached above only by everyone in the
// workspace — gets none, as there. The one who moved a page where it gives
// them less keeps its full access as a share of its own
// (page_mover_full_access.go), so the page they moved it under, sharing them
// to edit, says it differs too, as Notion's did the same day. A share of a
// person's account and one of an address that is theirs name the same person
// (sameShareholderSQL), so the account share a move keeps against an address
// share above says so too, and the person is listed once.

// sameShareholderSQL is true when the shares bound as first and second name
// the same one: the same principal, or the same person — a person's own
// account and an address proven theirs, which opens to them as their
// account does (pageSharePrincipals).
func sameShareholderSQL(first, second string) string {
	address := func(user, email string) string {
		return `(` + user + `.[[principal_type]]='user' AND ` + email + `.[[principal_type]]='email'
			AND lower(trim(` + email + `.[[principal_id]])) IN (SELECT +[[shareholder_email]].[[email]]
				FROM {{leafen_account_emails}} [[shareholder_email]]
				WHERE [[shareholder_email]].[[user_id]]=` + user + `.[[principal_id]]
					AND ` + provenAccountEmailInSQL("[[shareholder_email]].", email+`.[[workspace_id]]`) + `))`
	}
	return `((` + first + `.[[principal_type]]=` + second + `.[[principal_type]] AND ` +
		first + `.[[principal_id]]=` + second + `.[[principal_id]]) OR ` +
		address(first, second) + ` OR ` + address(second, first) + `)`
}

// A share of a linked page's own that gives someone no more than a page above
// gives the same one is listed under that page, with no row of its own and no
// line saying the page differs, as Notion's share window lists it (seen
// 2026-12-03 in Chrome: a sub-page sharing someone to edit, moved under a
// page sharing them to edit or in full, lists them only under the new page
// above; under one sharing them to view, keeps their row and says it
// differs). The share stays: lowering them on the page above brings its row
// and the line back, as Notion's did, so a move or a share above takes no one
// any access (ownShareCoveredSQL). Lowering or removing them from the group
// unlinks the page as for anyone there (unlinkPageShareInheritance). The
// full-access holder's row and a database rule's share are listed as before.

// ownShareCoveredSQL is true when the page's own share bound as own gives no
// more than a page above, of those bound as the JSON list {:pages}, gives the
// same one — the full-access holder bound as {:ownerId} and a database rule's
// share aside. The same share, not only the same person: a person's account
// shared here under their address above keeps its row, as taking the address
// away from the group above would leave the account's share opening the page.
func ownShareCoveredSQL(own string) string {
	return `(` + own + `.[[rule_id]]='' AND NOT (` + own + `.[[principal_type]]='user' AND ` + own + `.[[principal_id]]={:ownerId})
		AND EXISTS (SELECT 1 FROM {{leafen_page_permissions}} [[covering]]
			WHERE +[[covering]].[[workspace_id]]=` + own + `.[[workspace_id]]
				AND [[covering]].[[page_id]] IN (SELECT [[value]] FROM json_each({:pages}))
				AND [[covering]].[[principal_type]]=` + own + `.[[principal_type]] AND [[covering]].[[principal_id]]=` + own + `.[[principal_id]]
				AND ` + pageShareRankSQL("[[covering]]") + ` >= ` + pageShareRankSQL(own) + `))`
}

// pageShareRankSQL ranks the share bound as share by its role, as
// pageShareRoleRank does.
func pageShareRankSQL(share string) string {
	return `CASE ` + share + `.[[role]] WHEN 'view' THEN 1 WHEN 'comment' THEN 2 WHEN 'edit' THEN 3 WHEN 'full_access' THEN 4 ELSE 0 END`
}

// publicMutationSharesAbove is the pages above a page whose shares its share
// window lists under them, as the JSON list ownShareCoveredSQL reads: none
// above an unlinked one (loadPageAccessAncestorIDs).
func publicMutationSharesAbove(app core.App, workspaceID, pageID string) (string, error) {
	ids, err := loadPageAccessAncestorIDs(app, workspaceID, pageID)
	if err != nil || len(ids) < 2 {
		return "[]", err
	}
	encoded, err := json.Marshal(ids[1:])
	return string(encoded), err
}

// populatePublicMutationShareDiffers says the page's sharing differs from its
// parent's when a share of its own names one a page above shares too, giving
// them more than any page above does.
func populatePublicMutationShareDiffers(
	ctx context.Context, app core.App, state *publicMutationState, ancestors []string,
) error {
	encoded, err := json.Marshal(ancestors)
	if err != nil {
		return err
	}
	var differs bool
	// The page's own shares are few; the shares above are found by page and
	// principal, their workspace read after (+), or SQLite, which keeps no
	// statistics, reads the workspace's every role.
	if err := app.DB().NewQuery(`
		SELECT EXISTS (
			SELECT 1 FROM {{leafen_page_permissions}} [[own]]
			JOIN {{leafen_page_permissions}} [[above]]
				ON +[[above]].[[workspace_id]]=[[own]].[[workspace_id]]
				AND [[above]].[[page_id]] IN (SELECT [[value]] FROM json_each({:pages}))
				AND ` + sameShareholderSQL("[[own]]", "[[above]]") + `
			WHERE +[[own]].[[workspace_id]]={:workspaceId} AND [[own]].[[page_id]]={:pageId}
				AND [[own]].[[principal_type]]!='workspace'
				AND NOT ([[own]].[[principal_type]]='user' AND [[own]].[[principal_id]]={:ownerId})
				AND NOT ` + ownShareCoveredSQL("[[own]]") + `
		)
	`).WithContext(ctx).Bind(dbx.Params{
		"workspaceId": state.WorkspaceID, "pageId": state.PageID, "ownerId": state.AccessOwner.PrincipalID, "pages": string(encoded),
	}).Row(&differs); err != nil || !differs {
		return err
	}
	parentID, parentTitle, parentDatabase, err := publicMutationPageParent(ctx, app, state.WorkspaceID, state.PageID)
	if err != nil || parentID == "" {
		return err
	}
	state.ShareDiffers = &publicMutationShareDiffers{ParentID: parentID, ParentTitle: parentTitle, ParentDatabase: parentDatabase}
	return nil
}

// populatePublicMutationRowShareDiffers says a database item's page differs
// from its database's sharing, naming its database as its group of people
// above does and opening it whole (databaseRowSharePlace) — a wiki's page
// the page above it.
func populatePublicMutationRowShareDiffers(
	ctx context.Context, app core.App, rowPage *core.Record, state *publicMutationState, ancestors []string, database string,
) error {
	if err := populatePublicMutationShareDiffers(ctx, app, state, ancestors); err != nil || state.ShareDiffers == nil {
		return err
	}
	if wiki, err := databaseRowInWiki(app, rowPage); err != nil || wiki {
		return err
	}
	blockID, viewID, err := databaseRowSharePlace(app, rowPage)
	differs := state.ShareDiffers
	differs.ParentTitle, differs.ParentDatabase, differs.ParentBlockID, differs.ParentViewID = database, true, blockID, viewID
	return err
}
