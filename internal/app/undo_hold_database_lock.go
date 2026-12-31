package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A move of blocks takes its blocks back first and then, part by part, the
// databases they held (advanceBlockMoveRollback). Stuck in that second half,
// its blocks are all home and what is left away is of those databases alone:
// the hold locks them, and the rest of its two pages takes changes
// (pageBusyDatabaseMovingBack). Stuck before that, it holds the pages whole
// (pageBusyMovingBack): a line written meanwhile under one still away would
// be left there without the one it stood under.
//
// What is open is named, road by road; every other stays refused as for a
// page held whole. A road opens itself for the decision it makes
// (decidedBesideHeldDatabase) or for the change it makes, one transaction
// (openBesideHeldDatabase), and only to edit: whatever takes the page whole —
// its sharing, trash, place, copy, history — asks more or is no such road.
//
// The lock itself is asked where changes are written, whoever makes them:
//
//   - a database's own records, where a page's graph writes them
//     (refuseHeldDatabaseRecords). A view another block shows it through is
//     that block's, stays on its page and is no part of the move.
//   - the block that holds the database, where the page's blocks are written
//     (applyStructuralGraphMutation): it stays, with what it stands in.
//
// And were something written past it all the same, the way back takes that
// home too (block_move_database_back.go).

// pageBusyDatabaseMovingBack is a page whose databases alone — some of them —
// are stuck being taken back. The database itself, and its items, are held as
// a page is whole (pageBusyMovingBack).
const pageBusyDatabaseMovingBack = "databaseMovingBack"

// blockMoveBlocksAwaySQL says some of a move's blocks aren't back yet.
func blockMoveBlocksAwaySQL(jobID string) string {
	return `EXISTS(SELECT 1 FROM {{leafen_block_move_items}} [[away]] WHERE [[away]].[[job_id]]=` + jobID + ` AND [[away]].[[moved]]=1)`
}

// besideHeldDatabaseApp is the app of one decision that opens what a held
// database's page leaves open; it keeps what it asks apart from what was
// asked without it.
type besideHeldDatabaseApp struct {
	core.App
	memo map[any]accessMemoEntry
}

func (app *besideHeldDatabaseApp) accessMemo() map[any]accessMemoEntry { return app.memo }

// besideHeldDatabaseTransactions are the changes made beside a held database.
var besideHeldDatabaseTransactions transactionKept[struct{}]

// openBesideHeldDatabase opens txApp's change, till its transaction ends, to
// what a held database's page leaves open. Asked before the change's first
// decision, as one may be kept for the change.
func openBesideHeldDatabase(txApp core.App) {
	if transaction := txApp.TxInfo(); transaction != nil {
		besideHeldDatabaseTransactions.keep(transaction, struct{}{})
	}
}

// openBesideHeldDatabaseOf is openBesideHeldDatabase for a change of one data
// source of the page, which stays refused where it is one being taken back.
func openBesideHeldDatabaseOf(txApp core.App, pageID, dataSourceID string) error {
	held, err := heldDatabasesOn(txApp, pageID)
	if err == nil && !held[dataSourceID] {
		openBesideHeldDatabase(txApp)
	}
	return err
}

