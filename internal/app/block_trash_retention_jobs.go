package app

import (
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database the trash of blocks holds waits for its retention deletion in
// jobs the trash admits, one for each of its sources, named by their request
// (databaseContainerTrashRetentionRequestID): "block-trash-retention:", the
// trashed blocks' root, ":" and the rest. Every place that finds the jobs
// of a root — the tombstone's trigger when the blocks come back or go for
// good, the end of a retention deletion, a legal hold putting them off, a
// deletion for good bringing them forward — finds them by that start of
// their request. Told by instr(), which no index serves, each read every
// pending deletion job on the server, in the writer's transaction; told as
// the range of requests that start so, an index of the pending jobs'
// requests (981) reads the root's own. The index keys the status before
// the request, so a database without statistics yet takes it too over the
// index of the jobs ready to run, which keys the status alone.

const (
	nativeBlockTrashRetentionJobsVersion = 981
	nativeBlockTrashRetentionJobsName    = "native_block_trash_retention_jobs"
	blockTrashRetentionJobsIndex         = "idx_leafen_database_mutation_jobs_pending_request"
	blockTrashRetentionTombstoneTrigger  = "leafen_database_container_trash_tombstone_delete"
)

// blockTrashRetentionJobsSQL says a deletion job is a pending retention job
// of the trashed blocks under root, a SQL expression: its request starts
// with "block-trash-retention:<root>:", which in the text's byte order is a
// request from that start up to, not taking, the same start ending in ";"
// (the byte after ":").
func blockTrashRetentionJobsSQL(root string) string {
	return `[[status]] = 'pending'
		AND [[request_id]] >= 'block-trash-retention:' || ` + root + ` || ':'
		AND [[request_id]] < 'block-trash-retention:' || ` + root + ` || ';'`
}

// blockTrashRetentionTombstoneTriggerSQL is the trigger that drops a root's
// retention jobs and its databases' trash when its tombstone goes.
func blockTrashRetentionTombstoneTriggerSQL() string {
	return `CREATE TRIGGER [[` + blockTrashRetentionTombstoneTrigger + `]]
		AFTER DELETE ON {{leafen_block_trash_tombstones}}
		BEGIN
			DELETE FROM {{leafen_database_mutation_jobs}}
			WHERE ` + blockTrashRetentionJobsSQL("OLD.[[root_block_id]]") + `;
			DELETE FROM {{leafen_database_container_trash}}
			WHERE [[root_block_id]] = OLD.[[root_block_id]];
		END`
}

// ensureNativeBlockTrashRetentionJobsSchema indexes the pending deletion
// jobs by their request and makes the tombstone's trigger again, finding
// the jobs by that range.
func ensureNativeBlockTrashRetentionJobsSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE INDEX IF NOT EXISTS [[` + blockTrashRetentionJobsIndex + `]]
			ON {{leafen_database_mutation_jobs}} ([[status]], [[request_id]]) WHERE [[status]] = 'pending'`,
		`DROP TRIGGER IF EXISTS [[` + blockTrashRetentionTombstoneTrigger + `]]`,
		blockTrashRetentionTombstoneTriggerSQL(),
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeBlockTrashRetentionJobsSchema(app)
}

func validateNativeBlockTrashRetentionJobsSchema(app core.App) error {
	var index string
	if err := app.DB().NewQuery(`SELECT [[sql]] FROM [[sqlite_master]] WHERE [[type]] = 'index' AND [[name]] = {:name}`).
		Bind(dbx.Params{"name": blockTrashRetentionJobsIndex}).Row(&index); err != nil {
		return fmt.Errorf("%s: index %s: %w", errorCodeSchemaMigrationHistoryInvalid, blockTrashRetentionJobsIndex, err)
	}
	if !strings.Contains(index, "(`status`, `request_id`)") {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": index " + blockTrashRetentionJobsIndex + " doesn't key the requests")
	}
	var body string
	if err := app.DB().NewQuery(`SELECT [[sql]] FROM [[sqlite_master]] WHERE [[type]] = 'trigger' AND [[name]] = {:name}`).
		Bind(dbx.Params{"name": blockTrashRetentionTombstoneTrigger}).Row(&body); err != nil {
		return fmt.Errorf("%s: trigger %s: %w", errorCodeSchemaMigrationHistoryInvalid, blockTrashRetentionTombstoneTrigger, err)
	}
	if strings.Contains(body, "instr(") || !strings.Contains(body, "`request_id` >=") ||
		!strings.Contains(body, "`leafen_database_container_trash`") {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": trigger " + blockTrashRetentionTombstoneTrigger +
			" doesn't find a root's retention jobs by their requests' range")
	}
	return nil
}
