package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's page shared with a person on its own — a row of a database
// they can't open, as a guest given one project of a client's projects —
// heads their sidebar's Shared section and the library's shared pages, as
// Notion's lists every page shared with a guest. The page list doesn't
// carry a database's page, which opens as its row's page (web
// lib/pageDrawnAsRow.ts): sharedPageIds names it besides the list's pages,
// and the screen reads what its line shows as it reads a favorite database
// page's (web SidebarFavoriteRowPage). One whose database the person opens
// is there, not here; one shared with the whole workspace is left to search,
// as the section leaves such pages (workspaceWidePageIDs). A wiki's page is
// in the list already, a template is no page shared.
//
// A page a database's page-level rule gives the person — the row naming them
// in its Reviewer property, say — and nothing else is left to search and to
// links too: Notion's sidebar listed no such row for the member a rule named,
// while the row opened for them with no database above it, and the database
// itself said they had no access and offered to ask for it, as Leafen's does
// (seen 2026-12-02 in Chrome in a Business workspace: the sidebar in the
// member's own tabs at two times; the database opened from a link in a page
// shared with them, and by its address, where Notion went to the owner's
// account). A share given by hand — to them, a group of
// theirs or their email — or a web link they came in through still lists it
// (databaseRuleShareOnlySQL).
//
// Every such page is listed, however many: what leaves one out is decided
// before anything is counted, so a page left out takes no place of one kept
// (a cut of the first 200 made before the pages whose database the person
// opens were left out once hid every page after them).

// sharedDatabasePageIDs are the database pages shared with a person on
// their own, the first made first; with ids, only those among them.
func sharedDatabasePageIDs(app core.App, principalID string, ids []string) ([]string, error) {
	params := bootstrapSharedParams(dbx.Params{"principalId": principalID})
	within := "1"
	if ids != nil {
		if len(ids) == 0 {
			return nil, nil
		}
		encoded, err := json.Marshal(ids)
		if err != nil {
			return nil, err
		}
		params["ids"], within = string(encoded), `[[row_page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`
	}
	candidates := []struct {
		ID        string `db:"id"`
		Source    string `db:"data_source_id"`
		Workspace string `db:"workspace"`
	}{}
	if err := app.DB().NewQuery(`
		WITH` + bootstrapShareRootsSQL + `
		SELECT [[row_page]].[[id]], [[row_page]].[[data_source_id]], [[row_page]].[[workspace]]
		FROM [[shared_roots]]
		CROSS JOIN {{leafen_pages}} [[row_page]]
		CROSS JOIN {{leafen_workspaces}} [[workspace]]
		WHERE [[row_page]].[[id]] = [[shared_roots]].[[id]] AND (` + within + `)
			AND [[row_page]].[[data_source_id]] != '' AND NOT [[row_page]].[[` + databaseTemplatePageField + `]]
			AND [[row_page]].[[in_trash]] = FALSE AND [[row_page]].[[archived_at]] = ''
			AND [[row_page]].[[deletion_job_id]] = '' AND [[row_page]].[[notion_import_staging]] = FALSE
			AND [[workspace]].[[id]] = [[row_page]].[[workspace]] AND [[row_page]].[[owner]] = [[workspace]].[[owner]]
			AND ` + pageNotHeldForDeletionSQL("[[row_page]]", "[[row_page]].[[workspace]]") + `
			AND NOT EXISTS (SELECT 1 FROM {{leafen_data_sources}} [[shared_wiki]]
				WHERE [[shared_wiki]].[[id]] = [[row_page]].[[data_source_id]] AND [[shared_wiki]].[[wiki]] = 1)
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_row_trash}} [[shared_row_trash]]
				WHERE [[shared_row_trash]].[[row_id]] = [[row_page]].[[id]])
			AND NOT ` + workspaceWideOnlySQL("[[row_page]].[[id]]") + `
			AND NOT ` + databaseRuleShareOnlySQL("[[row_page]].[[id]]") + `
		ORDER BY [[row_page]].[[created]], [[row_page]].[[id]]
	`).Bind(params).All(&candidates); err != nil {
		return nil, err
	}
	// One read scope for them all: a database's page is read once, however
	// many of its pages are shared, and the pages of databases the person
	// doesn't open are judged together (owner_listed_pages.go) — what judging
	// each asks is read for a batch of them at once.
	app = withAccessMemo(app)
	opens := map[[2]string]bool{}
	asked := []string{}
	for _, candidate := range candidates {
		database := [2]string{candidate.Source, candidate.Workspace}
		open, known := opens[database]
		if !known {
			var err error
			if open, err = sharedDatabaseOpens(app, principalID, candidate.ID); err != nil {
				return nil, err
			}
			opens[database] = open
		}
		if !open {
			asked = append(asked, candidate.ID)
		}
	}
	shared := []string{}
	for start := 0; start < len(asked); start += listedPagesJudgedTogether {
		batch := asked[start:min(start+listedPagesJudgedTogether, len(asked))]
		if _, err := primeListedPages(app, principalID, batch); err != nil {
			return nil, err
		}
		for _, id := range batch {
			reads, err := sharedDatabasePageReads(app, principalID, id)
			if err != nil {
				return nil, err
			}
			if reads {
				shared = append(shared, id)
			}
		}
	}
	return shared, nil
}

