package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 983 keeps the ways back that hold their pages rather than stop
// part way (undo_holds.go): a page's move to another workspace going back,
// and a block move going back whose database is still on the page it went
// to. leafen_undo_holds has one row a job: since when its way back has
// failed without getting further, when the server's administrators were
// told, and what one of them chose — to keep waiting, or to let it go where
// it stands, split, and what it split into. leafen_undo_split_pages names
// the pages such a let-go left split, whose readers are told so as they
// open them (undo_hold_pages.go).

const (
	undoHoldsTable      = "leafen_undo_holds"
	undoSplitPagesTable = "leafen_undo_split_pages"
)

func ensureNativeUndoHoldsSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{leafen_undo_holds}} (
			[[job_id]] TEXT PRIMARY KEY NOT NULL,
			[[kind]] TEXT NOT NULL CHECK ([[kind]] IN ('block-move','page-workspace-move')),
			[[held_since]] INTEGER NOT NULL,
			[[progress]] TEXT NOT NULL DEFAULT '',
			[[failures]] INTEGER NOT NULL DEFAULT 0,
			[[told_at]] INTEGER NOT NULL DEFAULT 0,
			[[waiting_at]] INTEGER NOT NULL DEFAULT 0,
			[[waiting_by]] TEXT NOT NULL DEFAULT '',
			[[let_go_at]] INTEGER NOT NULL DEFAULT 0,
			[[let_go_by]] TEXT NOT NULL DEFAULT '',
			[[split_json]] TEXT NOT NULL DEFAULT '{}' CHECK (json_valid([[split_json]])),
			[[updated_at]] INTEGER NOT NULL
		)`,
		`CREATE INDEX [[idx_leafen_undo_holds_told]] ON {{leafen_undo_holds}} ([[told_at]]) WHERE [[told_at]] > 0`,
		`CREATE TABLE {{leafen_undo_split_pages}} (
			[[page_id]] TEXT NOT NULL,
			[[job_id]] TEXT NOT NULL,
			PRIMARY KEY ([[page_id]], [[job_id]])
		) WITHOUT ROWID`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeUndoHoldsSchema(app)
}

func validateNativeUndoHoldsSchema(app core.App) error {
	wanted := map[string][]string{
		undoHoldsTable: {"job_id", "kind", "held_since", "progress", "failures", "told_at", "waiting_at", "waiting_by",
			"let_go_at", "let_go_by", "split_json", "updated_at"},
		undoSplitPagesTable: {"page_id", "job_id"},
	}
	for table, columns := range wanted {
		held := []string{}
		if err := app.DB().NewQuery(`SELECT [[name]] FROM pragma_table_info({:table})`).
			Bind(dbx.Params{"table": table}).Column(&held); err != nil {
			return err
		}
		if strings.Join(held, ",") != strings.Join(columns, ",") {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + table + " doesn't have the columns of a held way back")
		}
	}
	var index int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'index' AND [[name]] = 'idx_leafen_undo_holds_told'`).
		Row(&index); err != nil {
		return err
	}
	if index != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": the held ways back aren't indexed by when their administrators were told")
	}
	return nil
}