// openBesideHeldDatabaseOfPart is openBesideHeldDatabaseOf for a change of a
// property or a view, by its table.
func openBesideHeldDatabaseOfPart(txApp core.App, pageID, table, id string) error {
	sourceID := ""
	err := txApp.DB().NewQuery(`SELECT [[data_source_id]] FROM {{` + table + `}} WHERE [[id]]={:id}`).Bind(dbx.Params{"id": id}).Row(&sourceID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return openBesideHeldDatabaseOf(txApp, pageID, sourceID)
}

func changesBesideHeldDatabase(app core.App) bool {
	if _, ok := app.(*besideHeldDatabaseApp); ok {
		return true
	}
	transaction := app.TxInfo()
	if transaction == nil {
		return false
	}
	_, open := besideHeldDatabaseTransactions.find(transaction)
	return open
}

// decidedBesideHeldDatabase makes a road's decision on a page, and where it is
// refused while a database is held there makes it again as beside that one.
func decidedBesideHeldDatabase[Decision any](
	app core.App, pageID string, decide func(core.App) (Decision, error),
) (Decision, error) {
	decision, err := decide(app)
	if !isPermissionDenied(err) || changesBesideHeldDatabase(app) {
		return decision, err
	}
	// dropped read: unread, the page stays refused as it was, the narrower side
	if held, heldErr := databaseHeldOnPage(app, pageID); heldErr != nil || !held {
		return decision, err
	}
	return decide(&besideHeldDatabaseApp{App: app, memo: map[any]accessMemoEntry{}})
}

// databaseHeldOnPage says a page is held for a database of it alone.
func databaseHeldOnPage(app core.App, pageID string) (bool, error) {
	page, err := findRecordRemembered(app, pagesCollection, pageID)
	if err != nil {
		return false, refusedUnlessStorage(nil, err)
	}
	fences, err := workspacePageFences(app, page.GetString("workspace"))
	if err != nil || !fences.Moving {
		return false, err
	}
	busy, err := pageMovesHoldOn(app, "", pageID, "", fences)
	return busy == pageBusyDatabaseMovingBack, err
}

// roomWritesHeld says a move of blocks holds what is typed in a page's room:
// any but one of whose way back a database alone is left, as a page's words
// stand beside its databases.
func roomWritesHeld(app core.App, room string) (bool, error) {
	held, err := blockMovePageFenceActive(app, room)
	if err != nil || !held {
		return held, err
	}
	busy, err := blockMoveHoldOn(app, room)
	return busy != pageBusyDatabaseMovingBack, err
}

// blockMoveHoldsSystem says a move of blocks holds a page's changes the
// server makes itself, but those of a road open beside a held database.
func blockMoveHoldsSystem(app core.App, pageID string) (bool, error) {
	if changesBesideHeldDatabase(app) {
		return roomWritesHeld(app, pageID)
	}
	return blockMovePageFenceActive(app, pageID)
}

type heldDatabasesMemoKey struct{ pageID string }

// heldDatabasesOn are the data sources the block moves holding a page carry.
func heldDatabasesOn(app core.App, pageID string) (map[string]bool, error) {
	return remembered(app, heldDatabasesMemoKey{pageID}, func() (map[string]bool, error) {
		sources := []string{}
		if err := app.DB().NewQuery(`
			SELECT DISTINCT [[scope]].[[data_source_id]] FROM {{leafen_block_move_jobs}} [[move]]
			JOIN {{leafen_block_move_database_scopes}} [[scope]] ON [[scope]].[[job_id]]=[[move]].[[job_id]]
			WHERE ` + blockMoveActiveFenceSQL("[[move]]") + ` AND [[move]].[[phase]]='rolling_back'
				AND ([[move]].[[source_page_id]]={:pageId} OR [[move]].[[destination_page_id]]={:pageId})
		`).Bind(dbx.Params{"pageId": pageID}).Column(&sources); err != nil {
			return nil, err
		}
		return setOf(sources), nil
	})
}

// databaseHoldOf is how a page held by busy holds one of its data sources, or
// what is made of it: as the page whole where it is one being taken back.
func databaseHoldOf(app core.App, busy, pageID string, dataSourceIDs ...string) (string, error) {
	if busy != pageBusyDatabaseMovingBack {
		return busy, nil
	}
	held, err := heldDatabasesOn(app, pageID)
	if err != nil {
		return "", err
	}
	for _, id := range dataSourceIDs {
		if held[id] {
			return pageBusyMovingBack, nil
		}
	}
	return busy, nil
}

// databaseHoldOfContainer is databaseHoldOf of an inline database's own data sources.
func databaseHoldOfContainer(app core.App, busy, pageID, containerID string) (string, error) {
	if busy != pageBusyDatabaseMovingBack {
		return busy, nil
	}
	sources := []string{}
	if err := app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_container_sources}}
		WHERE [[container_id]]={:id} AND [[source_container_id]]=''`).Bind(dbx.Params{"id": containerID}).Column(&sources); err != nil {
		return "", err
	}
	return databaseHoldOf(app, busy, pageID, sources...)
}

// inlineDatabaseHold is how the page an authorization was given on holds one
// of its databases: one being taken back stays held where the page opened
// beside it.
func inlineDatabaseHold(app core.App, authorization pageAuthorization, pageID, containerID string) (string, error) {
	held := authorization.HeldBy
	if held == "" && changesBesideHeldDatabase(app) {
		if beside, err := databaseHeldOnPage(app, pageID); err != nil || !beside {
			return "", err
		}
		held = pageBusyDatabaseMovingBack
	}
	return databaseHoldOfContainer(app, held, pageID, containerID)
}

// refuseUnderHoldOf is refuseUnderHold for a change's part in one data source
// of a page, open where another database alone is held there.
func refuseUnderHoldOf(app core.App, pageID, dataSourceID string) error {
	err := refuseUnderHold(app, pageID)
	if pageHeldRefusal(err) != pageBusyDatabaseMovingBack {
		return err
	}
	busy, holdErr := databaseHoldOf(app, pageBusyDatabaseMovingBack, pageID, dataSourceID)
	if holdErr != nil || busy == pageBusyDatabaseMovingBack {
		return holdErr
	}
	return heldDatabaseError(pageID)
}

// heldDatabaseError is a page's change of a database being taken back, refused.
func heldDatabaseError(pageID string) error {
	return refusalOnPage(pageBusyError(pageBusyDatabaseMovingBack), pageID)
}

// refuseWholePageBesideHeldDatabase refuses what a change made beside a held
// database does to pages whole: it takes a page into or out of the body, or
// makes the page a database or a page again.
func refuseWholePageBesideHeldDatabase(app core.App, pageID string, input graphMutationInput, pages childPageBlockPlan) error {
	if input.PageKind == nil && len(pages.made) == 0 && len(pages.unmade) == 0 && len(pages.restore) == 0 &&
		len(pages.trash) == 0 && len(pages.copies) == 0 || !changesBesideHeldDatabase(app) {
		return nil
	}
	held, err := databaseHeldOnPage(app, pageID)
	if err != nil || !held {
		return err
	}
	return refusalOnPage(pageBusyError(pageBusyDatabaseMovingBack), pageID)
}

// heldViewsTable keeps views, of which one another block shows a database
// through is that block's, not the database's.
const heldViewsTable = "leafen_database_views"

// refuseHeldDatabaseRecords refuses a page's change that would write the
// records of a database being taken back from or to it.
func refuseHeldDatabaseRecords(app core.App, pageID string, operations []graphOperation) error {
	held, err := heldDatabasesOn(app, pageID)
	if err != nil || len(held) == 0 {
		return err
	}
	named := []string{}
	stored := map[string][]string{}
	note := func(table string, ids ...string) {
		for _, id := range ids {
			if id != "" {
				stored[table] = append(stored[table], id)
			}
		}
	}
	const (
		properties = "leafen_database_properties"
		rows       = "leafen_database_rows"
		edges      = "leafen_database_dependency_edges"
	)
	for _, operation := range operations {
		if value := operation.DataSource; value != nil {
			named = append(named, value.ID)
		}
		if value := operation.DataSourceDeletion; value != nil {
			named = append(named, value.ID)
		}
		if value := operation.Property; value != nil {
			named = append(named, value.DataSourceID)
			note(properties, value.ID)
		}
		if value := operation.PropertyDeletion; value != nil {
			note(properties, value.ID, value.RelatedProperty)
		}
		if value := operation.Row; value != nil {
			named = append(named, value.DataSourceID)
			note(rows, value.ID)
		}
		if value := operation.RowDeletion; value != nil {
			note(rows, value.ID)
		}
		if value := operation.View; value != nil {
			if value.ContainerID == "" {
				named = append(named, value.DataSourceID)
			}
			note(heldViewsTable, value.ID)
		}
		if value := operation.ViewUpdate; value != nil {
			note(heldViewsTable, value.View.ID, value.Base.ID)
		}
		if value := operation.ViewDeletion; value != nil {
			note(heldViewsTable, value.ID)
		}
		if value := operation.DependencyBinding; value != nil {
			named = append(named, value.DataSourceID)
		}
		if value := operation.DependencyEdge; value != nil {
			named = append(named, value.DataSourceID)
			note(edges, value.ID)
		}
		if value := operation.DependencyEdgeDeletion; value != nil {
			named = append(named, value.DataSourceID)
			note(edges, value.ID)
		}
	}
	for _, id := range named {
		if held[id] {
			return heldDatabaseError(pageID)
		}
	}
	return refuseHeldDatabaseStored(app, pageID, held, stored)
}

// refuseHeldDatabaseStored refuses a page's change of stored records, by
// their tables, where one is of a database being taken back.
func refuseHeldDatabaseStored(app core.App, pageID string, held map[string]bool, stored map[string][]string) error {
	if len(held) == 0 {
		return nil
	}
	sources, err := json.Marshal(slices.Sorted(maps.Keys(held)))
	if err != nil {
		return err
	}
	for table, ids := range stored {
		own := ""
		if table == heldViewsTable {
			own = " AND [[container_id]]=''"
		}
		encoded, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		var away int
		if err := app.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM {{` + table + `}}
			WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[data_source_id]] IN (SELECT [[value]] FROM json_each({:sources}))` + own + `)`).
			Bind(dbx.Params{"ids": string(encoded), "sources": string(sources)}).Row(&away); err != nil {
			return err
		} else if away != 0 {
			return heldDatabaseError(pageID)
		}
	}
	return nil
}

