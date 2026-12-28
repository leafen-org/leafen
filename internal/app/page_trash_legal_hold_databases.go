package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The databases in a workspace's trash that an active legal hold keeps: one
// whose page is held — the page itself or one above it, a custodian whose page
// it is, the workspace or the whole organization — or that holds something held,
// an item a custodian made or a page under one, as the trash's own retention spares
// it (block_trash.go, database_container_trash.go). The trash's lines say so
// before the press, and deleting one for good is refused while it lasts
// (2026-11-15: an inline database's line kept a live delete, and the deletion
// went through under the hold). Without the organization module an active
// hold keeps every one.

// trashDatabaseHoldAll is whether every database in the trash is kept (no
// organization module and a hold active), and none is when no table of holds
// exists yet.
func trashDatabaseHoldAll(app core.App) (all bool, none bool, err error) {
	if !tableKnown(app, organizationLegalHoldsTable) {
		return false, true, nil
	}
	if organizationPolicy.PermanentDeleteHold != nil {
		return false, false, nil
	}
	kept, err := legalHoldsKeptWithoutModule(app)
	return kept, !kept, err
}

// heldTrashPages keeps those of the pages an active hold keeps.
func heldTrashPages(app core.App, workspaceID string, pageIDs []string) (map[string]bool, error) {
	held := map[string]bool{}
	if len(pageIDs) == 0 {
		return held, nil
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	kept := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[candidate]].[[value]] FROM json_each({:pages}) AS [[candidate]]
		WHERE ` + legalHoldRetainsPageSQL("[[candidate]].[[value]]", "{:workspaceId}") + `
	`).Bind(dbx.Params{"pages": string(encoded), "workspaceId": workspaceID}).Column(&kept); err != nil {
		return nil, err
	}
	for _, pageID := range kept {
		held[pageID] = true
	}
	return held, nil
}

// trashedDatabasesKeptByLegalHold names the held databases in the trash by
// the ID the trash lists them with (their block's, or a kept source's own):
// of those asked when any are, the only ones read and judged.
func trashedDatabasesKeptByLegalHold(app core.App, workspaceID, readerID string, asked []string) ([]string, error) {
	ids := []string{}
	all, none, err := trashDatabaseHoldAll(app)
	if err != nil || none {
		return ids, err
	}
	items := []listedTrashDatabase{}
	stored := []struct {
		BlockID string `db:"block_id"`
		PageID  string `db:"page_id"`
	}{}
	if len(asked) > 0 {
		// Those asked, each by its key: a deleted database by its block, a
		// database in the trash by its own ID.
		encoded, err := json.Marshal(asked)
		if err != nil {
			return nil, err
		}
		if err := app.DB().NewQuery(`
			SELECT [[block_id]],[[page_id]] FROM {{leafen_deleted_databases}}
			WHERE [[block_id]] IN (SELECT trim([[value]]) FROM json_each({:asked})) AND [[workspace_id]]={:workspaceId}
		`).Bind(dbx.Params{"workspaceId": workspaceID, "asked": string(encoded)}).All(&stored); err != nil {
			return nil, err
		}
		for _, row := range stored {
			items = append(items, listedTrashDatabase{id: row.BlockID, pageID: row.PageID})
		}
		for _, id := range slices.Compact(slices.Sorted(slices.Values(trimmedIDs(asked)))) {
			containers, err := listTrashedDatabaseContainers(app, workspaceID, id, deletedDatabaseCursor{}, deletedDatabaseListWindow)
			if err != nil {
				return nil, err
			}
			for _, item := range containers {
				items = append(items, listedTrashDatabase{id: item.RootBlockID, pageID: item.PageID})
			}
		}
	} else {
		if err := app.DB().NewQuery(`
			SELECT [[block_id]],[[page_id]] FROM {{leafen_deleted_databases}} WHERE [[workspace_id]]={:workspaceId}
		`).Bind(dbx.Params{"workspaceId": workspaceID}).All(&stored); err != nil {
			return nil, err
		}
		for _, row := range stored {
			items = append(items, listedTrashDatabase{id: row.BlockID, pageID: row.PageID})
		}
		for after := (deletedDatabaseCursor{}); ; {
			containers, err := listTrashedDatabaseContainers(app, workspaceID, "", after, deletedDatabaseListWindow)
			if err != nil {
				return nil, err
			}
			for _, item := range containers {
				items = append(items, listedTrashDatabase{id: item.RootBlockID, pageID: item.PageID})
			}
			if len(containers) < deletedDatabaseListWindow {
				break
			}
			last := containers[len(containers)-1]
			after = deletedDatabaseCursor{At: last.DeletedAt, ID: last.RootBlockID}
		}
	}
	pageIDs := []string{}
	for _, item := range items {
		pageIDs = append(pageIDs, item.pageID)
	}
	held := map[string]bool{}
	if !all {
		if held, err = heldTrashPages(app, workspaceID, pageIDs); err != nil {
			return nil, err
		}
		if items, err = withDatabasesHoldingHeldItems(app, workspaceID, items, held); err != nil {
			return nil, err
		}
	}
	// Of those, the ones on a page the reader reads, judged together
	// (owner_listed_pages.go).
	heldPageIDs := []string{}
	for _, item := range items {
		if all || held[item.pageID] || item.itemsHeld {
			heldPageIDs = append(heldPageIDs, item.pageID)
		}
	}
	reads, err := listedPagesPersonReads(app, readerID, heldPageIDs)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if (all || held[item.pageID] || item.itemsHeld) && reads[item.pageID] {
			ids = append(ids, item.id)
		}
	}
	return ids, nil
}

// listedTrashDatabase is a database in the trash by the ID it is listed with,
// the page holding it, and whether something in it is held.
type listedTrashDatabase struct {
	id, pageID string
	itemsHeld  bool
}

// withDatabasesHoldingHeldItems marks those a hold keeps by something in them,
// of the databases whose page none keeps.
func withDatabasesHoldingHeldItems(
	app core.App, workspaceID string, items []listedTrashDatabase, held map[string]bool,
) ([]listedTrashDatabase, error) {
	if active, err := workspaceLegalHoldActive(app, workspaceID); err != nil || !active {
		return items, err
	}
	for index, item := range items {
		if held[item.pageID] {
			continue
		}
		database, err := loadHeldDatabase(app, item.id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if items[index].itemsHeld, err = legalHoldKeepsTrashedDatabase(app, workspaceID, item.pageID, database.Sources); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// trashedDatabaseLegalHoldSQL is, in SQL, whether an active hold keeps a
// database in the trash on the page the expression names, in the workspace
// the next names, of the data sources (a JSON array) the last names: every
// one, or none, as trashDatabaseHoldAll says, else one whose page a hold
// covers, or an item, a template or something under one. A deletion for good goes by it, and so do
// its days in the trash ending, in every form the trash keeps a database:
// one a hold keeps stays in the trash, as a page, a row and a template do.
func trashedDatabaseLegalHoldSQL(app core.App, pageID, workspaceID, sources string) (string, error) {
	all, none, err := trashDatabaseHoldAll(app)
	switch {
	case err != nil:
		return "", err
	case all:
		return "1", nil
	case none:
		return "0", nil
	}
	return `(` + legalHoldRetainsPageSQL(pageID, workspaceID) + ` OR ` + legalHoldKeepsDatabaseItemsSQL(sources, workspaceID) + `)`, nil
}

// legalHoldKeepsTrashedDatabase is whether an active hold keeps the database
// in the trash on this page, of the data sources a JSON array names, from
// deletion for good.
func legalHoldKeepsTrashedDatabase(app core.App, workspaceID, pageID, sources string) (bool, error) {
	kept, err := trashedDatabaseLegalHoldSQL(app, "{:pageId}", "{:workspaceId}", "{:sources}")
	if err != nil {
		return false, err
	}
	var held bool
	err = app.DB().NewQuery(`SELECT ` + kept).Bind(dbx.Params{
		"pageId": pageID, "workspaceId": workspaceID, "sources": sources,
	}).Row(&held)
	return held, err
}

// refuseHeldTrashedDatabase refuses deleting for good a database in the
// trash an active hold keeps, by its page or something in it; one not found here is left to the
// deletion's own reading.
func refuseHeldTrashedDatabase(app core.App, userID, workspaceID, blockID string) error {
	pageID := ""
	stored := storedDeletedDatabase{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]] FROM {{leafen_deleted_databases}} WHERE [[block_id]]={:blockId} AND [[workspace_id]]={:workspaceId}
	`).Bind(dbx.Params{"blockId": blockID, "workspaceId": workspaceID}).One(&stored); err == nil {
		pageID = stored.PageID
	} else if storageFailure(err) {
		return err
	} else if item, err := loadTrashedDatabaseContainer(app, userID, workspaceID, blockID); err == nil {
		pageID = item.PageID
	} else if storageFailure(err) {
		return err
	}
	if pageID == "" {
		return nil
	}
	sources := "[]"
	if database, err := loadHeldDatabase(app, blockID); err == nil {
		sources = database.Sources
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	held, err := legalHoldKeepsTrashedDatabase(app, workspaceID, pageID, sources)
	if err != nil {
		return err
	}
	if held {
		return errLegalHoldPreventsPermanentDelete
	}
	return nil
}

// trimmedIDs is the IDs without the spaces around them.
func trimmedIDs(ids []string) []string {
	trimmed := make([]string, 0, len(ids))
	for _, id := range ids {
		trimmed = append(trimmed, strings.TrimSpace(id))
	}
	return trimmed
}
