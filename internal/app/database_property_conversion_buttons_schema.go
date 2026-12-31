package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How far the buttons a changed property is set by are converted, and the
// buttons of a workspace found without reading its every block and property
// (loadStepButtons). What was made before is found by the server as it runs
// (databasePropertyConversionRunner), not as it starts.
const (
	stepButtonBlocksIndex     = "idx_leafen_blocks_buttons"
	stepButtonPropertiesIndex = "idx_leafen_database_properties_buttons"
)

func ensureNativePropertyConversionButtonsSchema(app core.App) error {
	for _, statement := range []string{
		`ALTER TABLE {{leafen_database_property_conversions}} ADD COLUMN [[buttons]] INTEGER NOT NULL DEFAULT 0 CHECK ([[buttons]] IN (0, 1, 2))`,
		`CREATE INDEX [[` + stepButtonBlocksIndex + `]] ON {{leafen_blocks}} ([[workspace_id]], [[page_id]], [[id]]) WHERE [[type]] = 'button'`,
		`CREATE INDEX [[` + stepButtonPropertiesIndex + `]] ON {{leafen_database_properties}} ([[workspace_id]], [[page_id]], [[id]]) WHERE [[type]] = 'button'`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativePropertyConversionButtonsSchema(app)
}

func validateNativePropertyConversionButtonsSchema(app core.App) error {
	var made int
	if err := app.DB().NewQuery(`SELECT (SELECT COUNT(*) FROM pragma_table_info('leafen_database_property_conversions') WHERE [[name]] = 'buttons' AND [[notnull]] = 1)
		+ (SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'index' AND [[name]] IN ({:blocks}, {:properties}))`).
		Bind(dbx.Params{"blocks": stepButtonBlocksIndex, "properties": stepButtonPropertiesIndex}).Row(&made); err != nil {
		return err
	}
	if made != 3 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
