package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A block taken out of the trash comes back with its making: a line a
// person typed and one the API added, sent to the trash and brought back a
// minute or more later, read made when and by whom they first were, and
// last edited at the restore by the one restoring. A restore writes the entry's blocks
// as new ones, which named the one restoring as their maker, then.
// keepRestoredBlockTrashMakers gives them back who made them and when, as the
// trash entry kept them from their record (recordRecoverableBlockTrashMakers),
// or else as the page's history first has them — the rule a version's
// restore follows for a block it brings back (pageHistoryReturningMakers).
// Their last edit stays the restore's. Every restore of a trash entry runs it
// once its blocks are on the page again: the API's (in_trash false on a
// block, a database or a data source) and the trash window's. A database
// deleted in the editor keeps no maker in the trash; brought back under its
// own ID, it is made as the page's history first has it
// (keepRestoredBlockHistoryMaker).

// keepRestoredBlockTrashMakers gives the blocks of a trash entry, back on its
// page, who made them and when.
func keepRestoredBlockTrashMakers(app core.App, row storedRecoverableBlockTrash) error {
	snapshot, err := parseRecoverableBlockTrashSnapshot(row)
	if err != nil {
		return err
	}
	returning := make(map[string]pageBlockMaker, len(snapshot.Blocks))
	ids := make([]string, 0, len(snapshot.Blocks))
	for _, block := range snapshot.Blocks {
		returning[block.ID] = pageBlockMaker{ActorID: block.CreatedBy, At: block.Created}
		ids = append(ids, block.ID)
	}
	if err := pageHistoryFirstMakers(app, row.PageID, ids, returning); err != nil {
		return err
	}
	for _, id := range ids {
		if err := keepPageHistoryReturningMaker(app, row.PageID, id, returning[id]); err != nil {
			return err
		}
	}
	return nil
}

// settleRestoredBlockTrash ends a restore of a trash entry whose blocks are
// on the page again: they keep their making, and the entry goes, the widgets
// it kept coming back by actorID.
func settleRestoredBlockTrash(app core.App, row storedRecoverableBlockTrash, actorID string) error {
	if err := keepRestoredBlockTrashMakers(app, row); err != nil {
		return err
	}
	if err := deleteRecoverableBlockTrash(app, row.RootBlockID, row.PageID); err != nil {
		return err
	}
	if err := returnTrashedDashboardWidgets(app, row, actorID); err != nil {
		return err
	}
	return settleWaitingComments(app)
}

// keepRestoredBlockHistoryMaker gives a block brought back under its own ID,
// whose trash kept no maker, who made it and when as the page's history first
// has them.
func keepRestoredBlockHistoryMaker(app core.App, pageID, blockID string) error {
	returning := map[string]pageBlockMaker{blockID: {}}
	if err := pageHistoryFirstMakers(app, pageID, []string{blockID}, returning); err != nil {
		return err
	}
	return keepPageHistoryReturningMaker(app, pageID, blockID, returning[blockID])
}
