package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// This keeps which pages left what an active legal hold keeps them by: the
// workspace or the page it is set on, or the organization whose hold it is
// (legal_hold_moved_pages.go). A page may leave by any of a dozen ways — put
// under another page, made a database's item, taken with the database it is
// in, moved to another workspace —, so the data file notes it itself, as the
// page, its item or its database changes place, and no way is left out.
//
// Whether something above a page is held is a walk up, which SQLite takes in
// a view and not in a trigger. So the page is written down as it leaves, with
// where it was and where it is now (leafen_legal_hold_leaving), the view says
// what keeps it there and here, what keeps it there alone is kept, and what
// was written down is gone again before the statement ends. Without a hold in
// force nothing is asked beyond that there is none.

const nativeLegalHoldMovedPagesChecksum = "d94eedb7f9f00e4d1fb949eb3879b216ee36dc6842d1ea9a402c8b186aa58e74"

const (
	legalHoldMovedPagesTable = "leafen_organization_legal_hold_moved_pages"
	legalHoldLeavingTable    = "leafen_legal_hold_leaving"
	legalHoldLeavingView     = "leafen_legal_hold_leaving_kept"
)

// legalHoldMovedPagesTriggers are what notes a page leaving.
var legalHoldMovedPagesTriggers = []string{
	"leafen_legal_hold_moved_page", "leafen_legal_hold_moved_database", "leafen_legal_hold_moved_sub_item",
	"leafen_legal_hold_moved_sub_item_gone", "leafen_legal_hold_moved_wiki",
}

const legalHoldInForceSQL = `EXISTS (SELECT 1 FROM {{leafen_organization_legal_holds}} WHERE [[status]] = 'active')`

func ensureNativeLegalHoldMovedPagesSchema(app core.App) error {
	statements := []string{
		`CREATE TABLE {{` + legalHoldMovedPagesTable + `}} (
			[[page_id]] TEXT NOT NULL,
			[[hold_id]] TEXT NOT NULL,
			[[kind]] TEXT NOT NULL,
			[[target_id]] TEXT NOT NULL,
			[[moved_at]] INTEGER NOT NULL CHECK ([[moved_at]] > 0),
			PRIMARY KEY ([[page_id]], [[hold_id]], [[kind]], [[target_id]]),
			FOREIGN KEY ([[page_id]]) REFERENCES {{leafen_pages}} ([[id]]) ON DELETE CASCADE,
			FOREIGN KEY ([[hold_id]], [[kind]], [[target_id]])
				REFERENCES {{leafen_organization_legal_hold_scopes}} ([[hold_id]], [[kind]], [[target_id]]) ON DELETE CASCADE
		)`,
		`CREATE INDEX [[idx_leafen_legal_hold_moved_pages_scope]]
			ON {{` + legalHoldMovedPagesTable + `}} ([[hold_id]], [[kind]], [[target_id]], [[page_id]])`,
		`CREATE TABLE {{` + legalHoldLeavingTable + `}} (
			[[id]] TEXT NOT NULL,
			[[here]] INTEGER NOT NULL CHECK ([[here]] IN (0, 1)),
			[[above]] TEXT NOT NULL,
			[[in_workspace]] TEXT NOT NULL,
			[[in_organization]] TEXT NOT NULL,
			[[crossed]] INTEGER NOT NULL CHECK ([[crossed]] IN (0, 1))
		)`,
	}
	statements = append(statements, legalHoldLeavingStatements()...)
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	if err := trackInstanceProductExportSourceRevisions(app, legalHoldMovedPagesTable); err != nil {
		return err
	}
	return validateNativeLegalHoldMovedPagesSchema(app)
}

// legalHoldLeavingParentSQL is the page a page stands below, as migration 1080
// wrote it in the view and the triggers: a rule reads later may take of a
// page's place (pageAncestryParentSQL) is not theirs, for they keep where the
// page's own rows have it.
func legalHoldLeavingParentSQL(alias string) string {
	return `(CASE WHEN ` + alias + `.[[data_source_id]] = '' THEN ` + alias + `.[[parent_id]]
		ELSE COALESCE((SELECT CASE WHEN [[ancestry_source]].[[wiki]] = 1
				AND COALESCE([[ancestry_row]].[[subitem_parent_id]], '') != ''
				THEN [[ancestry_row]].[[subitem_parent_id]] ELSE [[ancestry_source]].[[page_id]] END
			FROM {{leafen_data_sources}} AS [[ancestry_source]]
			LEFT JOIN {{leafen_database_rows}} AS [[ancestry_row]] ON [[ancestry_row]].[[id]] = ` + alias + `.[[id]]
			WHERE [[ancestry_source]].[[id]] = ` + alias + `.[[data_source_id]]), '') END)`
}