// heldDatabaseBlocksOn are the blocks of a page holding databases being
// taken back, and those data sources.
func heldDatabaseBlocksOn(app core.App, pageID string) (map[string]bool, map[string]bool, error) {
	held, err := heldDatabasesOn(app, pageID)
	if err != nil || len(held) == 0 {
		return nil, nil, err
	}
	sources, err := json.Marshal(slices.Sorted(maps.Keys(held)))
	if err != nil {
		return nil, nil, err
	}
	blocks := []string{}
	err = app.DB().NewQuery(`
		SELECT DISTINCT [[membership]].[[container_id]] FROM {{leafen_database_container_sources}} [[membership]]
		JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[id]]=[[membership]].[[container_id]]
		WHERE [[container]].[[page_id]]={:pageId} AND [[membership]].[[source_container_id]]=''
			AND [[membership]].[[data_source_id]] IN (SELECT [[value]] FROM json_each({:sources}))
	`).Bind(dbx.Params{"pageId": pageID, "sources": string(sources)}).Column(&blocks)
	return setOf(blocks), held, err
}

// heldDatabasesShownOn are the data sources being taken back that the page's
// blocks show, which take no change on a page that takes others: those the
// page's own hold names (busy, pageBusyDatabaseMovingBack), its own or linked,
// and those of other pages its linked databases show the reader — not one
// closed to them, whose block says so and nothing of a hold.
func heldDatabasesShownOn(app core.App, pageID, busy string, linked linkedDatabaseReadScope) ([]string, error) {
	others := workspaceExportSortedKeys(linked.heldApart)
	if busy != pageBusyDatabaseMovingBack {
		return others, nil
	}
	held, err := heldDatabasesOn(app, pageID)
	if err != nil || len(held) == 0 {
		return others, err
	}
	shown := []string{}
	err = app.DB().NewQuery(`
		SELECT DISTINCT [[membership]].[[data_source_id]] FROM {{leafen_database_container_sources}} [[membership]]
		JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[id]]=[[membership]].[[container_id]]
		WHERE [[container]].[[page_id]]={:pageId}
	`).Bind(dbx.Params{"pageId": pageID}).Column(&shown)
	shown = slices.DeleteFunc(shown, func(id string) bool { return !held[id] || linked.heldApart[id] != "" })
	return append(shown, others...), err
}

