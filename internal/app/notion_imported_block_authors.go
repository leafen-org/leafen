package app

import (
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who made and last changed a block, where that was a Notion person or
// integration a migration kept by name or a person a workspace move didn't
// pair: the block is the importing person's, as such a page or row is
// (notion_imported_authors.go), and this keeps their stand-in beside it — the
// maker always, the last editor while the block was last changed when the
// move left it (its record's updated at edited_at). A block's menu names them
// as a page's menus name its kept people (2026-12-02: the lines, headings and
// sub-pages an integration wrote in Notion read in their menus as made and
// last changed by the person who moved them, while their page named the
// integration). Matching the person to a member later makes the block theirs
// (imported_people_mapping_records.go). Leafen's Notion API names them so
// too, as for such a page (notion_public_kept_authors.go). The record goes
// with its block.

const notionImportedBlockAuthorsTable = "leafen_notion_imported_block_authors"

func ensureNativeNotionImportedBlockAuthorsSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{leafen_notion_imported_block_authors}} (
			[[block_id]] TEXT PRIMARY KEY NOT NULL REFERENCES {{leafen_blocks}} ([[id]]) ON DELETE CASCADE,
			[[created_source]] TEXT NOT NULL DEFAULT '',
			[[edited_source]] TEXT NOT NULL DEFAULT '',
			[[edited_at]] INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX {{idx_leafen_notion_imported_block_authors_created}}
			ON {{leafen_notion_imported_block_authors}} ([[created_source]]) WHERE [[created_source]] != ''`,
		`CREATE INDEX {{idx_leafen_notion_imported_block_authors_edited}}
			ON {{leafen_notion_imported_block_authors}} ([[edited_source]]) WHERE [[edited_source]] != ''`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	if err := trackInstanceProductExportSourceRevisions(app, notionImportedBlockAuthorsTable); err != nil {
		return err
	}
	return validateNativeNotionImportedBlockAuthorsSchema(app)
}

func validateNativeNotionImportedBlockAuthorsSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_notion_imported_block_authors')
		WHERE [[name]] IN ('block_id', 'created_source', 'edited_source', 'edited_at') AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 4 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// keepImportedBlockAuthors keeps a block's kept maker and last editor, by
// their stand-ins, the last editor's as of the block's last change now; none
// of either clears what it kept. A Notion migration keeps only the people it
// keeps the names of (notionOnly), as for its pages (stampNotionImportedAuthors).
func keepImportedBlockAuthors(app core.App, workspaceID, blockID, createdSource, editedSource string, notionOnly bool) error {
	params := dbx.Params{
		"blockId": blockID, "workspaceId": workspaceID, "notionOnly": notionOnly,
		"created": strings.TrimSpace(createdSource), "edited": strings.TrimSpace(editedSource),
	}
	if params["created"] == "" && params["edited"] == "" {
		_, err := app.DB().NewQuery(`DELETE FROM {{leafen_notion_imported_block_authors}} WHERE [[block_id]] = {:blockId}`).
			Bind(params).Execute()
		return err
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_notion_imported_block_authors}} ([[block_id]], [[created_source]], [[edited_source]], [[edited_at]])
		SELECT [[block]].[[id]], ` + importedBlockKeptSourceSQL("created") + `, ` + importedBlockKeptSourceSQL("edited") + `,
			[[block]].[[updated]]
		FROM {{leafen_blocks}} AS [[block]] WHERE [[block]].[[id]] = {:blockId} AND [[block]].[[workspace_id]] = {:workspaceId}
		ON CONFLICT ([[block_id]]) DO UPDATE SET [[created_source]] = excluded.[[created_source]],
			[[edited_source]] = excluded.[[edited_source]], [[edited_at]] = excluded.[[edited_at]]
	`).Bind(params).Execute()
	return err
}

// importedBlockKeptSourceSQL is the stand-in the param names, or, for a
// Notion migration's, none where the workspace doesn't keep that person's name.
func importedBlockKeptSourceSQL(param string) string {
	return `CASE WHEN NOT {:notionOnly} OR ` + keptNameSQL(param) + `
		THEN {:` + param + `} ELSE '' END`
}

// importedBlockAuthors is a block's kept maker, and its kept last editor
// while it is as the move left it: its record's last change, at EditedAt by
// the account Account.
type importedBlockAuthors struct {
	Created  string
	Edited   string
	EditedAt int64
	Account  string
}

// importedBlockAuthorsOf reads the kept people of the blocks ids name.
func importedBlockAuthorsOf(app core.App, ids []string) (map[string]importedBlockAuthors, error) {
	kept := map[string]importedBlockAuthors{}
	for start := 0; start < len(ids); start += pageBlockLastEditWindow {
		window := ids[start:min(start+pageBlockLastEditWindow, len(ids))]
		params := dbx.Params{}
		bindings := make([]string, len(window))
		for index, id := range window {
			key := fmt.Sprintf("block%d", index)
			params[key] = id
			bindings[index] = "{:" + key + "}"
		}
		rows := []struct {
			ID       string `db:"block_id"`
			Created  string `db:"created_source"`
			Edited   string `db:"edited_source"`
			EditedAt int64  `db:"updated"`
			Account  string `db:"last_edited_by"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[authors]].[[block_id]], [[authors]].[[created_source]],
				CASE WHEN ` + importedBlockEditStandsSQL + ` THEN [[authors]].[[edited_source]] ELSE '' END AS [[edited_source]],
				[[block]].[[updated]], [[block]].[[last_edited_by]]
			FROM {{leafen_notion_imported_block_authors}} AS [[authors]]
			JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[id]] = [[authors]].[[block_id]]
			WHERE [[authors]].[[block_id]] IN (` + strings.Join(bindings, ", ") + `)
		`).Bind(params).All(&rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			kept[row.ID] = importedBlockAuthors{Created: row.Created, Edited: row.Edited, EditedAt: row.EditedAt, Account: row.Account}
		}
	}
	return kept, nil
}

// edit is a block's last edit as its menu names it: the kept last editor
// where it is the block's record's own last change, as the move left it.
func (kept importedBlockAuthors) edit(found pageBlockEdit) pageBlockEdit {
	if kept.Edited == "" || found.At != kept.EditedAt || found.ActorID != kept.Account {
		return found
	}
	return pageBlockEdit{ActorID: kept.Edited, At: found.At}
}

// importedBlockEditStandsSQL reports whether the block aliased block still
// reads as last changed by the kept editor of the authors row aliased.
const importedBlockEditStandsSQL = `([[authors]].[[edited_source]] != '' AND [[authors]].[[edited_at]] = [[block]].[[updated]])`
