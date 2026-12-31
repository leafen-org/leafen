package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 1067 adds what is kept of the comments deleted or written over
// while a legal hold covers them (held_comments.go), and the files those
// name. A line names its page and its comment but has no foreign key to
// either: it is there because they may be gone. Its key is its own: whoever
// writes a comment chooses its ID, and may choose a gone one's, whose lines
// stay what they were. It goes with its workspace, which a hold it is kept for
// keeps (heldCommentsKeepWorkspaceSQL).

const (
	heldCommentsTable     = "leafen_held_comments"
	heldCommentFilesTable = "leafen_held_comment_files"
)

func ensureNativeHeldCommentsSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{leafen_held_comments}} (
			[[id]] INTEGER PRIMARY KEY NOT NULL,
			[[comment_id]] TEXT NOT NULL,
			[[what]] TEXT NOT NULL CHECK ([[what]] IN ('edited','deleted')),
			[[gone_with]] TEXT NOT NULL DEFAULT '' CHECK ([[gone_with]] IN ('','page','database_row')),
			[[workspace_id]] TEXT NOT NULL,
			[[page_id]] TEXT NOT NULL,
			[[target_kind]] TEXT NOT NULL CHECK ([[target_kind]] IN ('page','database_row')),
			[[target_id]] TEXT NOT NULL,
			[[page_title]] TEXT NOT NULL DEFAULT '',
			[[block_id]] TEXT NOT NULL DEFAULT '',
			[[parent_id]] TEXT NOT NULL DEFAULT '',
			[[author_id]] TEXT NOT NULL,
			[[author_name]] TEXT NOT NULL DEFAULT '',
			[[written_through]] TEXT NOT NULL DEFAULT '',
			[[body_json]] TEXT NOT NULL CHECK (json_valid([[body_json]])),
			[[reactions_json]] TEXT NOT NULL DEFAULT '[]' CHECK (json_valid([[reactions_json]])),
			[[created_at]] TEXT NOT NULL,
			[[edited_at]] TEXT NOT NULL DEFAULT '',
			[[changed_by]] TEXT NOT NULL DEFAULT '',
			[[changed_through]] TEXT NOT NULL DEFAULT '',
			[[changed_at]] INTEGER NOT NULL CHECK ([[changed_at]] >= 0),
			[[holds_json]] TEXT NOT NULL CHECK (json_valid([[holds_json]]) AND [[holds_json]] != '[]'),
			FOREIGN KEY ([[workspace_id]]) REFERENCES {{leafen_workspaces}} ([[id]]) ON DELETE CASCADE
		)`,
		`CREATE INDEX [[idx_leafen_held_comments_workspace]]
			ON {{leafen_held_comments}} ([[workspace_id]], [[comment_id]], [[id]])`,
		`CREATE INDEX [[idx_leafen_held_comments_holds]]
			ON {{leafen_held_comments}} ([[holds_json]], [[changed_at]])`,
		`CREATE TABLE {{leafen_held_comment_files}} (
			[[file_id]] TEXT NOT NULL,
			[[line_id]] INTEGER NOT NULL REFERENCES {{leafen_held_comments}} ([[id]]) ON DELETE CASCADE,
			PRIMARY KEY ([[file_id]], [[line_id]])
		) WITHOUT ROWID`,
		`CREATE INDEX [[idx_leafen_held_comment_files_line]]
			ON {{leafen_held_comment_files}} ([[line_id]])`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeHeldCommentsSchema(app)
}

func validateNativeHeldCommentsSchema(app core.App) error {
	var columns, indexes int
	if err := app.DB().NewQuery(`SELECT (SELECT COUNT(*) FROM pragma_table_info('leafen_held_comments') WHERE [[notnull]] = 1)
		+ (SELECT COUNT(*) FROM pragma_table_info('leafen_held_comment_files') WHERE [[notnull]] = 1)`).Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'index' AND [[name]] IN (
		'idx_leafen_held_comments_workspace', 'idx_leafen_held_comments_holds', 'idx_leafen_held_comment_files_line')`).Row(&indexes); err != nil {
		return err
	}
	if columns != 24 || indexes != 3 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
