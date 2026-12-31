package app

import (
	"database/sql"
)

// The pass plan: the order an archive's entities are written in, the
// nesting level each data source is written at, and what each pass keeps.

type workspaceImportArchiveTransformPass struct {
	kind       string
	mode       string
	pageSorted bool
	// level is a database's nesting for its data source, properties, views
	// and rows: a page's databases are level 0, a database in the body of a
	// level-n database's page is level n+1.
	level int
}

// workspaceImportArchiveNestingLevels is the fewest nesting levels an
// archive is written in. An archive whose databases nest deeper is written in
// as many as it has (2026-10-13: past 8 the deeper databases and all in them
// were left out without a word); the fewest stays 8 so an import already
// under way goes on through the same passes.
const workspaceImportArchiveNestingLevels = 8

// workspaceImportArchiveTransformPassesFor writes an archive in the order it
// is made: pages, then each nesting level's databases and their rows' pages,
// whose bodies may hold the next level's, and the databases' templates, whose
// bodies may too (hostsTemplates, workspace_import_archive_template_hosts.go);
// then the rows' values, the pages' and database pages' blocks, and what
// refers to them.
func workspaceImportArchiveTransformPassesFor(levels int, hostsTemplates bool) []workspaceImportArchiveTransformPass {
	levels = max(levels, workspaceImportArchiveNestingLevels)
	passes := []workspaceImportArchiveTransformPass{{kind: workspaceExportItemPage}}
	for level := range levels {
		passes = append(passes,
			workspaceImportArchiveTransformPass{kind: workspaceExportItemDataSource, mode: "full", pageSorted: true, level: level},
			workspaceImportArchiveTransformPass{kind: workspaceExportItemProperty, mode: "full", pageSorted: true, level: level},
			workspaceImportArchiveTransformPass{kind: workspaceExportItemView, mode: "full", pageSorted: true, level: level},
			workspaceImportArchiveTransformPass{kind: workspaceExportItemRow, mode: "skeleton", pageSorted: true, level: level},
		)
		if hostsTemplates {
			passes = append(passes, workspaceImportArchiveTransformPass{
				kind: workspaceExportItemTemplate, mode: workspaceImportArchiveTemplateHostMode, level: level})
		}
	}
	for level := range levels {
		passes = append(passes,
			workspaceImportArchiveTransformPass{kind: workspaceExportItemRow, mode: "full", pageSorted: true, level: level})
	}
	for _, mode := range []string{"root_source", "root_remaining", "full_source", "full_remaining"} {
		passes = append(passes,
			workspaceImportArchiveTransformPass{kind: workspaceExportItemBlock, mode: mode, pageSorted: true},
			workspaceImportArchiveTransformPass{kind: workspaceExportItemRowPageBlock, mode: mode, pageSorted: true},
		)
	}
	return append(passes,
		workspaceImportArchiveTransformPass{kind: workspaceExportItemTemplate},
		workspaceImportArchiveTransformPass{kind: workspaceExportItemComment},
		workspaceImportArchiveTransformPass{kind: workspaceExportItemBlockTrash, pageSorted: true},
		workspaceImportArchiveTransformPass{kind: workspaceExportItemRowBlockTrash, pageSorted: true},
		workspaceImportArchiveTransformPass{kind: workspaceExportItemCustomEmoji},
		// A database's automations, once its views and properties are there.
		workspaceImportArchiveTransformPass{kind: workspaceExportItemDatabaseAutomation},
		// Every Teamspace, those without pages too; last, so an import
		// already under way goes on through the passes it began with.
		workspaceImportArchiveTransformPass{kind: workspaceExportItemTeamspace},
		// What came in shut, once all it works on has its name here.
		workspaceImportArchiveTransformPass{kind: broughtHeldKind},
	)
}

// workspaceImportArchiveTransformPassesOf are an archive's passes, as many
// levels as its databases nest.
func workspaceImportArchiveTransformPassesOf(db *sql.DB) ([]workspaceImportArchiveTransformPass, error) {
	var levels int
	if err := db.QueryRow(`SELECT COALESCE(MAX(level), -1) + 1 FROM source_levels`).Scan(&levels); err != nil {
		return nil, workspaceImportStorageError(err)
	}
	hostsTemplates, err := workspaceImportArchiveHostsTemplates(db)
	if err != nil {
		return nil, err
	}
	return workspaceImportArchiveTransformPassesFor(levels, hostsTemplates), nil
}

