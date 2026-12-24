package app

import (
	"context"
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The versions kept before versions held the files they name
// (page_history_named_files.go) are read once, the changes and then the
// pages kept whole, a turn of rows at a time in the order of their key: the
// waiting row of leafen_page_history_naming keeps where it got to, so a
// server stopped goes on from there, and goes when both are done. The file
// maintenance does it before anything else, and until it is done deletes no
// file: one let go of before the server was upgraded, its cleanup waiting,
// is held if a version names it. What needs every file a version names —
// deleting one by hand, a move — finishes it first.

const pageHistoryNamingTable = "leafen_page_history_naming"

const (
	pageHistoryNamingTurnRows  = 2000
	pageHistoryNamingTurnBytes = 8 << 20
)

func ensureNativePageHistoryNamingSchema(app core.App) error {
	// A server with no history yet has nothing to read.
	if _, err := app.DB().NewQuery(`CREATE TABLE IF NOT EXISTS {{leafen_page_history_naming}} (
			[[id]] INTEGER PRIMARY KEY NOT NULL CHECK ([[id]] = 1),
			[[checkpoints]] INTEGER NOT NULL CHECK ([[checkpoints]] IN (0, 1)),
			[[page_after]] TEXT NOT NULL,
			[[version_after]] INTEGER NOT NULL
		);
		INSERT OR IGNORE INTO {{leafen_page_history_naming}} ([[id]], [[checkpoints]], [[page_after]], [[version_after]])
		SELECT 1, 0, '', -1 WHERE EXISTS (SELECT 1 FROM {{leafen_page_history_checkpoints}})
			OR EXISTS (SELECT 1 FROM {{leafen_page_history_events}})`).Execute(); err != nil {
		return err
	}
	if err := ensurePageHistoryNamedFilesLetGo(app); err != nil {
		return err
	}
	return validateNativePageHistoryNamingSchema(app)
}

func validateNativePageHistoryNamingSchema(app core.App) error {
	var columns, triggers int
	if err := app.DB().NewQuery(`SELECT COUNT(*), (SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'trigger' AND [[name]] = {:trigger})
		FROM pragma_table_info({:table}) WHERE [[name]] IN ('id', 'checkpoints', 'page_after', 'version_after') AND [[notnull]] = 1`).
		Bind(dbx.Params{"table": pageHistoryNamingTable, "trigger": pageHistoryNamedFilesTrigger}).Row(&columns, &triggers); err != nil {
		return err
	}
	if columns != 4 || triggers != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": the files the versions name aren't held and let go of")
	}
	return nil
}

// pageHistoryNamingPlace is where the reading got to: the row last read of
// the changes, or of the pages kept whole.
type pageHistoryNamingPlace struct {
	Checkpoints  bool   `db:"checkpoints"`
	PageAfter    string `db:"page_after"`
	VersionAfter int    `db:"version_after"`
}

func loadPageHistoryNamingPlace(app core.App) (pageHistoryNamingPlace, bool, error) {
	place := pageHistoryNamingPlace{}
	err := app.DB().NewQuery(`SELECT [[checkpoints]], [[page_after]], [[version_after]]
		FROM {{leafen_page_history_naming}} WHERE [[id]] = 1`).One(&place)
	if errors.Is(err, sql.ErrNoRows) {
		return place, false, nil
	}
	return place, err == nil, err
}

// holdFilesOfVersionsKeptBefore reads one turn of the versions kept before
// and holds the files they name; it says whether there was one to read. The
// rows are read outside the write, which only references what they name.
func holdFilesOfVersionsKeptBefore(ctx context.Context, app core.App) (bool, error) {
	place, waiting, err := loadPageHistoryNamingPlace(app)
	if err != nil || !waiting {
		return false, err
	}
	namings, next, ended, err := readVersionsKeptBefore(ctx, app, place)
	if err != nil {
		return true, err
	}
	return true, app.RunInTransaction(func(txApp core.App) error {
		// Read by another meanwhile: this turn is done.
		if now, waiting, err := loadPageHistoryNamingPlace(txApp); err != nil || !waiting || now != place {
			return err
		}
		if err := namings.hold(txApp); err != nil {
			return err
		}
		if ended && place.Checkpoints {
			_, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_page_history_naming}}`).WithContext(ctx).Execute()
			return err
		}
		if ended {
			next = pageHistoryNamingPlace{Checkpoints: true, VersionAfter: -1}
		}
		_, err := txApp.DB().NewQuery(`UPDATE {{leafen_page_history_naming}} SET [[checkpoints]] = {:checkpoints},
			[[page_after]] = {:page}, [[version_after]] = {:version} WHERE [[id]] = 1`).WithContext(ctx).
			Bind(dbx.Params{"checkpoints": next.Checkpoints, "page": next.PageAfter, "version": next.VersionAfter}).Execute()
		return err
	})
}

// readVersionsKeptBefore reads the rows after place, as many as a turn
// takes: what they name, the last of them, and whether they ended. A row
// that doesn't read back is no version to go back to, and holds nothing.
func readVersionsKeptBefore(
	ctx context.Context, app core.App, place pageHistoryNamingPlace,
) (*pageHistoryNamings, pageHistoryNamingPlace, bool, error) {
	columns, table := "[[payload]], '', ''", "leafen_page_history_events"
	if place.Checkpoints {
		columns, table = "[[page_json]], [[blocks_json]], [[databases_json]]", "leafen_page_history_checkpoints"
	}
	namings := &pageHistoryNamings{}
	rows, err := app.DB().NewQuery(`SELECT [[page_id]], [[version_cursor]], ` + columns + ` FROM {{` + table + `}}
		WHERE ([[page_id]], [[version_cursor]]) > ({:page}, {:version}) ORDER BY [[page_id]], [[version_cursor]] LIMIT {:limit}`).
		WithContext(ctx).Bind(dbx.Params{"page": place.PageAfter, "version": place.VersionAfter, "limit": pageHistoryNamingTurnRows}).Rows()
	if err != nil {
		return nil, place, false, err
	}
	defer rows.Close()
	parts := [3]sql.RawBytes{}
	for read, size := 0, 0; ; read++ {
		if read == pageHistoryNamingTurnRows || size >= pageHistoryNamingTurnBytes {
			return namings, place, false, nil
		}
		if !rows.Next() {
			return namings, place, true, rows.Err()
		}
		if err := rows.Scan(&place.PageAfter, &place.VersionAfter, &parts[0], &parts[1], &parts[2]); err != nil {
			return nil, place, false, err
		}
		size += len(parts[0]) + len(parts[1]) + len(parts[2])
		if place.Checkpoints {
			err = namings.storedText(place.PageAfter, parts[0], parts[1], parts[2])
		} else {
			err = namings.storedEvent(place.PageAfter, parts[0])
		}
		if err != nil {
			app.Logger().Warn("leafen: a version kept before doesn't read back, and holds no files",
				"pageId", place.PageAfter, "version", place.VersionAfter, "error", err)
		}
	}
}

// holdEveryFileVersionsName finishes the reading of the versions kept
// before, for what needs every file a version names held now.
func holdEveryFileVersionsName(ctx context.Context, app core.App) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if waiting, err := holdFilesOfVersionsKeptBefore(ctx, app); err != nil || !waiting {
			return err
		}
	}
}
