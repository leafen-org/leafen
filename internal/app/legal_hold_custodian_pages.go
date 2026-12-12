package app

import "strings"

// A legal hold on a person, a custodian, keeps what is theirs, and every
// check before a permanent deletion judges that one way. A hold made in
// Leafen keeps each page the person made or edited: the page or a block on
// it made or last edited by them, or a page they made or edited earlier, as
// its kept edits say — someone else's later edit, moving it to the trash
// among them, takes nothing away. One made through the Notion-compatible
// Admin API keeps the pages they made, edited or viewed — those it chose —
// within its dates. A page's owner is no custodian of it: that is the
// workspace's owner on every page, so judged by it a hold on a member kept
// none of the pages they made, and one on the workspace's owner kept every
// page (2026-12-10).

// legalHoldCustodianKeepsPageSQL is true, in SQL, when the custodian
// (custodian, an SQL value) the hold (hold, the alias of a
// leafen_organization_legal_holds row) names keeps the page (page, the alias
// of a leafen_pages row). The page's blocks are read along the index of its
// own body, by its owner and its ID, and its kept edits along the page's.
func legalHoldCustodianKeepsPageSQL(hold, custodian, page string) string {
	interactions := `SELECT 1 FROM {{leafen_page_interactions}} AS [[custodian_interaction]]
		INDEXED BY [[idx_leafen_page_interactions_page_window]]
		WHERE [[custodian_interaction]].[[workspace_id]] = ` + page + `.[[workspace]]
			AND [[custodian_interaction]].[[page_id]] = ` + page + `.[[id]]
			AND [[custodian_interaction]].[[user_id]] = ` + custodian
	return `((` + hold + `.[[notion_admin_version]] = 0 AND (
			` + page + `.[[created_by]] = ` + custodian + ` OR ` + page + `.[[last_edited_by]] = ` + custodian + `
			OR EXISTS (
				SELECT 1 FROM {{leafen_blocks}} AS [[custodian_block]] INDEXED BY [[idx_leafen_blocks_page_order]]
				WHERE [[custodian_block]].[[owner]] = ` + page + `.[[owner]] AND [[custodian_block]].[[page_id]] = ` + page + `.[[id]]
					AND ([[custodian_block]].[[created_by]] = ` + custodian + ` OR [[custodian_block]].[[last_edited_by]] = ` + custodian + `))
			OR EXISTS (` + interactions + ` AND ` + legalHoldMadeOrEditedSQL("[[custodian_interaction]]") + `)))
		OR (` + hold + `.[[notion_admin_version]] != 0 AND EXISTS (` + interactions + `
			AND ` + legalHoldInteractionChosenSQL(hold, "[[custodian_interaction]]") + `)))`
}

// legalHoldCustodianKeepsWorkspaceSQL is true, in SQL, when the custodian the
// hold names keeps anything in the workspace (workspace, an SQL value): the
// workspace can't go whole while it does. Each kind is read along the index
// of its workspace and the person.
func legalHoldCustodianKeepsWorkspaceSQL(hold, custodian, workspace string) string {
	by := func(table, index, workspaceColumn, personColumn string) string {
		return `EXISTS (SELECT 1 FROM {{` + table + `}} AS [[custodian_item]] INDEXED BY [[` + index + `]]
			WHERE [[custodian_item]].[[` + workspaceColumn + `]] = ` + workspace + `
				AND [[custodian_item]].[[` + personColumn + `]] = ` + custodian + `)`
	}
	interactions := `SELECT 1 FROM {{leafen_page_interactions}} AS [[custodian_interaction]]
		INDEXED BY [[idx_leafen_page_interactions_member_window]]
		WHERE [[custodian_interaction]].[[workspace_id]] = ` + workspace + `
			AND [[custodian_interaction]].[[user_id]] = ` + custodian
	return `((` + hold + `.[[notion_admin_version]] = 0 AND (
			` + by("leafen_pages", "idx_leafen_pages_workspace_created_by_id", "workspace", "created_by") + `
			OR ` + by("leafen_pages", "idx_leafen_pages_workspace_last_edited_by_id", "workspace", "last_edited_by") + `
			OR ` + by("leafen_blocks", "idx_leafen_blocks_workspace_created_by_id", "workspace_id", "created_by") + `
			OR ` + by("leafen_blocks", "idx_leafen_blocks_workspace_last_edited_by_id", "workspace_id", "last_edited_by") + `
			OR EXISTS (` + interactions + ` AND ` + legalHoldMadeOrEditedSQL("[[custodian_interaction]]") + `)))
		OR (` + hold + `.[[notion_admin_version]] != 0 AND EXISTS (` + interactions + `
			AND ` + legalHoldInteractionChosenSQL(hold, "[[custodian_interaction]]") + `)))`
}

// legalHoldMadeOrEditedSQL is true of a page interaction (interaction, the
// alias of a leafen_page_interactions row) that made or edited the page.
func legalHoldMadeOrEditedSQL(interaction string) string {
	return interaction + `.[[interaction_type]] IN ('` + pageInteractionCreated + `', '` + pageInteractionEdited + `')`
}