// workspaceImportArchiveLeveledKind reports whether a kind's entities are
// written level by level.
func workspaceImportArchiveLeveledKind(kind string) bool {
	return kind == workspaceExportItemDataSource || kind == workspaceExportItemProperty ||
		kind == workspaceExportItemView || kind == workspaceExportItemRow
}

// workspaceImportArchiveLevelFilter keeps a level's entities of a leveled
// kind: a data source by its own level, the others by their data source's.
func workspaceImportArchiveLevelFilter(pass workspaceImportArchiveTransformPass) (string, []any) {
	if pass.kind == workspaceExportItemTemplate {
		return workspaceImportArchiveTemplateFilter(pass)
	}
	if !workspaceImportArchiveLeveledKind(pass.kind) {
		return "", nil
	}
	if pass.kind == workspaceExportItemDataSource {
		return ` AND source_id IN (SELECT source_id FROM source_levels WHERE level = ?)`, []any{pass.level}
	}
	return ` AND json_extract(value_json, '$.dataSourceId') IN (SELECT source_id FROM source_levels WHERE level = ?)`,
		[]any{pass.level}
}

// workspaceImportArchivePassFilter keeps the entities a pass writes, the same
// for an archive prepared as it uploads and one read whole: a linked
// database's views come with its block (workspaceImportArchiveTransformItems),
// not among its source's views, and a block pass takes either the databases
// holding their own source or the other blocks.
func workspaceImportArchivePassFilter(pass workspaceImportArchiveTransformPass) (string, error) {
	switch {
	case pass.kind == workspaceExportItemView:
		return ` AND COALESCE(json_extract(value_json, '$.containerId'), '') = ''`, nil
	case pass.kind == workspaceExportItemBlock || pass.kind == workspaceExportItemRowPageBlock && pass.mode != "":
		_, sourceOnly, valid := workspaceImportArchiveBlockMode(pass.mode)
		if !valid {
			return "", workspaceImportInputError()
		}
		if sourceOnly {
			return ` AND (` + workspaceImportArchiveSourcePredicate + `)`, nil
		}
		return ` AND NOT (` + workspaceImportArchiveSourcePredicate + `)`, nil
	}
	return "", nil
}

// workspaceImportArchiveSourcePredicate holds for a block that is a
// database's own inline block.
const workspaceImportArchiveSourcePredicate = `json_extract(value_json, '$.type') = 'inline_database'
	AND COALESCE(json_extract(value_json, '$.content.dataSourceId'), '') != ''
	AND COALESCE(json_extract(value_json, '$.content.linkedDatabaseSource'), 0) = 0`

// ensureWorkspaceImportArchiveSourceLevels records each archived data
// source's nesting level once, however deep: a nesting can't go past the
// number of data sources but by a cycle, which ends there.
func ensureWorkspaceImportArchiveSourceLevels(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS source_levels (
		source_id TEXT PRIMARY KEY NOT NULL, level INTEGER NOT NULL)`); err != nil {
		return workspaceImportStorageError(err)
	}
	var recorded int
	if err := db.QueryRow(`SELECT COUNT(*) FROM source_levels`).Scan(&recorded); err != nil {
		return workspaceImportStorageError(err)
	}
	if recorded != 0 {
		return nil
	}
	if _, err := db.Exec(`
		WITH RECURSIVE levels(source_id, level) AS (
			SELECT source.source_id, 0 FROM entities AS source
			WHERE source.kind = ? AND EXISTS (
				SELECT 1 FROM entities AS host WHERE host.kind = ? AND host.source_id = source.page_id)
			UNION
			SELECT source.source_id, levels.level + 1 FROM entities AS source
			JOIN entities AS row ON row.kind IN (?, ?) AND row.source_id = source.page_id
			JOIN levels ON levels.source_id = json_extract(row.value_json, '$.dataSourceId')
			WHERE source.kind = ? AND levels.level + 1 < (SELECT COUNT(*) FROM entities WHERE kind = ?)
		)
		INSERT OR IGNORE INTO source_levels (source_id, level)
		SELECT source_id, MIN(level) FROM levels GROUP BY source_id
	`, workspaceExportItemDataSource, workspaceExportItemPage, workspaceExportItemRow, workspaceExportItemTemplate,
		workspaceExportItemDataSource, workspaceExportItemDataSource); err != nil {
		return workspaceImportStorageError(err)
	}
	return nil
}
