package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 955 keeps, beside a batch import's job, where the batch turned
// mentions of its files that didn't come in into their words
// (workspace_import_batch_unlinked.go): a row each, written in the same
// change as the words, read back in order when the same files are chosen
// again, and gone with the job.

const workspaceImportBatchUnlinkedTable = "leafen_workspace_import_batch_unlinked"

func ensureNativeWorkspaceImportBatchUnlinkedSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{leafen_workspace_import_batch_unlinked}} (
			[[job_id]] TEXT NOT NULL,
			[[seq]] INTEGER NOT NULL CHECK ([[seq]] > 0),
			[[record_json]] TEXT NOT NULL CHECK (json_valid([[record_json]])),
			PRIMARY KEY ([[job_id]], [[seq]])
		)`,
		`CREATE TRIGGER [[leafen_workspace_import_batch_unlinked_job_delete]]
		AFTER DELETE ON {{leafen_jobs}} BEGIN
			DELETE FROM {{leafen_workspace_import_batch_unlinked}} WHERE [[job_id]] = OLD.[[id]];
		END`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeWorkspaceImportBatchUnlinkedSchema(app)
}

func validateNativeWorkspaceImportBatchUnlinkedSchema(app core.App) error {
	var columns, triggers int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_workspace_import_batch_unlinked')
		WHERE [[notnull]] = 1 AND [[name]] IN ('job_id', 'seq', 'record_json')`).Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger'
		AND [[name]] = 'leafen_workspace_import_batch_unlinked_job_delete'`).Row(&triggers); err != nil {
		return err
	}
	if columns != 3 || triggers != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
