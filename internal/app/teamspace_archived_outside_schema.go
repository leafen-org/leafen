package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1077 keeps, on a teamspace, whether it goes on letting in the rest of its
// workspace, as it did, while it is archived (teamspace_archived_outside.go).
// One archived before is left shut to them, as archiving shut it then, until
// someone who may says otherwise.

const nativeTeamspaceArchivedOutsideChecksum = "cf5b2effa0dfe452ea17da539bcd89cb3a359a58e1a855a8fd6c52da20ab96c4"

func ensureNativeTeamspaceArchivedOutsideSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_teamspaces}} ADD COLUMN [[archived_outside]] INTEGER NOT NULL DEFAULT 0
		CHECK ([[archived_outside]] IN (0, 1, 2))`).Execute(); err != nil {
		return err
	}
	return validateNativeTeamspaceArchivedOutsideSchema(app)
}

func validateNativeTeamspaceArchivedOutsideSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_teamspaces')
		WHERE [[name]] = 'archived_outside' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
