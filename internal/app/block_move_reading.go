package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move or copy of blocks closes both its pages while it runs
// (block_move_fences.go), for reading too: part of the blocks stand on one
// page and part on the other, and whatever takes a page as whole — an export,
// a search, an agent, a page read again as it changes — would take that for
// what the page says. For a few lines it lasts a moment. For tens of thousands
// it lasts minutes, and someone who opened either page then saw no title and
// none of the words that were there all along.
//
// So a reader who opens the page to show it, and shows with it that its blocks
// are on their way (pageBlocksMoving), asks for it as it stands, under=moving
// on the reads that open one — its record's, its content's, its words' where
// they are read apart, a database item's page's — and reads it as one a held
// way back holds is read (undo_hold_reading.go): to view, whatever their role
// apart from the move. Nobody else is given a page half there, and nothing is
// written by it: it is asked of a read snapshot alone. A database's items are
// held with the page it is on, none of theirs on its way, and open so too.

// readUnderBlockMove opens a read snapshot to pages whose blocks are being
// moved, before its first decision. A read inside a transaction stays as it was.
func readUnderBlockMove(app core.App) {
	if snapshot, ok := app.(*readSnapshotApp); ok {
		snapshot.underBlockMove = true
	}
}

// holdOpenToRead says a hold leaves its page open to what app reads.
func holdOpenToRead(app core.App, busy string) bool {
	if pageHoldLeavesReading(busy) {
		return true
	}
	snapshot, ok := app.(*readSnapshotApp)
	return ok && snapshot.underBlockMove && busy == pageBusyMoving
}

// pageBlocksMovingOn is how far the move or copy holding a page has come, or,
// for a database's item, the page it is held with; nil where none does. The
// first of them, where a copy's sub-pages hold it beside another.
func pageBlocksMovingOn(app core.App, pageID string) (*pageBlocksMoving, error) {
	moving, err := blocksMovingOn(app, pageID)
	if err != nil || moving != nil {
		return moving, err
	}
	page, err := findRecordRemembered(app, pagesCollection, pageID)
	if err != nil || !isDatabaseRowPageRecord(page) {
		return nil, refusedUnlessStorage(nil, err)
	}
	aboveID, err := databaseRowPageAbove(app, page)
	if err != nil {
		return nil, refusedUnlessStorage(nil, err)
	}
	return pageBlocksMovingOn(app, aboveID)
}

func blocksMovingOn(app core.App, pageID string) (*pageBlocksMoving, error) {
	jobID := ""
	err := app.DB().NewQuery(`
		SELECT [[move]].[[job_id]] FROM {{leafen_block_move_jobs}} [[move]] WHERE ` + blockMoveActiveFenceSQL("[[move]]") + `
			AND ([[move]].[[source_page_id]]={:pageId} OR [[move]].[[destination_page_id]]={:pageId})
		ORDER BY [[move]].[[created_at]],[[move]].[[job_id]] LIMIT 1
	`).Bind(dbx.Params{"pageId": pageID}).Row(&jobID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	job, err := loadBlockMoveJobByID(app, jobID, "")
	if err != nil {
		return nil, err
	}
	percent, err := blockMovePercent(app, job)
	return &pageBlocksMoving{
		Percent: percent, Copying: job.Operation == blockMoveOperationCopy, GoingBack: job.Phase == blockMovePhaseRollingBack,
	}, err
}

// blockMovePercent is how much of a move or copy stands where it goes: its
// blocks, and the parts of the databases they hold, which go before them. None
// while it still counts them; short of whole till it is answered done; and less
// and less as it is taken back.
func blockMovePercent(app core.App, job storedBlockMoveJob) (int, error) {
	if job.Phase == blockMovePhaseDiscovering {
		return 0, nil
	}
	if job.Phase == blockMovePhaseCompleted {
		if job.Status == durableJobStatusCompleted {
			return 100, nil
		}
		return 99, nil
	}
	parts := struct {
		Found int `db:"found"`
		Moved int `db:"moved"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) AS [[found]],COALESCE(SUM([[moved]]),0) AS [[moved]]
		FROM {{leafen_block_move_database_items}} WHERE [[job_id]]={:jobId}
	`).Bind(dbx.Params{"jobId": job.ID}).One(&parts); err != nil {
		return 0, err
	}
	found := parts.Found + job.DiscoveredCount
	if found == 0 {
		return 0, nil
	}
	return min(99, max(0, parts.Moved+job.MovedCount)*100/found), nil
}