// sharedDatabaseOpens is whether the person reads the page holding the
// database of a page shared with them, where they open it as its row; a
// database's pages share it (a wiki's, which have their own places above
// them, aren't asked).
func sharedDatabaseOpens(app core.App, principalID, pageID string) (bool, error) {
	page, err := findRecordRemembered(app, pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	containerID, err := databaseRowPageAbove(app, page)
	if isPermissionDenied(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = pageAccessDespiteHold(authorizePageAccessRole(app, principalID, containerID, pageAccessRoleView))
	if isPermissionDenied(err) {
		return false, nil
	}
	return err == nil, err
}

// sharedDatabasePageReads is whether the person reads a database page shared
// with them, a page held a while for an operation as theirs too.
func sharedDatabasePageReads(app core.App, principalID, pageID string) (bool, error) {
	_, err := pageAccessDespiteHold(authorizePageAccessRole(app, principalID, pageID, pageAccessRoleView))
	if isPermissionDenied(err) {
		return false, nil
	}
	return err == nil, err
}

// databaseRuleOnlyPageIDs are, of a window of the pages the shared walk
// reaches, those only a database's page-level rule gives the person
// (databaseRuleShareOnlySQL) — a wiki's pages, which the walk carries, as
// the rows of other databases aren't.
func databaseRuleOnlyPageIDs(app core.App, principalID string, rows []storedBootstrapPage) (map[string]bool, error) {
	ruled := map[string]bool{}
	if len(rows) == 0 {
		return ruled, nil
	}
	ids := make([]string, len(rows))
	for index, row := range rows {
		ids[index] = row.ID
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	found := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[listed]].[[value]] FROM json_each({:ids}) [[listed]]
		WHERE ` + databaseRuleShareOnlySQL("[[listed]].[[value]]") + `
	`).Bind(dbx.Params{"ids": string(encoded), "principalId": principalID}).Column(&found); err != nil {
		return nil, err
	}
	for _, id := range found {
		ruled[id] = true
	}
	return ruled, nil
}

// databaseRuleShareOnlySQL says a page (an ID expression) reaches the person
// {:principalId} only by a database's page-level rule: the share in their
// name is a rule's (one person has one share of a page, a hand-given one
// taking a rule's place, database_page_rules.go), and no share given to a
// group of theirs or their verified email, nor a web link of it they came in
// through, reaches them.
func databaseRuleShareOnlySQL(pageID string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_page_permissions}} [[ruled]]
				WHERE [[ruled]].[[page_id]] = ` + pageID + ` AND [[ruled]].[[principal_type]] = 'user'
					AND [[ruled]].[[principal_id]] = {:principalId} AND [[ruled]].[[rule_id]] != '')
			AND NOT EXISTS (SELECT 1 FROM {{leafen_page_permissions}} [[by_hand]]
				WHERE [[by_hand]].[[page_id]] = ` + pageID + ` AND (
					([[by_hand]].[[principal_type]] = 'email' AND ` + accountShareEmailSQL("[[by_hand]]", "principalId") + `)
					OR ([[by_hand]].[[principal_type]] = 'group' AND [[by_hand]].[[principal_id]] IN (
						SELECT [[hand_group]].[[group_id]] FROM {{leafen_workspace_permission_group_members}} [[hand_group]]
						WHERE [[hand_group]].[[user_id]] = {:principalId}))))
			AND NOT EXISTS (SELECT 1 FROM {{leafen_page_link_visitors}} [[ruled_visitor]]
				JOIN {{leafen_public_share_links}} [[ruled_link]] ON [[ruled_link]].[[id]] = [[ruled_visitor]].[[link_id]]
					AND [[ruled_link]].[[root_page_id]] = ` + pageID + ` AND [[ruled_link]].[[web_enabled]] = 1
					AND ([[ruled_link]].[[expires_at]] = '' OR [[ruled_link]].[[expires_at]] > strftime('%Y-%m-%dT%H:%M:%fZ','now'))
				WHERE [[ruled_visitor]].[[user_id]] = {:principalId}))`
}
