package app

import (
	"errors"
	"strconv"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/outbound"
)

// nativeAppRelayPathsHiddenChecksum is migration 1057's.
const nativeAppRelayPathsHiddenChecksum = "99ebeeab1ae7817a8304f1503fd05778d89492ce11313166ab10e45c744c38d6"

// hideAppRelayPathsKept is migration 1057: the record of the calls page
// plugins made outside keeps where each went with what may be a secret hidden
// in its path (outbound.KeptPath), and those kept before it are brought to it.
// What a row leaves in the file as it is written over is wiped too (SQLite's
// secure_delete), which this database otherwise leaves until it is used again.
func hideAppRelayPathsKept(app core.App) error {
	wipes := 0
	if err := app.DB().NewQuery(`PRAGMA secure_delete`).Row(&wipes); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`PRAGMA secure_delete = ON`).Row(new(int)); err != nil {
		return err
	}
	_, err := app.DB().NewQuery(outbound.HidePathsKept(appRelayLogTable)).Execute()
	return errors.Join(err, app.DB().NewQuery(`PRAGMA secure_delete = `+strconv.Itoa(wipes)).Row(new(int)))
}

// validateAppRelayPathsHidden is its check: the record it wrote is there.
func validateAppRelayPathsHidden(app core.App) error {
	if !app.HasTable(appRelayLogTable) {
		return errors.New("app relay paths: the record of calls is missing")
	}
	return nil
}
