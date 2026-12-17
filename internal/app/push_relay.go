package app

import (
	"context"
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The official phone apps get the server's pushes through Leafen's push
// relay (internal/delivery, push_relay.go): an app subscribes on the server
// with an address on the relay as a browser does on its vendor's push
// service. The server's administrators turn the relay off for the whole
// server under Server admin › Access from outside; off, the server takes no
// subscription to it and pushes to none it keeps, and those it keeps go on
// once it is back on. It is on unless turned off.

// errorCodePushRelayOff refuses a phone app's subscription while the relay
// is off here.
const errorCodePushRelayOff = "LEAFEN_PUSH_RELAY_OFF"

// pushRelayTurnedOff reads the administrators' switch for the relay as it is
// saved now; a server with no settings saved yet has it on.
func pushRelayTurnedOff(ctx context.Context, app core.App) (bool, error) {
	enabled := true
	err := app.DB().NewQuery(`SELECT [[push_relay_enabled]] FROM {{leafen_server_settings}} WHERE [[id]] = 'default'`).
		WithContext(ctx).Row(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return !enabled, err
}

// ensureNativePushRelaySchema adds the administrators' switch for the
// official apps' push relay, on for every server.
func ensureNativePushRelaySchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_server_settings}}
		ADD COLUMN [[push_relay_enabled]] INTEGER NOT NULL DEFAULT 1 CHECK ([[push_relay_enabled]] IN (0, 1))`).Execute(); err != nil {
		return err
	}
	return validateNativePushRelaySchema(app)
}

func validateNativePushRelaySchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_server_settings')
		WHERE [[name]] = 'push_relay_enabled' AND [[notnull]] = 1 AND [[dflt_value]] = '1'`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
