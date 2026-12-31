package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// deletedPagesCustodianPagesWalkedUp is how many pages the custodians of the
// active holds may keep in the workspace for the 30 days' list to walk up
// from them; past it, it walks down each line's tree as before.
const deletedPagesCustodianPagesWalkedUp = 5000

// markDeletedPagesKeptBelow marks the lines of the 30 days' list whose page
// or database item a hold keeps a page under, for the line to say a legal
// hold keeps it and offer no deletion now, as one it keeps itself. What a
// line takes is its page's tree as a permanent deletion finds it
// (pageTreeKeptByLegalHold): its sub-pages by their parent and the database
// pages on it by the page holding their database, at every depth. The read
// goes the other way, up from the pages the active holds name in the
// workspace — each page held by itself, each kept since it was moved
// (legal_hold_moved_pages.go) and each page a custodian keeps
// (legal_hold_custodian_pages.go) — along
// those same steps to the lines above them, so opening the list reads about
// as much as the holds name: walked down from each line, a line holding a
// 50,000-row database read all of its pages at every opening (2026-12-03,
// 1.7 s on NAS-class hardware). A hold of the whole organization or the
// workspace keeps every page, each line's own among them. Custodians keeping
// more pages than deletedPagesCustodianPagesWalkedUp leave the lines the
// walk up didn't mark to the walk down each line's tree.
func markDeletedPagesKeptBelow(app core.App, workspaceID string, lines []storedDeletedPageLine) error {
	if active, err := workspaceLegalHoldActive(app, workspaceID); err != nil || !active {
		return err
	}
	if err := markDeletedDatabaseLinesKept(app, workspaceID, lines); err != nil {
		return err
	}
	asked := []string{}
	for _, line := range lines {
		if deletedPageLineMayBeKeptBelow(line) {
			asked = append(asked, line.PageID)
		}
	}
	if len(asked) == 0 {
		return nil
	}
	custodians, custodianPageIDs, walkUp, err := deletedPagesCustodiansWalkedUp(app, workspaceID)
	if err != nil {
		return err
	}
	encodedLines, err := json.Marshal(asked)
	if err != nil {
		return err
	}
	// The custodians' pages, read once, as one more place to walk up from,
	// while they are few enough.
	custodianPages := ""
	encodedCustodianPages := "[]"
	if walkUp && len(custodianPageIDs) > 0 {
		encoded, err := json.Marshal(custodianPageIDs)
		if err != nil {
			return err
		}
		encodedCustodianPages = string(encoded)
		custodianPages = `
			UNION
			SELECT [[custodian_page]].[[value]] FROM json_each({:custodianPages}) AS [[custodian_page]]`
	}
	active := `[[hold_workspace]].[[id]] = {:workspaceId} AND [[hold]].[[status]] = 'active'`
	kept := []string{}
	// Each step up looks the page or the database page up by its ID (+ keeps
	// the workspace out of the lookup), as each step down looks the pages up
	// by the page above them.
	if err := app.DB().NewQuery(`
		WITH RECURSIVE [[held]] ([[id]]) AS (
			SELECT [[line]].[[value]] FROM json_each({:lines}) AS [[line]]
			WHERE EXISTS (SELECT 1 ` + deletedPagesHoldScopesSQL("all", ` AND [[hold_scope]].[[target_id]] = ''`) + ` WHERE ` + active + `)
				OR EXISTS (SELECT 1 ` + deletedPagesHoldScopesSQL("workspace", ` AND [[hold_scope]].[[target_id]] = {:workspaceId}`) + ` WHERE ` + active + `)
			UNION
			SELECT [[page]].[[id]] ` + deletedPagesHoldScopesSQL("page", "") + `
			CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[hold_scope]].[[target_id]]
			WHERE ` + active + `
			UNION
			SELECT [[moved_page]].[[page_id]] FROM ` + legalHoldMovedPagesSQL() + `
			` + custodianPages + `
			UNION
			SELECT [[up]].[[parent_id]] FROM [[held]]
			CROSS JOIN {{leafen_pages}} AS [[up]] ON [[up]].[[id]] = [[held]].[[id]]
				AND +[[up]].[[workspace]] = {:workspaceId}
			WHERE [[up]].[[parent_id]] != ''
			UNION
			SELECT [[row]].[[page_id]] FROM [[held]]
			CROSS JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[held]].[[id]]
				AND +[[row]].[[workspace_id]] = {:workspaceId}
		)
		SELECT [[id]] FROM [[held]] WHERE [[id]] IN (SELECT [[value]] FROM json_each({:lines}))
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "lines": string(encodedLines), "custodianPages": encodedCustodianPages,
	}).Column(&kept); err != nil {
		return err
	}
	held := make(map[string]bool, len(kept))
	for _, id := range kept {
		held[id] = true
	}
	for index, line := range lines {
		if !deletedPageLineMayBeKeptBelow(line) {
			continue
		}
		if !held[line.PageID] && len(custodians) > 0 && !walkUp {
			target, err := pageTreeKeptByLegalHold(app, workspaceID, line.PageID)
			if err != nil {
				return err
			}
			held[line.PageID] = len(target.PageIDs) > 0
		}
		lines[index].LegalHold = held[line.PageID]
	}
	return nil
}

// markDeletedDatabaseLinesKept marks a template's and a database's line, judged
// by the page holding its database, that a hold keeps by the template itself
// or by something in it, as their deletion now is refused.
func markDeletedDatabaseLinesKept(app core.App, workspaceID string, lines []storedDeletedPageLine) error {
	for index, line := range lines {
		switch {
		case line.LegalHold:
		case line.Kind == deletedPageKindTemplate:
			target, err := pageTreeKeptByLegalHold(app, workspaceID, line.PageID)
			if err != nil {
				return err
			}
			lines[index].LegalHold = len(target.PageIDs) > 0
		case line.Kind == deletedPageKindDatabase:
			database, err := loadHeldDatabase(app, line.PageID)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if lines[index].LegalHold, err = legalHoldKeepsTrashedDatabase(app, workspaceID, database.PageID, database.Sources); err != nil {
				return err
			}
		}
	}
	return nil
}

// deletedPageLineMayBeKeptBelow is whether a hold on a page under the line
// is still to be asked: a page's or a database item's not kept itself.
func deletedPageLineMayBeKeptBelow(line storedDeletedPageLine) bool {
	return !line.LegalHold && (line.Kind == deletedPageKindPage || line.Kind == deletedPageKindRow)
}

// deletedPagesHoldScopesSQL reads the workspace organization's hold scopes
// of the kind, joined to their holds, as hold_scope and hold.
func deletedPagesHoldScopesSQL(kind, target string) string {
	return `FROM {{leafen_workspaces}} AS [[hold_workspace]]
		JOIN {{leafen_organization_legal_hold_scopes}} AS [[hold_scope]]
			ON [[hold_scope]].[[organization_id]] = [[hold_workspace]].[[organization]]
			AND [[hold_scope]].[[kind]] = '` + kind + `'` + target + `
		JOIN {{leafen_organization_legal_holds}} AS [[hold]]
			ON [[hold]].[[id]] = [[hold_scope]].[[hold_id]]
			AND [[hold]].[[organization_id]] = [[hold_scope]].[[organization_id]]`
}

// deletedPagesCustodiansWalkedUp names the custodians of the workspace's
// active holds and the pages they keep there, read once, and whether those
// are few enough to walk up from.
func deletedPagesCustodiansWalkedUp(app core.App, workspaceID string) ([]string, []string, bool, error) {
	custodians := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[hold_scope]].[[target_id]] ` + deletedPagesHoldScopesSQL("custodian", "") + `
		WHERE [[hold_workspace]].[[id]] = {:workspaceId} AND [[hold]].[[status]] = 'active'
	`).Bind(dbx.Params{"workspaceId": workspaceID}).Column(&custodians); err != nil || len(custodians) == 0 {
		return custodians, nil, true, err
	}
	pages := []string{}
	err := app.DB().NewQuery(`
		SELECT [[id]] FROM (` + legalHoldCustodianPagesSQL("{:workspaceId}") + `) LIMIT {:most}
	`).Bind(dbx.Params{"workspaceId": workspaceID, "most": deletedPagesCustodianPagesWalkedUp + 1}).Column(&pages)
	return custodians, pages, len(pages) <= deletedPagesCustodianPagesWalkedUp, err
}
