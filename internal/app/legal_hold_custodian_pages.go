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
// of a leafen_pages row). Its blocks and kept edits are looked up by the
// workspace, the person and the page, along the indexes that key each by
// them (legal_hold_custodian_page_order_schema.go): one lookup a way, however
// many blocks the page holds or the person made.
func legalHoldCustodianKeepsPageSQL(hold, custodian, page string) string {
	block := func(person string) string {
		return `EXISTS (SELECT 1 FROM {{leafen_blocks}} AS [[custodian_block]]
				INDEXED BY [[idx_leafen_blocks_workspace_` + person + `_page]]
				WHERE [[custodian_block]].[[workspace_id]] = ` + page + `.[[workspace]]
					AND [[custodian_block]].[[` + person + `]] = ` + custodian + `
					AND [[custodian_block]].[[page_id]] = ` + page + `.[[id]])`
	}
	interactions := `SELECT 1 FROM {{leafen_page_interactions}} AS [[custodian_interaction]]
		INDEXED BY [[idx_leafen_page_interactions_member_pages]]
		WHERE [[custodian_interaction]].[[workspace_id]] = ` + page + `.[[workspace]]
			AND [[custodian_interaction]].[[user_id]] = ` + custodian + `
			AND [[custodian_interaction]].[[page_id]] = ` + page + `.[[id]]`
	return `((` + hold + `.[[notion_admin_version]] = 0 AND (
			` + page + `.[[created_by]] = ` + custodian + ` OR ` + page + `.[[last_edited_by]] = ` + custodian + `
			OR ` + block("created_by") + ` OR ` + block("last_edited_by") + `
			OR EXISTS (` + interactions + ` AND ` + legalHoldMadeOrEditedSQL("[[custodian_interaction]]") + `)))
		OR (` + hold + `.[[notion_admin_version]] != 0 AND EXISTS (` + interactions + `
			AND [[custodian_interaction]].[[interaction_type]] IN ('` + pageInteractionCreated + `', '` + pageInteractionEdited + `', '` + pageInteractionViewed + `')
			AND ` + legalHoldInteractionChosenSQL(hold, "[[custodian_interaction]]") + `)))`
}

// legalHoldCustodianKeepsWorkspaceSQL is true, in SQL, when the custodian the
// hold names keeps anything in the workspace (workspace, an SQL value): the
// workspace can't go whole while it does. A comment they wrote is one: on a
// page that isn't theirs it is kept as the page goes (held_comments.go), but
// not as the workspace does. Each kind is read along the index of its
// workspace and the person.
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
			OR ` + by("leafen_blocks", "idx_leafen_blocks_workspace_created_by_page", "workspace_id", "created_by") + `
			OR ` + by("leafen_blocks", "idx_leafen_blocks_workspace_last_edited_by_page", "workspace_id", "last_edited_by") + `
			OR ` + by("leafen_comments", "idx_leafen_comments_workspace_author", "workspace_id", "author_id") + `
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
// SQL value) the person each keeps. Each SELECT reads one way a person
// keeps a page along the index of its workspace, the person (and the kind
// of edit) and the page, so in page order; given after (an SQL value), it
// takes only the pages after it, and given limit as well, only the first
// limit of them, stopping there: a window reads the person's blocks (edits)
// on its own pages, not all they wrote.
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
	// The pages holding blocks a person made or last edited, read whole: one
	// look along the index from each page to the next, so as many looks as
	// pages, not one a block.
	blockPages := func(index, personColumn string) string {
		if after != "" || limit != "" {
			return by("page_id", "leafen_blocks", index, "workspace_id", personColumn)
		}
		next := func(person, page string) string {
			return `(SELECT MIN([[custodian_item]].[[page_id]]) FROM {{leafen_blocks}} AS [[custodian_item]] INDEXED BY [[` + index + `]]
				WHERE [[custodian_item]].[[workspace_id]] = ` + workspace + ` AND [[custodian_item]].[[` + personColumn + `]] = ` + person + page + `)`
		}
		return `SELECT [[id]] FROM (WITH RECURSIVE [[custodian_walk]] ([[person]], [[id]]) AS (
				SELECT ` + custodian + `, ` + next(custodian, "") + ` ` + from + `
				WHERE ` + where + ` AND ` + hold + `.[[notion_admin_version]] = 0
				UNION ALL
				SELECT [[custodian_walk]].[[person]], ` + next("[[custodian_walk]].[[person]]", ` AND [[custodian_item]].[[page_id]] > [[custodian_walk]].[[id]]`) + `
				FROM [[custodian_walk]] WHERE [[custodian_walk]].[[id]] IS NOT NULL
			) SELECT [[id]] FROM [[custodian_walk]] WHERE [[id]] IS NOT NULL)`
	}
	// One SELECT a kind of edit, as the index keeps each kind's pages in
	// their order.
	interactions := func(kind, kept string) string {
		return term(`[[custodian_interaction]].[[page_id]]`, from+`
			CROSS JOIN {{leafen_page_interactions}} AS [[custodian_interaction]]
				INDEXED BY [[idx_leafen_page_interactions_member_pages]]
				ON [[custodian_interaction]].[[workspace_id]] = `+workspace+`
				AND [[custodian_interaction]].[[user_id]] = `+custodian+`
				AND [[custodian_interaction]].[[interaction_type]] = '`+kind+`'
			WHERE `+where+` AND `+kept)
	}
	// A hold made in Leafen keeps what they made or edited; one made
	// through the Admin API what it chose of those and of what they viewed.
	chosen := hold + `.[[notion_admin_version]] != 0 AND ` + legalHoldInteractionChosenSQL(hold, "[[custodian_interaction]]")
	madeOrEdited := `(` + hold + `.[[notion_admin_version]] = 0 OR (` + chosen + `))`
	return []string{
		by("id", "leafen_pages", "idx_leafen_pages_workspace_created_by_id", "workspace", "created_by"),
		by("id", "leafen_pages", "idx_leafen_pages_workspace_last_edited_by_id", "workspace", "last_edited_by"),
		blockPages("idx_leafen_blocks_workspace_created_by_page", "created_by"),
		blockPages("idx_leafen_blocks_workspace_last_edited_by_page", "last_edited_by"),
		interactions(pageInteractionCreated, madeOrEdited),
		interactions(pageInteractionEdited, madeOrEdited),
		interactions(pageInteractionViewed, chosen),
	}
}
