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
// it in the tab — under the invite field, above the people, with no mark
// and no menu, unlike an unlinked page's band; a database item's page's
// names its database, opening it whole at a view as its path's name does
// (databaseRowSharePlace); setting the person back to what the page above
// gives, or removing them, takes it away. A person shared the page alone, whom no
// page above shares — nor one reached above only by everyone in the
// workspace — gets none, as there. The one who moved a page where it gives
// them less keeps its full access as a share of its own
// (page_mover_full_access.go), so the page they moved it under, sharing them
// to edit, says it differs too. A share of a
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

// shareNamingSQL is true when a share of table, bound as share and meeting
// scope (its page, its database, and what else the caller asks of it),
// names whom the share bound as other names, as sameShareholderSQL says —
// each of its three ways looked up by the shares' own indexes: the same
// principal, an account whose proven address other names (the account's
// address read by the address, then the account's share), and an address
// proven to the account other names (the account's addresses, then their
// shares by the shares' address index, emailIndex, each address compared
// without its column's text affinity (+) so the index finds it rather than
// being read through for every address). Asked as one test of
// either way round, the shares were read whole for each share they were
// compared with: a page shared with a thousand addresses under one shared
// with a thousand read a million pairs each time its share window opened.
func shareNamingSQL(table, emailIndex, share, scope, other string) string {
	return `(EXISTS (SELECT 1 FROM ` + table + ` ` + share + `
			WHERE ` + share + `.[[principal_type]]=` + other + `.[[principal_type]] AND ` + share + `.[[principal_id]]=` + other + `.[[principal_id]]
				AND ` + scope + `)
		OR ` + other + `.[[principal_type]]='email' AND EXISTS (SELECT 1 FROM {{leafen_account_emails}} [[named_email]]
			JOIN ` + table + ` ` + share + ` ON ` + share + `.[[principal_type]]='user' AND ` + share + `.[[principal_id]]=[[named_email]].[[user_id]]
			WHERE [[named_email]].[[email]]=lower(trim(` + other + `.[[principal_id]]))
				AND ` + provenAccountEmailInSQL("[[named_email]].", other+`.[[workspace_id]]`) + ` AND ` + scope + `)
		OR ` + other + `.[[principal_type]]='user' AND EXISTS (SELECT 1 FROM {{leafen_account_emails}} [[named_email]]
			JOIN ` + table + ` ` + share + ` INDEXED BY ` + emailIndex + `
				ON ` + share + `.[[principal_type]]='email' AND lower(trim(` + share + `.[[principal_id]]))=+[[named_email]].[[email]]
			WHERE [[named_email]].[[user_id]]=` + other + `.[[principal_id]]
				AND ` + provenAccountEmailInSQL("[[named_email]].", share+`.[[workspace_id]]`) + ` AND ` + scope + `))`
}

// pageShareNamingSQL is shareNamingSQL over the pages' shares.
func pageShareNamingSQL(share, scope, other string) string {
	return shareNamingSQL(`{{leafen_page_permissions}}`, `[[idx_leafen_page_permissions_email_address]]`, share, scope, other)
}

// A share of a linked page's own that gives someone no more than a page above
// gives the same one is listed under that page, with no row of its own and no
// line saying the page differs (a sub-page sharing someone to edit, moved
// under a page sharing them to edit or in full, lists them only under the
// new page above; under one sharing them to view, keeps their row and says
// it differs). The share stays: lowering them on the page above brings its
// row and the line back, so a move or a share above takes no one
// any access (ownShareCoveredSQL). Lowering or removing them from the group
// unlinks the page as for anyone there (unlinkPageShareInheritance). The
// full-access holder's row and a database rule's share are listed as before.

// ownShareCoveredSQL is true when the page's own share bound as own gives no
// more than a share above it — nor lets its readers make pages in it, which
// is of the page alone — (sharesAboveSQL: the pages bound as the JSON
// list {:pages}, and a database item's database) gives the same one — the full-access holder bound as {:ownerId}, a database rule's
// share and one kept for a connection, which no page's window lists as from
// above (inheritedShareFilterSQL), aside. The same share, not only the same person: a person's account
// shared here under their address above keeps its row, as taking the address
// away from the group above would leave the account's share opening the page.
//
// The shares above it, those sharesAboveSQL names, are looked up by page and
// principal, and the database's by principal: read as one list, each of a
// page's own shares read that list again and indexed it afresh (a page with a
// thousand shares under one with a thousand read a million rows each time
// its share window opened).
func ownShareCoveredSQL(own string) string {
	return `(` + own + `.[[rule_id]]='' AND ` + own + `.[[makes_pages]]=0 AND ` + own + `.[[principal_type]]!='integration'
		AND NOT (` + own + `.[[principal_type]]='user' AND ` + own + `.[[principal_id]]={:ownerId})
		AND (` + coveringPageShareSQL(own, pageShareRankSQL(own)) + `
		OR EXISTS (SELECT 1 FROM {{leafen_database_shares}} [[covering_share]] INDEXED BY [[idx_leafen_database_shares_page]]
			WHERE [[covering_share]].[[page_id]]={:aboveDatabasePage} AND [[covering_share]].[[container_id]]={:aboveDatabase}
				AND ` + databaseSharedHereSQL("[[covering_share]]") + ` AND ` + sameShareSQL("[[covering_share]]", own) + `
				AND ` + pageShareRoleRankSQL(databaseShareRoleBelowSQL("[[covering_share]]")) + ` >= ` + pageShareRankSQL(own) + `)))`
}

