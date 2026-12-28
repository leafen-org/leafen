package app

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A source database whose block is in the trash (database_container_trash.go)
// goes by its retention deletion: a job for each of its sources, admitted with
// it and due when its days there end. Those days end, as every database's,
// in the 30 days a deletion for good keeps (database_deletion_hold.go): the
// first of its jobs found due takes them, rather than deleting it, and its
// jobs wait out the hold. One mark on its trash, hold_ended_at, says the
// hold is over and its retention deletes it now: the hold's end sets it
// (deleteTrashedDatabaseContainerForever), so the jobs then due go on — the
// hold itself is gone once it ends, and without the mark they would take it
// again. It went at once when its days were up before, with the pages under
// its items, and never showed in the workspace owner's list (and went so
// under a legal hold too). A legal hold on its page keeps it in the trash,
// its time there running on a day at a time, as a page stays there.
// One inside another block in the trash, which the trash lists as no
// database, still goes with that block's retention.

// trashedSourceDatabaseRetention is what a due retention job of a source
// database in the trash finds of it.
type trashedSourceDatabaseRetention struct {
	Listed   bool  `db:"listed"`
	Released bool  `db:"released"`
	Legal    bool  `db:"legal"`
	PurgeAt  int64 `db:"purge_at"`
	HoldSeen bool  `db:"hold_seen"`
}

// trashedSourceDatabaseRetentionWaits says whether a due retention job of
// the source database in the trash rootBlockID waits rather than deleting:
// in its 30 days after a deletion for good it waits for their end, kept by
// a legal hold it stays in the trash a day more, and with its days there
// over it takes those 30 days now, as actorID. Its jobs wait together; one
// whose hold is over goes on.
func trashedSourceDatabaseRetentionWaits(app core.App, rootBlockID, actorID string, now int64) (bool, error) {
	legal, err := trashedDatabaseLegalHoldSQL(app, "[[tombstone]].[[page_id]]", "[[tombstone]].[[workspace_id]]",
		`(SELECT json_group_array([[member]].[[data_source_id]]) FROM {{leafen_database_container_trash}} AS [[going]]
			JOIN {{leafen_database_container_sources}} AS [[member]] ON [[member]].[[container_id]] = [[going]].[[container_id]]
				AND [[member]].[[source_container_id]] = ''
			WHERE [[going]].[[root_block_id]] = {:root} AND [[going]].[[kind]] = 'source')`)
	if err != nil {
		return false, err
	}
	found := trashedSourceDatabaseRetention{}
	err = app.DB().NewQuery(`
		SELECT MAX([[trash]].[[container_id]] = [[trash]].[[root_block_id]] AND [[trash]].[[kind]] = 'source') AS [[listed]],
			MAX([[trash]].[[hold_ended_at]] > 0) AS [[released]],
			` + legal + ` AS [[legal]],
			COALESCE([[kept]].[[purge_at]], 0) AS [[purge_at]], [[kept]].[[page_id]] IS NOT NULL AS [[hold_seen]]
		FROM {{leafen_database_container_trash}} AS [[trash]]
		JOIN {{leafen_block_trash_tombstones}} AS [[tombstone]] ON [[tombstone]].[[root_block_id]] = [[trash]].[[root_block_id]]
		LEFT JOIN {{leafen_page_deletion_holds}} AS [[kept]] ON [[kept]].[[page_id]] = [[trash]].[[root_block_id]]
		WHERE [[trash]].[[root_block_id]] = {:root}
		GROUP BY [[trash]].[[root_block_id]]
	`).Bind(dbx.Params{"root": rootBlockID}).One(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil || found.Released {
		return false, err
	}
	retry := now + pageTrashRetentionHoldRetry.Milliseconds()
	if !found.Listed {
		// One in the trash inside another block takes no 30 days, but a legal
		// hold keeps it as one listed: it went under any hold (2026-12-28).
		if found.Legal {
			return true, waitTrashedSourceDatabaseRetention(app, rootBlockID, retry, now)
		}
		return false, nil
	}
	switch {
	case found.HoldSeen:
		// The hold's end makes its jobs due (deleteTrashedDatabaseContainerForever).
		return true, waitTrashedSourceDatabaseRetention(app, rootBlockID, max(found.PurgeAt, retry), now)
	case found.Legal:
		// It stays in the trash, its time there running a day on.
		database, err := loadHeldDatabase(app, rootBlockID)
		if err != nil {
			return true, err
		}
		return true, setTrashedDatabaseExpiry(app, database, retry)
	}
	return true, holdTrashedDatabase(app, rootBlockID, actorID, pageTrashRetentionRequestPrefix+rootBlockID)
}

// waitTrashedSourceDatabaseRetention puts off the retention jobs of a source
// database in the trash until notBefore.
func waitTrashedSourceDatabaseRetention(app core.App, rootBlockID string, notBefore, now int64) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_database_mutation_jobs}} SET [[not_before]] = {:notBefore}, [[updated_at]] = {:now}
		WHERE ` + blockTrashRetentionJobsSQL("{:root}") + `
	`).Bind(dbx.Params{"notBefore": notBefore, "now": now, "root": rootBlockID}).Execute()
	return err
}

// ensureTrashedDatabaseHoldEnd adds the mark. A source database whose
// retention had begun deleting it when the mark arrived goes on, as it
// would have: it has no hold to take.
func ensureTrashedDatabaseHoldEnd(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_database_container_trash}}
		ADD COLUMN [[hold_ended_at]] INTEGER NOT NULL DEFAULT 0 CHECK ([[hold_ended_at]] >= 0)`).Execute(); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_database_container_trash}} SET [[hold_ended_at]] = {:now}
		WHERE EXISTS (SELECT 1 FROM {{leafen_database_mutation_jobs}} AS [[begun]]
			WHERE instr([[begun]].[[request_id]], 'block-trash-retention:' || {{leafen_database_container_trash}}.[[root_block_id]] || ':') = 1
				AND ([[begun]].[[status]] != 'pending' OR [[begun]].[[revision]] > 1))
	`).Bind(dbx.Params{"now": time.Now().UTC().UnixMilli()}).Execute(); err != nil {
		return err
	}
	return validateTrashedDatabaseHoldEnd(app)
}

// validateTrashedDatabaseHoldEnd is its check: the mark is there.
func validateTrashedDatabaseHoldEnd(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_database_container_trash')
		WHERE [[name]] = 'hold_ended_at' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return fmt.Errorf("trashed database hold end: the trash of databases has no hold_ended_at")
	}
	return nil
}
