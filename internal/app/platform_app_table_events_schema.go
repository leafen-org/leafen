package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The changes the platform's apps asked to hear of in their places, waiting
// to be handed to them (platform_app_table_events.go): a row a change, gone
// once it is handed or its last try failed. In every build: a server
// without apps keeps the table its data has.

const platformAppEventsTable = "leafen_platform_app_events"

var platformAppEventsSchema = []string{
	`CREATE TABLE IF NOT EXISTS {{leafen_platform_app_events}} (
		[[id]] TEXT PRIMARY KEY NOT NULL,
		[[app_id]] TEXT NOT NULL,
		[[rule]] TEXT NOT NULL,
		[[topic]] TEXT NOT NULL,
		[[organization_id]] TEXT NOT NULL,
		[[change]] TEXT NOT NULL,
		[[status]] TEXT NOT NULL CHECK ([[status]] IN ('waiting', 'running')),
		[[attempts]] INTEGER NOT NULL DEFAULT 0,
		[[next_attempt_at]] INTEGER NOT NULL DEFAULT 0,
		[[received_at]] INTEGER NOT NULL
	)`,
	// A change already waiting for the same rule stays one event.
	`CREATE INDEX IF NOT EXISTS [[idx_leafen_platform_app_events_waiting]]
		ON {{leafen_platform_app_events}} ([[app_id]], [[rule]], [[topic]], [[status]])`,
	// Those whose turn has come, in the order they came.
	`CREATE INDEX IF NOT EXISTS [[idx_leafen_platform_app_events_turn]]
		ON {{leafen_platform_app_events}} ([[status]], [[next_attempt_at]], [[received_at]])`,
}

func ensureNativePlatformAppEventsSchema(app core.App) error {
	for _, statement := range platformAppEventsSchema {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativePlatformAppEventsSchema(app)
}

func validateNativePlatformAppEventsSchema(app core.App) error {
	var columns, indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_platform_app_events')
		WHERE [[name]] IN ('id', 'app_id', 'rule', 'topic', 'organization_id', 'change', 'status', 'attempts', 'next_attempt_at', 'received_at')
			AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[tbl_name]] = {:table}
		AND [[name]] IN ('idx_leafen_platform_app_events_waiting', 'idx_leafen_platform_app_events_turn')`).
		Bind(dbx.Params{"table": platformAppEventsTable}).Row(&indexes); err != nil {
		return err
	}
	if columns != 10 || indexes != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// platformAppEventsAppTurnIndex has each app's waiting events read in the
// order their turns come: an app's next events are found without reading
// and sorting all that wait for it (deliverPlatformAppEventsTo). An event
// waits from when it comes (next_attempt_at), and one waiting from before
// this index, at 0, is first.
const platformAppEventsAppTurnIndex = `CREATE INDEX IF NOT EXISTS [[idx_leafen_platform_app_events_app_turn]]
	ON {{leafen_platform_app_events}} ([[app_id]], [[status]], [[next_attempt_at]], [[received_at]])`

func ensureNativePlatformAppEventsAppTurnIndex(app core.App) error {
	if _, err := app.DB().NewQuery(platformAppEventsAppTurnIndex).Execute(); err != nil {
		return err
	}
	return validateNativePlatformAppEventsAppTurnIndex(app)
}

func validateNativePlatformAppEventsAppTurnIndex(app core.App) error {
	var columns string
	if err := app.DB().NewQuery(`SELECT COALESCE(group_concat([[name]], ','), '') FROM (SELECT [[name]] FROM pragma_index_info('idx_leafen_platform_app_events_app_turn') ORDER BY [[seqno]])`).
		Row(&columns); err != nil {
		return err
	}
	if columns != "app_id,status,next_attempt_at,received_at" {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
