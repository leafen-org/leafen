package app

import (
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/keptroom"
)

// One who changes a database's item by its own share alone, the database
// theirs to read only, moves it to the trash and brings it back as the
// database's editors do, but its sub-items are each their own: with it go
// only those they may change too, each with those under it they may change.
// One they only read stays where it is, at the top of its views while its
// parent is away and under it again once it is back. They bring back what
// they may change: a trash event that holds an item they only read is the
// database's editors' to bring back.

// trashDatabaseRowEventByShare puts the row, and those of its sub-items its
// trasher may change by their own shares (each under one that goes), into
// one trash event named by the row.
func trashDatabaseRowEventByShare(app core.App, authority databaseRowPageAuthority, actorID string, now time.Time) (int, error) {
	defer keptroom.MakingRoom()()
	theirs, err := databaseRowTreeChangeableBy(app, actorID, authority)
	if err != nil {
		return 0, databaseRowTreeGone(err)
	}
	return trashDatabaseRowTree(app, authority, actorID, now, theirs)
}

// databaseRowTreeChangeableBy reads of an item's tree the item and those of
// its sub-items the person may change, each under one kept.
func databaseRowTreeChangeableBy(app core.App, actorID string, authority databaseRowPageAuthority) ([]databaseRowTreeRow, error) {
	return databaseRowTreeKept(app, authority, false, func(level []databaseRowTreeRow) ([]databaseRowTreeRow, error) {
		ids := make([]string, len(level))
		for index, row := range level {
			ids[index] = row.ID
		}
		changes, err := rowPagesChangeable(app, actorID, ids)
		if err != nil {
			return nil, err
		}
		return slices.DeleteFunc(level, func(row databaseRowTreeRow) bool { return !changes[row.ID] }), nil
	})
}

// databaseRowTrashEventChangedByShare refuses one who changes items by their
// own shares alone the bringing back of a trash event that holds an item
// they may not change, as read only.
func databaseRowTrashEventChangedByShare(app core.App, actorID, rootRowID string) error {
	rowIDs := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[row_id]] FROM {{leafen_database_row_trash}}
		INDEXED BY [[idx_leafen_database_row_trash_root]]
		WHERE [[root_row_id]] = {:rootId}
	`).Bind(dbx.Params{"rootId": rootRowID}).Column(&rowIDs); err != nil {
		return err
	}
	changes, err := rowPagesChangeable(app, actorID, rowIDs)
	if err != nil {
		return err
	}
	for _, rowID := range rowIDs {
		if !changes[rowID] {
			return errDatabaseRowPageReadOnly
		}
	}
	return nil
}

// rowPagesChangeable tells which of the items the person may change through
// their pages — their database's role or their own shares — in the trash or
// not. What each asks is read for all of them at once: one shared an item
// alone asked it of each of the thousands under it.
func rowPagesChangeable(app core.App, actorID string, rowIDs []string) (map[string]bool, error) {
	app = withAccessMemo(app)
	if err := primeRelationRowsRemembered(app, rowIDs); err != nil {
		return nil, err
	}
	if err := primePageShareRoles(app, actorID, rowIDs); err != nil {
		return nil, err
	}
	changeable := make(map[string]bool, len(rowIDs))
	for _, rowID := range rowIDs {
		authority, err := loadDatabaseRowPageAuthority(app, rowID)
		if err == nil {
			_, err = authorizeDatabaseRowPageGrant(app, actorID, authority, pageAccessRoleEdit)
		}
		if err != nil && !errors.Is(err, errDatabaseRowPageNotFound) && !isPermissionDenied(err) {
			return nil, err
		}
		changeable[rowID] = err == nil
	}
	return changeable, nil
}