// applyStructuralGraphMutation writes a change of a page's blocks. The block
// holding a database being taken back is neither changed nor moved by it, no
// other takes that database, and it stands after the change where it did.
func applyStructuralGraphMutation(
	app core.App, doc *crdt.Doc, owner, workspaceID, pageID, actorID string, operations []graphOperation,
	appendOnly bool, explicitStartBlockIDs map[string]struct{}, placed ...*structuralPlacesNoted,
) (int, error) {
	blocks, err := refuseHeldDatabaseBlocks(app, pageID, operations)
	if err != nil {
		return 0, err
	}
	standing, err := heldBlocksStanding(doc, blocks)
	if err != nil {
		return 0, err
	}
	written, err := writeStructuralGraphMutation(
		app, doc, owner, workspaceID, pageID, actorID, operations, appendOnly, explicitStartBlockIDs, placed...,
	)
	if err != nil || len(standing) == 0 {
		return written, err
	}
	// Gone with a block above it, that one deleted.
	after, err := heldBlocksStanding(doc, blocks)
	if err == nil && len(after) < len(standing) {
		err = heldDatabaseError(pageID)
	}
	return written, err
}

// refuseHeldDatabaseBlocks refuses a change naming a block that holds a
// database being taken back, or giving another such a database; it answers
// those blocks.
func refuseHeldDatabaseBlocks(app core.App, pageID string, operations []graphOperation) (map[string]bool, error) {
	blocks, held, err := heldDatabaseBlocksOn(app, pageID)
	if err != nil || len(held) == 0 {
		return nil, err
	}
	for _, operation := range operations {
		if takesHeldDatabaseBlock(operation, blocks, held) {
			return nil, heldDatabaseError(pageID)
		}
	}
	return blocks, nil
}

