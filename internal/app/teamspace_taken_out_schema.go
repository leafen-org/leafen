package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1071 keeps, on a teamspace's member, when another last took them out of it:
// 0 for one nobody did, or who left by themselves, and for a group, as those
// it took out with it have a row of their own (noteTakenOutWithGroups). It
// stays once they are in again, as an invite link made before that lets them
// in no more for it (workspace_taken_out.go).

const (
	nativeTeamspaceTakenOutVersion  = 1071
	nativeTeamspaceTakenOutChecksum = "3f51209c6a5b15d6d0a03053548038356d1f3922cb5265610bb4c5150f9a80ae"
)

func ensureNativeTeamspaceTakenOutSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_teamspace_members}} ADD COLUMN [[taken_out_at]] INTEGER NOT NULL DEFAULT 0
		CHECK ([[taken_out_at]] >= 0)`).Execute(); err != nil {
		return err
	}
	return validateNativeTeamspaceTakenOutSchema(app)
}

func validateNativeTeamspaceTakenOutSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_teamspace_members')
		WHERE [[name]] = 'taken_out_at' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
