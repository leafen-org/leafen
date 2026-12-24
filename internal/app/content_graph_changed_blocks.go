package app

import (
	"maps"
	"slices"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A change of a page's blocks alone — a line made, moved or taken away, with
// its text — says so in its stored receipt (graphChangedParts.PageBlocks): a
// reader of the page behind it reads its blocks again, not its whole graph,
// and a page showing only rows of its databases (a linked view, a relation's
// target) reads nothing for it. Before, such a change said nothing, and on a
// page holding a database of 5,000 rows each page linking that database read
// its 51 windows again, some 7 seconds on a NAS-class server, for one
// paragraph added (2026-11-25). A change that makes, turns, moves or takes
// away a block holding a database — whose container is that block, its
// place the block's — changes the page's databases with it, and says
// nothing.
//
// Such a change names the blocks it wrote or took away, with those whose
// place it shifted (graphChangedBlockIDs), and a reader taking its changed
// blocks alone (blocks=changed) reads those: on a page of more blocks than a
// read holds, each paragraph another person added had every open copy of
// the page read all its blocks again — 31 windows, about 1 MB, for a page
// of 30,000 lines, some 5 seconds on a NAS-class server (2026-12-17).

// maxGraphChangedBlocks is the most blocks a page reads with its changes;
// more read the whole graph.
const maxGraphChangedBlocks = 1000

// graphBlocksTaken is how a reader of a page's changes takes its blocks: not
// at all (a change of them has the page read whole), all of them again, or
// those the changes named alone where they named them.
type graphBlocksTaken int

const (
	graphBlocksNotTaken graphBlocksTaken = iota
	graphBlocksTakenWhole
	graphBlocksTakenChanged
)

// graphChangedBlockIDs is the blocks a change of a page's blocks alone named
// or changed beside them — the blocks it shifted, those it took away under
// one it deleted (`deltas`, as its history keeps them), the siblings whose
// places it wrote again (`placedAgain`) —, sorted; none when its blocks'
// changes weren't followed (no deltas) or name too many, as when a long
// parent's blocks were all numbered again.
func graphChangedBlockIDs(operations []graphOperation, deltas []pageHistoryGraphDelta, placedAgain []string) []string {
	if deltas == nil {
		return nil
	}
	named := map[string]struct{}{}
	for _, operation := range operations {
		switch {
		case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil:
			named[operation.Block.ID] = struct{}{}
		case operation.Kind == graphOperationKindMoveBlock && operation.Move != nil:
			named[operation.Move.BlockID] = struct{}{}
		case operation.Kind == graphOperationKindDeleteBlock && operation.Deletion != nil:
			named[operation.Deletion.BlockID] = struct{}{}
		}
	}
	for _, delta := range deltas {
		named[delta.BlockID] = struct{}{}
	}
	for _, id := range placedAgain {
		named[id] = struct{}{}
	}
	if len(named) == 0 || len(named) > maxGraphChangedBlocks {
		return nil
	}
	ids := make([]string, 0, len(named))
	for id := range named {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// gatherBlocks takes in the blocks one change of several named (`seen`, those
// so far); one that changed the page's blocks naming none, or more named in
// all than a read of changes holds, has them read whole.
func (gathered *graphChangedParts) gatherBlocks(stored graphChangedParts, seen map[string]struct{}) {
	if !stored.PageBlocks || gathered.wholeBlocks {
		return
	}
	if len(stored.OnlyBlocks) == 0 {
		gathered.wholeBlocks, gathered.OnlyBlocks = true, nil
		return
	}
	for _, id := range stored.OnlyBlocks {
		if _, known := seen[id]; !known {
			seen[id] = struct{}{}
			gathered.OnlyBlocks = append(gathered.OnlyBlocks, id)
		}
	}
	if len(gathered.OnlyBlocks) > maxGraphChangedBlocks {
		gathered.wholeBlocks, gathered.OnlyBlocks = true, nil
	}
}

// graphBlocksGone is the blocks named that a read of them didn't find: taken
// away, or moved to another page.
func graphBlocksGone(named []string, read map[string]struct{}) []string {
	gone := []string{}
	for _, id := range named {
		if _, found := read[id]; !found {
			gone = append(gone, id)
		}
	}
	return gone
}

// graphBlockReachesPastPage tells a block type whose block holds a database
// or another page's synced copies: a change to it changes more than the
// page's blocks.
func graphBlockReachesPastPage(blockType string) bool {
	switch blockType {
	case graphBlockTypeInlineDatabase, graphBlockTypeChildDatabase, graphBlockTypeSyncedBlock:
		return true
	}
	return false
}

// graphBlockChangeKeepsDatabases tells an operation on one of the page's
// blocks that, made as it asks, holds no database and brings back no page:
// a database's block, a synced block's copies and a page turned back into a
// block reach past the page's blocks.
func graphBlockChangeKeepsDatabases(operation graphOperation) bool {
	switch {
	case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil:
		return !graphBlockReachesPastPage(operation.Block.Type) && !operation.Block.RestorePageConversion
	case operation.Kind == graphOperationKindMoveBlock && operation.Move != nil:
		return true
	case operation.Kind == graphOperationKindDeleteBlock && operation.Deletion != nil:
		return true
	}
	return false
}

// graphBlocksHoldDatabases tells a change of blocks that named a block
// holding one of the page's databases as it was before it (`before`), or
// took one away under a block it deleted (`deltas`, the blocks it changed).
func graphBlocksHoldDatabases(before *pageHistoryDatabaseCapture, operations []graphOperation, deltas []pageHistoryGraphDelta) bool {
	if before == nil {
		return true
	}
	held := func(id string) bool {
		_, container := before.containerBlocks[id]
		return container
	}
	for _, operation := range operations {
		switch {
		case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil && held(operation.Block.ID),
			operation.Kind == graphOperationKindMoveBlock && operation.Move != nil && held(operation.Move.BlockID),
			operation.Kind == graphOperationKindDeleteBlock && operation.Deletion != nil && held(operation.Deletion.BlockID):
			return true
		}
	}
	for _, delta := range deltas {
		if delta.Deleted && held(delta.BlockID) {
			return true
		}
	}
	return false
}

// pageDatabaseContainerBlocks is the blocks holding the page's database
// containers, in the trash or not: each container's block, which is also its
// ID.
func pageDatabaseContainerBlocks(app core.App, owner, pageID string) (map[string]struct{}, error) {
	stored := []struct {
		ID      string `db:"id"`
		BlockID string `db:"block_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[block_id]] FROM {{leafen_database_containers}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId}
	`).Bind(dbx.Params{"owner": owner, "pageId": pageID}).All(&stored); err != nil {
		return nil, err
	}
	blocks := make(map[string]struct{}, 2*len(stored))
	for _, container := range stored {
		blocks[container.ID] = struct{}{}
		blocks[container.BlockID] = struct{}{}
	}
	return blocks, nil
}

// serverBlocksNoted gathers the blocks a change the server makes to a page
// writes, takes away or places again, for its receipt to name them as a
// person's change names its own (graphChangedBlockIDs). Before, the server's
// own changes said only that the page's blocks changed, or nothing: on a page
// of 30,000 lines each window of a move or a copy, each sub-page made in it
// and each line an automation added had every open copy of the page read all
// its blocks again — 31 windows, about 1 MB, 5–6 seconds on a NAS-class
// server (2026-12-17).
type serverBlocksNoted struct {
	ids map[string]struct{}
	// reachesPastPage tells that one of them holds a database or another
	// page's synced copies (graphBlockReachesPastPage): the change says
	// nothing of what it changed.
	reachesPastPage bool
}

func (noted *serverBlocksNoted) add(blockIDs ...string) {
	if noted.ids == nil {
		noted.ids = map[string]struct{}{}
	}
	for _, id := range blockIDs {
		noted.ids[id] = struct{}{}
	}
}

// parts is what the change says of itself: the page's blocks alone, named
// while they are no more than a read of changes holds, or nothing.
func (noted *serverBlocksNoted) parts() graphChangedParts {
	if noted.reachesPastPage || len(noted.ids) == 0 {
		return graphChangedParts{}
	}
	parts := graphChangedParts{PageBlocks: true}
	if len(noted.ids) <= maxGraphChangedBlocks {
		parts.OnlyBlocks = slices.Sorted(maps.Keys(noted.ids))
	}
	return parts
}

// changeServerBlocks makes a change of the server's to a page's blocks in
// its batch and notes there the blocks it wrote, took away and placed again,
// which the batch's save names (saveServerStructuralBatch). It answers them
// as the page's history keeps them, none for a page whose history hasn't
// begun.
func changeServerBlocks(
	app core.App, batch *structuralMutationBatch,
	ownerID, workspaceID, pageID, actorID string,
	operations []graphOperation, starts map[string]struct{},
) (*pageHistoryGraphCapture, error) {
	started, err := pageHistoryStarted(app, pageID)
	if err != nil {
		return nil, err
	}
	placed := &structuralPlacesNoted{}
	capture, err := beginPageHistoryGraphCapture(batch.doc, operations, placed)
	if err != nil {
		return nil, err
	}
	if _, err := applyStructuralGraphMutation(
		app, batch.doc, ownerID, workspaceID, pageID, actorID, operations, false, starts, placed,
	); err != nil {
		return nil, err
	}
	batch.blocks.add(placed.ids...)
	batch.blocks.add(slices.Collect(maps.Keys(capture.changedIDs))...)
	batch.blocks.add(slices.Collect(maps.Keys(capture.deletedIDs))...)
	batch.blocks.reachesPastPage = batch.blocks.reachesPastPage || capture.reachesPastPage
	if !started {
		return nil, nil
	}
	return capture, nil
}

// recordServerGraphBlocksChange records a change the server made to a page's
// blocks alone (saveServerStructuralBatch) — a sub-page's block placed or
// taken away, a wiki's link, a block moved to its page's end — naming the
// blocks its batch noted, so a page behind it reads those and a page linking
// its databases nothing; one that noted none says nothing.
func recordServerGraphBlocksChange(
	app core.App,
	ownerID, pageID, mutationID string,
	update []byte,
	blocks *serverBlocksNoted,
) error {
	return recordServerGraphChangeReceipt(app, ownerID, pageID, mutationID, update, storedGraphMutationReceipt{
		graphMutationCounts: graphMutationCounts{Blocks: 1},
		graphChangedParts:   blocks.parts(),
	})
}