// refuseHeldDatabaseChange refuses a change as sent that names a database
// being taken back, before what it asks is checked against the page, half of
// whose database may stand on the other.
func refuseHeldDatabaseChange(app core.App, pageID string, operations []graphOperation) error {
	if len(operations) == 0 {
		return nil
	}
	if err := refuseHeldDatabaseRecords(app, pageID, operations); err != nil {
		return err
	}
	_, err := refuseHeldDatabaseBlocks(app, pageID, operations)
	return err
}

func takesHeldDatabaseBlock(operation graphOperation, blocks, held map[string]bool) bool {
	id := ""
	switch {
	case operation.Block != nil:
		id = operation.Block.ID
		if operation.Block.Type == graphBlockTypeInlineDatabase {
			// One that doesn't parse is refused as the change is checked.
			if content, err := parseDatabaseContainerBlockContent(operation.Block.Content); err == nil {
				for _, sourceID := range content.ownDataSourceIDs() {
					if held[sourceID] {
						return true
					}
				}
			}
		}
	case operation.Move != nil:
		id = operation.Move.BlockID
	case operation.Deletion != nil:
		id = operation.Deletion.BlockID
	}
	return blocks[id]
}

// heldBlocksStanding are those of the blocks a page's document has, up to its top.
func heldBlocksStanding(doc *crdt.Doc, blocks map[string]bool) ([]string, error) {
	if len(blocks) == 0 || doc == nil {
		return nil, nil
	}
	metadata, err := structuralMetadata(doc)
	if err != nil {
		return nil, err
	}
	standing := []string{}
	for _, blockID := range slices.Sorted(maps.Keys(blocks)) {
		id, seen := blockID, 0
		for id != "" && seen <= len(metadata) {
			entry, exists := metadata[id]
			if !exists {
				break
			}
			id, seen = entry.ParentID, seen+1
		}
		if id == "" {
			standing = append(standing, blockID)
		}
	}
	return standing, nil
}
