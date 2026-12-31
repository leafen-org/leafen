package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// pageHistoryReceiptAt is a restore's or revert's receipt. Its number is
// the version history's frontier after the change, snapshotFrontier as the
// history list names it, which the next restore's or revert's baseRevision
// takes — apart from the page's revision (page.revision) the answer's page
// carries, a number of its own (2026-11-16, an agent calling every
// operation: a revert answered page.revision 0 beside receipt.revision 6).
// revision, its old name, still carries the same number for clients that
// read it.
func pageHistoryReceiptAt(requestID, versionID string, frontier int, duplicate bool) pageHistoryRestoreReceipt {
	return pageHistoryRestoreReceipt{
		RequestID: requestID, RestoredVersionID: versionID,
		SnapshotFrontier: frontier, Revision: frontier, Duplicate: duplicate,
	}
}

type storedPageHistoryRestoreReceipt struct {
	ActorID           string `db:"actor_id"`
	PageID            string `db:"page_id"`
	RequestID         string `db:"request_id"`
	RequestHash       string `db:"request_hash"`
	RestoredVersionID string `db:"restored_version_id"`
	Revision          int    `db:"revision"`
	CreatedAt         int64  `db:"created_at"`
}

func loadPageHistoryRestoreReceipt(
	app core.App, actorID, requestID string,
) (storedPageHistoryRestoreReceipt, error) {
	receipt := storedPageHistoryRestoreReceipt{}
	err := app.DB().NewQuery(`
		SELECT [[actor_id]],[[page_id]],[[request_id]],[[request_hash]],
			[[restored_version_id]],[[revision]],[[created_at]]
		FROM {{leafen_page_history_restore_receipts}}
		WHERE [[actor_id]]={:actorId} AND [[request_id]]={:requestId}
	`).Bind(dbx.Params{"actorId": actorID, "requestId": requestID}).One(&receipt)
	return receipt, err
}
