package app

import (
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What is in the trash past its time goes a few at a time, each kind in its
// turn (block_trash_retention_runner.go). One that fails to go rests alone
// (runner_item_rests.go), and the others go: in one transaction with them, a
// single one that always failed kept every other, of every kind, in the
// trash past its days for as long as the server ran.

// trashRetentionRests are the items of the trash that failed to go, each by
// its kind and ID.
func trashRetentionRests(app core.App) *itemRests {
	return runnerItemRests(app, "trash retention", trashRetentionItemRest)
}

const (
	trashRetentionItemRest = time.Minute

	trashRetentionBlock      = "block"
	trashRetentionRow        = "row"
	trashRetentionTemplate   = "template"
	trashRetentionRowContent = "row-content"
)

// trashRetentionLeftOut is the condition that leaves the resting items of a
// kind out of a query by column, their ID's.
func trashRetentionLeftOut(app core.App, kind, column string, params dbx.Params) string {
	return trashRetentionRests(app).leavesOut(itemRestKeySQL("'"+kind+"'", column), params, time.Now())
}

// retireTrashItem has one item of the trash go, in a transaction of its own
// unless app's is one. One that fails rests; the error is the store's, busy
// or unavailable, or a failure in a transaction it isn't alone in.
func retireTrashItem(app core.App, kind, id string, retire func(core.App) error) error {
	rests, key := trashRetentionRests(app), itemRestKey(kind, id)
	err := runGuardedTransaction(app, "trash retention", retire)
	if err == nil {
		rests.done(key)
		return nil
	}
	if !rests.failed(key, err, time.Now()) || app.TxInfo() != nil {
		return err
	}
	logDurableJobDiagnostic(app, errorCodeJobRunnerFailed, newDiagnosticReference(), "", "block-trash.retention", kind, err)
	return nil
}

func purgeExpiredRecoverableBlockTrash(app core.App, now int64) error {
	_, err := purgeExpiredRecoverableBlockTrashSlice(app, now)
	return err
}

// purgeExpiredRecoverableBlockTrashSlice deletes blocks past their days in
// the trash, a database's alone or else a window of others together, and how
// many went. Where they fail together, outside a transaction of its
// caller's, each goes alone.
func purgeExpiredRecoverableBlockTrashSlice(app core.App, now int64) (int64, error) {
	databaseRoot, found, err := databaseContainerTrashRootDue(app, now)
	if err != nil {
		return 0, err
	}
	if found {
		return 1, retireTrashItem(app, trashRetentionBlock, databaseRoot, func(txApp core.App) error {
			if err := deleteRecoverableDatabaseContainerTrashProjections(txApp, databaseRoot); err != nil {
				return err
			}
			return purgeRecoverableBlockTrashRoots(txApp, []string{databaseRoot})
		})
	}
	roots := []string{}
	params := dbx.Params{"now": now, "limit": recoverableBlockTrashPurgeSize}
	// A block on a page a legal hold keeps stays in the trash while it does.
	if err := app.DB().NewQuery(`
		SELECT [[root_block_id]] FROM {{leafen_block_trash_tombstones}}
		WHERE [[expires_at]] <= {:now} AND NOT EXISTS (
			SELECT 1 FROM {{leafen_database_container_trash}} AS [[database_trash]]
			WHERE [[database_trash]].[[root_block_id]]={{leafen_block_trash_tombstones}}.[[root_block_id]]
		) AND NOT ` + legalHoldRetainsPageSQL(
		"{{leafen_block_trash_tombstones}}.[[page_id]]", "{{leafen_block_trash_tombstones}}.[[workspace_id]]",
	) + trashRetentionLeftOut(app, trashRetentionBlock, "[[root_block_id]]", params) + `
		ORDER BY [[expires_at]],[[root_block_id]] LIMIT {:limit}
	`).Bind(params).Column(&roots); err != nil || len(roots) == 0 {
		return 0, err
	}
	err = runGuardedTransaction(app, "trash retention", func(txApp core.App) error {
		return purgeRecoverableBlockTrashRoots(txApp, roots)
	})
	if err == nil || storePassing(err) || app.TxInfo() != nil {
		return int64(len(roots)), err
	}
	for _, root := range roots {
		if err := retireTrashItem(app, trashRetentionBlock, root, func(txApp core.App) error {
			return purgeRecoverableBlockTrashRoots(txApp, []string{root})
		}); err != nil {
			return 0, err
		}
	}
	return int64(len(roots)), nil
}

// purgeRecoverableBlockTrashRoots deletes blocks from the trash for good, and
// lets go of the files they held.
func purgeRecoverableBlockTrashRoots(app core.App, roots []string) error {
	encoded, err := json.Marshal(roots)
	if err != nil {
		return err
	}
	params := dbx.Params{"roots": string(encoded), "ownerKind": productFileReferenceOwnerBlockTrash}
	affected := []struct {
		WorkspaceID string `db:"workspace_id"`
		FileID      string `db:"file_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[reference]].[[workspace_id]],[[reference]].[[file_id]]
		FROM {{leafen_block_trash_tombstones}} AS [[expired]]
		JOIN {{leafen_file_references}} AS [[reference]]
			ON [[reference]].[[workspace_id]]=[[expired]].[[workspace_id]]
			AND [[reference]].[[page_id]]=[[expired]].[[page_id]]
			AND [[reference]].[[owner_kind]]={:ownerKind}
			AND [[reference]].[[owner_id]]=[[expired]].[[root_block_id]]
		WHERE [[expired]].[[root_block_id]] IN (SELECT [[value]] FROM json_each({:roots}))
	`).Bind(params).All(&affected); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_block_trash_tombstones}} WHERE [[root_block_id]] IN (SELECT [[value]] FROM json_each({:roots}))
	`).Bind(params).Execute(); err != nil {
		return err
	}
	byWorkspace := map[string][]string{}
	for _, reference := range affected {
		byWorkspace[reference.WorkspaceID] = append(byWorkspace[reference.WorkspaceID], reference.FileID)
	}
	var failed error
	for workspaceID, fileIDs := range byWorkspace {
		failed = errors.Join(failed, reconcileProductFileReferenceLifecycle(app, workspaceID, fileIDs))
	}
	return failed
}
