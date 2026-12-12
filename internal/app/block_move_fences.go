package app

import (
	"encoding/json"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The pages a block move or copy holds while it runs (blockMoveActiveFenceSQL,
// block_move_turns.go), asked of one page, of several, or in a query.

// A move holds its pages till it has made the changes it lands with
// (blockMoveLandingSQL). What it writes then is its own: each of its writes
// is made in a transaction that names the move (landBlockMoveWithinItsHold),
// and the hold asked within it leaves that move out. The transaction that
// marks its blocks all there names it (holdBlockMoveLanding), with what it
// starts as it ends — the copies of the sub-pages a copy's blocks carried —
// and so does each change it lands with: the page of a line taken back, sent
// to the trash under the page the move holds, the page a line becomes there,
// the links where the lines stood. Every other hold stands, and every other
// writer's transaction is held.
var blockMoveLandingTransactions = struct {
	sync.Mutex
	byTransaction map[*core.TxAppInfo]string
}{byTransaction: map[*core.TxAppInfo]string{}}

// landBlockMoveWithinItsHold names the move whose own writes txApp's
// transaction makes as it lands, till the transaction ends.
func landBlockMoveWithinItsHold(txApp core.App, jobID string) {
	transaction := txApp.TxInfo()
	if transaction == nil {
		return
	}
	blockMoveLandingTransactions.Lock()
	_, known := blockMoveLandingTransactions.byTransaction[transaction]
	blockMoveLandingTransactions.byTransaction[transaction] = jobID
	blockMoveLandingTransactions.Unlock()
	if !known {
		transaction.OnComplete(func(error) error {
			blockMoveLandingTransactions.Lock()
			delete(blockMoveLandingTransactions.byTransaction, transaction)
			blockMoveLandingTransactions.Unlock()
			return nil
		})
	}
}

// holdBlockMoveLanding marks a move's or copy's blocks all there while its
// job still runs, which holds its pages till it has landed
// (blockMoveLandingSQL), and names it in this transaction: what it goes on to
// write here as it ends is its own, and passes that hold. Not named, a copy's
// sub-pages' copies it starts then were refused their place by its own hold,
// and each copied sub-page — a button draft's, a full-page database's line —
// stayed a link to the page it copies, with no word of it (2026-12-12).
func holdBlockMoveLanding(app core.App, job storedBlockMoveJob) error {
	now := time.Now().UTC().UnixMilli()
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_block_move_jobs}}
		SET [[phase]]='completed',[[revision]]=[[revision]]+1,
			[[updated_at]]={:updatedAt},[[completed_at]]={:updatedAt}
		WHERE [[job_id]]={:jobId} AND [[phase]]='moving'
	`).Bind(dbx.Params{"updatedAt": now, "jobId": job.ID}).Execute(); err != nil {
		return err
	}
	landBlockMoveWithinItsHold(app, job.ID)
	return nil
}

// blockMoveLandingWithin is the move whose own writes app's transaction
// makes as it lands, "" for none.
func blockMoveLandingWithin(app core.App) string {
	transaction := app.TxInfo()
	if transaction == nil {
		return ""
	}
	blockMoveLandingTransactions.Lock()
	defer blockMoveLandingTransactions.Unlock()
	return blockMoveLandingTransactions.byTransaction[transaction]
}

func blockMovePageFenceActive(app core.App, pageID string) (bool, error) {
	return blockMoveSetFenceActive(app, []string{pageID})
}

func blockMovePageUnfencedSQL(pageExpression string) string {
	return `NOT EXISTS (SELECT 1 FROM {{leafen_block_move_jobs}} [[move]] WHERE ` + blockMoveActiveFenceSQL("[[move]]") +
		` AND ([[move]].[[source_page_id]]=` + pageExpression + ` OR [[move]].[[destination_page_id]]=` + pageExpression + `))`
}

func blockMoveSetFenceActive(app core.App, pageIDs []string) (bool, error) {
	if len(pageIDs) == 0 {
		return false, nil
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return false, err
	}
	var active int
	err = app.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM {{leafen_block_move_jobs}} [[move]] WHERE ` + blockMoveActiveFenceSQL("[[move]]") +
		` AND [[move]].[[job_id]]!={:landing}` +
		` AND ([[move]].[[source_page_id]] IN (SELECT [[value]] FROM json_each({:pageIds}))` +
		` OR [[move]].[[destination_page_id]] IN (SELECT [[value]] FROM json_each({:pageIds}))))`).
		Bind(dbx.Params{"pageIds": string(encoded), "landing": blockMoveLandingWithin(app)}).Row(&active)
	return active != 0, err
}