// legalHoldInteractionChosenSQL is true of a page interaction a hold made
// through the Admin API chose: of the kinds it named, within its dates.
func legalHoldInteractionChosenSQL(hold, interaction string) string {
	kind := func(name, bit string) string {
		return `(` + interaction + `.[[interaction_type]] = '` + name + `' AND (` + hold + `.[[notion_admin_interaction_mask]] & ` + bit + `) != 0)`
	}
	return interaction + `.[[occurred_at]] >= CAST(` + hold + `.[[notion_admin_start_date]] * 1000 AS INTEGER)
		AND (` + hold + `.[[notion_admin_end_date]] IS NULL
			OR ` + interaction + `.[[occurred_at]] <= CAST(` + hold + `.[[notion_admin_end_date]] * 1000 AS INTEGER))
		AND (` + kind(pageInteractionCreated, "1") + ` OR ` + kind(pageInteractionEdited, "2") + ` OR ` + kind(pageInteractionViewed, "4") + `)`
}

// legalHoldCustodianPagesSQL is, as a compound SELECT of page IDs, the pages
// in the workspace (workspace, an SQL value) the active custodian holds of
// its organization keep, by the same rule as legalHoldCustodianKeepsPageSQL,
// for a read that starts from what the holds keep rather than asks of each
// page.
func legalHoldCustodianPagesSQL(workspace string) string {
	holds := `FROM {{leafen_workspaces}} AS [[custodian_workspace]]
		JOIN {{leafen_organization_legal_hold_scopes}} AS [[custodian_scope]]
			ON [[custodian_scope]].[[organization_id]] = [[custodian_workspace]].[[organization]]
			AND [[custodian_scope]].[[kind]] = 'custodian'
		JOIN {{leafen_organization_legal_holds}} AS [[custodian_hold]]
			ON [[custodian_hold]].[[id]] = [[custodian_scope]].[[hold_id]]
			AND [[custodian_hold]].[[organization_id]] = [[custodian_scope]].[[organization_id]]`
	active := `[[custodian_workspace]].[[id]] = ` + workspace + ` AND [[custodian_hold]].[[status]] = 'active'`
	return strings.Join(legalHoldCustodianPageTermsSQL(holds, active, "[[custodian_hold]]", "[[custodian_scope]].[[target_id]]", workspace, "", ""), "\n\t\tUNION ")
}

// legalHoldCustodianPageTermsSQL is the pages in the workspace (workspace,
// an SQL value) holds keep of their custodians, by the same rule as
// legalHoldCustodianKeepsPageSQL, as SELECTs of page IDs (their column id)
// to join with UNION: the deletions' reads, the Admin API's list of a
// hold's pages and its export all read this one set. The holds are what
// from (a FROM clause) gives where where (an SQL condition) is true, hold
// the alias of their leafen_organization_legal_holds row and custodian (an
// SQL value) the person each keeps. Each SELECT is read along the index of
// its workspace and the person; given after (an SQL value), it takes only
// the pages after it, and given limit as well, only the first limit of them
// in page order — along its index where the index keeps that order (the
// pages the person made or last edited), else sorting the person's own.
func legalHoldCustodianPageTermsSQL(from, where, hold, custodian, workspace, after, limit string) []string {
	term := func(column, body string) string {
		if after != "" {
			body += ` AND ` + column + ` > ` + after
		}
		if after == "" || limit == "" {
			return `SELECT ` + column + ` AS [[id]] ` + body
		}
		return `SELECT [[id]] FROM (SELECT DISTINCT ` + column + ` AS [[id]] ` + body + `
			ORDER BY ` + column + ` LIMIT ` + limit + `)`
	}
	by := func(column, table, index, workspaceColumn, personColumn string) string {
		return term(`[[custodian_item]].[[`+column+`]]`, from+`
			CROSS JOIN {{`+table+`}} AS [[custodian_item]] INDEXED BY [[`+index+`]]
				ON [[custodian_item]].[[`+workspaceColumn+`]] = `+workspace+`
				AND [[custodian_item]].[[`+personColumn+`]] = `+custodian+`
			WHERE `+where+` AND `+hold+`.[[notion_admin_version]] = 0`)
	}
	interactions := func(kept string) string {
		return term(`[[custodian_interaction]].[[page_id]]`, from+`
			CROSS JOIN {{leafen_page_interactions}} AS [[custodian_interaction]]
				INDEXED BY [[idx_leafen_page_interactions_member_window]]
				ON [[custodian_interaction]].[[workspace_id]] = `+workspace+`
				AND [[custodian_interaction]].[[user_id]] = `+custodian+`
			WHERE `+where+` AND `+kept)
	}
	return []string{
		by("id", "leafen_pages", "idx_leafen_pages_workspace_created_by_id", "workspace", "created_by"),
		by("id", "leafen_pages", "idx_leafen_pages_workspace_last_edited_by_id", "workspace", "last_edited_by"),
		by("page_id", "leafen_blocks", "idx_leafen_blocks_workspace_created_by_id", "workspace_id", "created_by"),
		by("page_id", "leafen_blocks", "idx_leafen_blocks_workspace_last_edited_by_id", "workspace_id", "last_edited_by"),
		interactions(hold + `.[[notion_admin_version]] = 0 AND ` + legalHoldMadeOrEditedSQL("[[custodian_interaction]]")),
		interactions(hold + `.[[notion_admin_version]] != 0 AND ` + legalHoldInteractionChosenSQL(hold, "[[custodian_interaction]]")),
	}
}