// coveringPageShareSQL is true when a share of one of the pages bound as the
// JSON list {:pages} gives the same one as the share bound as own a role of
// the rank least, an SQL expression, or a wider one.
func coveringPageShareSQL(own, least string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_page_permissions}} [[covering]]
			WHERE [[covering]].[[page_id]] IN (SELECT [[value]] FROM json_each({:pages})) AND ` + sameShareSQL("[[covering]]", own) + `
				AND ` + pageShareRoleRankSQL(roleGivenBelowSQL("[[covering]].[[role]]", "[[covering]].[[page_id]]")) + ` >= ` + least + `)`
}

// sameShareSQL is true when the shares bound as covering and own are given to
// the same principal in one workspace.
func sameShareSQL(covering, own string) string {
	return `+` + covering + `.[[workspace_id]]=` + own + `.[[workspace_id]]
				AND ` + covering + `.[[principal_type]]=` + own + `.[[principal_type]] AND ` + covering + `.[[principal_id]]=` + own + `.[[principal_id]]`
}

// pageShareRankSQL ranks the share bound as share by its role, as
// pageShareRoleRank does.
func pageShareRankSQL(share string) string {
	return pageShareRoleRankSQL(share + `.[[role]]`)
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
// parent's when a share of its own names one a share above shares too (a
// database item's database's among them), giving them more than any share
// above does.
func populatePublicMutationShareDiffers(
	ctx context.Context, app core.App, readerID string, state *publicMutationState, ancestors []string, database databaseAbove,
) error {
	if ctx.Value(shareDiffersUnread{}) != nil {
		return nil
	}
	encoded, err := json.Marshal(ancestors)
	if err != nil {
		return err
	}
	var differs bool
	// Each of the page's own shares asks for the shares above naming its one
	// by page and principal (pageShareNamingSQL), their workspace read after
	// (+), or SQLite, which keeps no statistics, reads the workspace's every
	// role; a database item's database's by its database and principal.
	if err := app.DB().NewQuery(`
		SELECT EXISTS (
			SELECT 1 FROM {{leafen_page_permissions}} [[own]]
			WHERE +[[own]].[[workspace_id]]={:workspaceId} AND [[own]].[[page_id]]={:pageId}
				AND [[own]].[[principal_type]] NOT IN ('workspace','integration')
				AND NOT ([[own]].[[principal_type]]='user' AND [[own]].[[principal_id]]={:ownerId})
				AND NOT ` + ownShareCoveredSQL("[[own]]") + `
				AND (` + pageShareNamingSQL("[[above]]",
		"[[above]].[[page_id]] IN (SELECT [[value]] FROM json_each({:pages})) AND +[[above]].[[workspace_id]]=[[own]].[[workspace_id]]", "[[own]]") + `
					OR ` + shareNamingSQL("{{leafen_database_shares}}", "[[idx_leafen_database_shares_email]]", "[[above]]",
		"[[above]].[[page_id]]={:aboveDatabasePage} AND [[above]].[[container_id]]={:aboveDatabase} AND +[[above]].[[workspace_id]]=[[own]].[[workspace_id]] AND "+
			databaseSharedHereSQL("[[above]]"), "[[own]]") + `)
		)
	`).WithContext(ctx).Bind(database.bind(dbx.Params{
		"workspaceId": state.WorkspaceID, "pageId": state.PageID, "ownerId": state.AccessOwner.PrincipalID, "pages": string(encoded),
	})).Row(&differs); err != nil || !differs {
		return err
	}
	parentID, parentTitle, parentDatabase, err := publicMutationPageParent(ctx, app, readerID, state.WorkspaceID, state.PageID)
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
	ctx context.Context, app core.App, readerID string, rowPage *core.Record, state *publicMutationState, ancestors []string, database string,
) error {
	above, err := loadDatabaseAbove(app, rowPage)
	if err != nil {
		return err
	}
	if err := populatePublicMutationShareDiffers(ctx, app, readerID, state, ancestors, above); err != nil || state.ShareDiffers == nil {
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

// shareDiffersUnread marks a read of a page's sharing that has no line saying
// the page differs from its parent's (withoutShareDiffers).
type shareDiffersUnread struct{}

// withoutShareDiffers is a read of a page's sharing for another window, a
// database's in it, that shows no line saying the page differs from its
// parent's: the check compares each of the page's own shares with the ones
// above it, the longest part of the read on a page shared with many.
func withoutShareDiffers(ctx context.Context) context.Context {
	return context.WithValue(ctx, shareDiffersUnread{}, true)
}