// legalHoldLeavingStatements make the view and the triggers.
func legalHoldLeavingStatements() []string {
	hold := func(alias string) string {
		return `CROSS JOIN {{leafen_organization_legal_holds}} AS [[hold]] ON [[hold]].[[id]] = ` + alias + `.[[hold_id]] AND [[hold]].[[status]] = 'active'`
	}
	// What keeps each line, there (here 0) and where it is now (here 1): a
	// hold set on a page above it, one a page above left with, one set on the
	// page itself or its workspace, and, asked only as it crosses to another
	// organization, one on all of it or on whom the page is of.
	view := `CREATE VIEW {{` + legalHoldLeavingView + `}} AS
		WITH RECURSIVE [[leaving_path]] ([[id]], [[here]], [[organization]], [[above]]) AS (
			SELECT [[id]], [[here]], [[in_organization]], [[above]] FROM {{` + legalHoldLeavingTable + `}}
			UNION
			SELECT [[leaving_path]].[[id]], [[leaving_path]].[[here]], [[leaving_path]].[[organization]], ` + legalHoldLeavingParentSQL("[[path_page]]") + `
			FROM [[leaving_path]] CROSS JOIN {{leafen_pages}} AS [[path_page]] ON [[path_page]].[[id]] = [[leaving_path]].[[above]]
		)
		SELECT [[leaving_path]].[[id]], [[leaving_path]].[[here]], [[scope]].[[hold_id]], [[scope]].[[kind]], [[scope]].[[target_id]]
		FROM [[leaving_path]]
		CROSS JOIN {{leafen_organization_legal_hold_scopes}} AS [[scope]] ON [[scope]].[[organization_id]] = [[leaving_path]].[[organization]]
			AND [[scope]].[[kind]] = 'page' AND [[scope]].[[target_id]] = [[leaving_path]].[[above]]
		` + hold("[[scope]]") + `
		UNION
		SELECT [[leaving_path]].[[id]], [[leaving_path]].[[here]], [[moved]].[[hold_id]], [[moved]].[[kind]], [[moved]].[[target_id]]
		FROM [[leaving_path]]
		CROSS JOIN {{` + legalHoldMovedPagesTable + `}} AS [[moved]] ON [[moved]].[[page_id]] = [[leaving_path]].[[above]]
		` + hold("[[moved]]") + `
		UNION
		SELECT [[leaving]].[[id]], [[leaving]].[[here]], [[scope]].[[hold_id]], [[scope]].[[kind]], [[scope]].[[target_id]]
		FROM {{` + legalHoldLeavingTable + `}} AS [[leaving]]
		CROSS JOIN {{leafen_organization_legal_hold_scopes}} AS [[scope]] ON [[scope]].[[organization_id]] = [[leaving]].[[in_organization]]
			AND (([[scope]].[[kind]] = 'workspace' AND [[scope]].[[target_id]] = [[leaving]].[[in_workspace]])
				OR ([[scope]].[[kind]] = 'page' AND [[scope]].[[target_id]] = [[leaving]].[[id]])
				OR ([[leaving]].[[crossed]] = 1 AND [[scope]].[[kind]] = 'all'))
		` + hold("[[scope]]") + `
		UNION
		SELECT [[leaving]].[[id]], [[leaving]].[[here]], [[scope]].[[hold_id]], [[scope]].[[kind]], [[scope]].[[target_id]]
		FROM {{` + legalHoldLeavingTable + `}} AS [[leaving]]
		CROSS JOIN {{leafen_organization_legal_hold_scopes}} AS [[scope]] ON [[scope]].[[organization_id]] = [[leaving]].[[in_organization]]
			AND [[scope]].[[kind]] = 'custodian' AND [[leaving]].[[crossed]] = 1
		` + hold("[[scope]]") + `
		CROSS JOIN {{leafen_pages}} AS [[held_page]] ON [[held_page]].[[id]] = [[leaving]].[[id]]
			AND ` + legalHoldCustodianKeepsMovingPageSQL("[[hold]]", "[[scope]].[[target_id]]", "[[held_page]]")
	line := func(id, here, above, workspace, crossed string) string {
		return `SELECT ` + id + `, ` + here + `, COALESCE(` + above + `, ''), ` + workspace + `,
				COALESCE((SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = ` + workspace + `), ''), ` + crossed
	}
	leaves := func(lines ...string) string {
		body := `
			INSERT INTO {{` + legalHoldLeavingTable + `}} ([[id]], [[here]], [[above]], [[in_workspace]], [[in_organization]], [[crossed]]) `
		for index, each := range lines {
			if index > 0 {
				body += `
				UNION ALL `
			}
			body += each
		}
		return body + `;`
	}
	// keeps keeps the lines that nothing keeps any more by what kept them, as
	// the pages from (a FROM clause joined to [[was]]) names.
	keeps := func(page, from string) string {
		return `
			INSERT OR IGNORE INTO {{` + legalHoldMovedPagesTable + `}} ([[page_id]], [[hold_id]], [[kind]], [[target_id]], [[moved_at]])
			SELECT ` + page + `, [[was]].[[hold_id]], [[was]].[[kind]], [[was]].[[target_id]], ` + sqlNowMilliseconds + `
			FROM {{` + legalHoldLeavingView + `}} AS [[was]]` + from + `
			WHERE [[was]].[[here]] = 0 AND EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[id]] = ` + page + `)
				AND NOT EXISTS (SELECT 1 FROM {{` + legalHoldLeavingView + `}} AS [[now]]
				WHERE [[now]].[[here]] = 1 AND [[now]].[[id]] = [[was]].[[id]] AND [[now]].[[hold_id]] = [[was]].[[hold_id]]
					AND [[now]].[[kind]] = [[was]].[[kind]] AND [[now]].[[target_id]] = [[was]].[[target_id]]);
			DELETE FROM {{` + legalHoldLeavingTable + `}};
		`
	}
	organizationOf := func(workspace string) string {
		return `(SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = ` + workspace + `)`
	}
	crossed := `(` + organizationOf("OLD.[[workspace]]") + ` IS NOT ` + organizationOf("NEW.[[workspace]]") + `)`
	// Its items and templates, each with its own page, wherever the move has
	// come with them: they are taken along a step before or after it.
	items := `
			CROSS JOIN (SELECT [[id]] FROM {{leafen_database_rows}} WHERE [[owner]] = OLD.[[owner]]
					AND [[page_id]] IN (OLD.[[page_id]], NEW.[[page_id]]) AND [[data_source_id]] = OLD.[[id]]
				UNION ALL SELECT [[id]] FROM {{leafen_database_templates}} WHERE [[owner]] = OLD.[[owner]]
					AND [[page_id]] IN (OLD.[[page_id]], NEW.[[page_id]]) AND [[data_source_id]] = OLD.[[id]]) AS [[item]]`
	nested := `
				FROM {{leafen_database_rows}} AS [[nested]] WHERE [[nested]].[[owner]] = OLD.[[owner]] AND [[nested]].[[page_id]] = OLD.[[page_id]] AND [[nested]].[[data_source_id]] = OLD.[[id]]
					AND COALESCE([[nested]].[[subitem_parent_id]], '') != ''`
	return []string{
		view,
		`CREATE TRIGGER {{leafen_legal_hold_moved_page}} AFTER UPDATE OF [[parent_id]], [[data_source_id]], [[workspace]] ON {{leafen_pages}}
		WHEN (OLD.[[parent_id]] IS NOT NEW.[[parent_id]] OR OLD.[[data_source_id]] IS NOT NEW.[[data_source_id]] OR OLD.[[workspace]] IS NOT NEW.[[workspace]])
			AND ` + legalHoldInForceSQL + ` BEGIN` +
			leaves(line("OLD.[[id]]", "0", legalHoldLeavingParentSQL("OLD"), "OLD.[[workspace]]", crossed),
				line("OLD.[[id]]", "1", "OLD.[[id]]", "NEW.[[workspace]]", crossed)) +
			keeps("[[was]].[[id]]", "") + `END`,
		// A database on a page taken to another: its items go with it, each a
		// page of its own.
		`CREATE TRIGGER {{leafen_legal_hold_moved_database}} AFTER UPDATE OF [[page_id]] ON {{leafen_data_sources}}
		WHEN OLD.[[page_id]] IS NOT NEW.[[page_id]] AND ` + legalHoldInForceSQL + ` BEGIN` +
			leaves(line("OLD.[[id]]", "0", "OLD.[[page_id]]", "OLD.[[workspace_id]]", "0"),
				line("OLD.[[id]]", "1", "NEW.[[page_id]]", "OLD.[[workspace_id]]", "0")) +
			keeps("[[item]].[[id]]", items) + `END`,
		// A wiki's page put under another of its pages, or taken from its
		// table: to the trash, or as it is made a page of another place.
		`CREATE TRIGGER {{leafen_legal_hold_moved_sub_item}} AFTER UPDATE OF [[subitem_parent_id]] ON {{leafen_database_rows}}
		WHEN COALESCE(OLD.[[subitem_parent_id]], '') != COALESCE(NEW.[[subitem_parent_id]], '') AND ` + legalHoldInForceSQL + `
			AND EXISTS (SELECT 1 FROM {{leafen_data_sources}} WHERE [[id]] = OLD.[[data_source_id]] AND [[wiki]] = 1) BEGIN` +
			leaves(line("OLD.[[id]]", "0", "OLD.[[subitem_parent_id]]", "OLD.[[workspace_id]]", "0"),
				line("OLD.[[id]]", "1", "OLD.[[id]]", "OLD.[[workspace_id]]", "0")) +
			keeps("[[was]].[[id]]", "") + `END`,
		`CREATE TRIGGER {{leafen_legal_hold_moved_sub_item_gone}} BEFORE DELETE ON {{leafen_database_rows}}
		WHEN COALESCE(OLD.[[subitem_parent_id]], '') != '' AND ` + legalHoldInForceSQL + `
			AND EXISTS (SELECT 1 FROM {{leafen_data_sources}} WHERE [[id]] = OLD.[[data_source_id]] AND [[wiki]] = 1) BEGIN` +
			leaves(line("OLD.[[id]]", "0", "OLD.[[subitem_parent_id]]", "OLD.[[workspace_id]]", "0"),
				line("OLD.[[id]]", "1", "(SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = OLD.[[data_source_id]])", "OLD.[[workspace_id]]", "0")) +
			keeps("[[was]].[[id]]", "") + `END`,
		// A wiki turned back into a database, whose pages under its pages are
		// under the database alone from then on.
		`CREATE TRIGGER {{leafen_legal_hold_moved_wiki}} BEFORE UPDATE OF [[wiki]] ON {{leafen_data_sources}}
		WHEN OLD.[[wiki]] = 1 AND NEW.[[wiki]] != 1 AND ` + legalHoldInForceSQL + ` BEGIN` +
			leaves(line("[[nested]].[[id]]", "0", "[[nested]].[[subitem_parent_id]]", "OLD.[[workspace_id]]", "0")+nested,
				line("[[nested]].[[id]]", "1", "OLD.[[page_id]]", "OLD.[[workspace_id]]", "0")+nested) +
			keeps("[[was]].[[id]]", "") + `END`,
	}
}

func validateNativeLegalHoldMovedPagesSchema(app core.App) error {
	var made int
	if err := app.DB().NewQuery(`SELECT (SELECT COUNT(*) FROM pragma_table_info('` + legalHoldMovedPagesTable + `')
				WHERE [[name]] IN ('page_id', 'hold_id', 'kind', 'target_id', 'moved_at'))
			+ (SELECT COUNT(*) FROM pragma_table_info('` + legalHoldLeavingTable + `'))
			+ (SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'view' AND [[name]] = '` + legalHoldLeavingView + `')
			+ (SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger' AND [[name]] IN ('` + strings.Join(legalHoldMovedPagesTriggers, "', '") + `'))`).
		Row(&made); err != nil {
		return err
	}
	if made != 5+6+1+len(legalHoldMovedPagesTriggers) {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": the pages that left what a legal hold keeps aren't noted")
	}
	return nil
}
