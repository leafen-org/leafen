package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A new server begins with the pages alone: the messenger, the drive and the
// office are off until its administrator turns them on, from their pale
// places on the administrator's start screen (account_start_screen_offered.go).
// Those are services never on here, which isn't the same as one an
// administrator turned off: that one leaves the start screen and waits among
// the apps turned off in "앱 관리".
//
// Both are off in the same setting (services_off, service_switches.go), and
// beside it stands which of them were never on (services_never_on). Only a
// data folder made new begins so (beginWithPagesAlone, in the change that
// makes its schema): data with a history — a server updated, a backup
// restored, a server moved, a standby's copy — has the switches it had, all on
// where nobody turned any off. A server whose environment names its services
// (servicesEnvironment) goes by that, and one on by it was on: without the
// setting later, it stays on (notedOnByEnvironment).

const nativeServicesNeverOnChecksum = "58fae7808342d192d1283c6675d29f95ee406060fde96329d07badc2151c5909"

func ensureNativeServicesNeverOnSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_server_settings}} ADD COLUMN [[services_never_on]] TEXT NOT NULL DEFAULT ''`).Execute(); err != nil {
		return err
	}
	return validateNativeServicesNeverOnSchema(app)
}

func validateNativeServicesNeverOnSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_server_settings')
		WHERE [[name]] = 'services_never_on' AND [[notnull]] = 1 AND [[dflt_value]] = ''''''`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// storedServiceSwitches are the services off as the server's data keeps them:
// those its administrators turned off and, among them, those never on here.
type storedServiceSwitches struct {
	off, neverOn map[string]bool
}

// loadServiceSwitches reads them; none on a server without the setting.
func loadServiceSwitches(app core.App) (storedServiceSwitches, error) {
	stored := struct {
		Off     string `db:"services_off"`
		NeverOn string `db:"services_never_on"`
	}{}
	err := app.DB().NewQuery(`SELECT [[services_off]], [[services_never_on]] FROM {{leafen_server_settings}} WHERE [[id]] = 'default'`).One(&stored)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return storedServiceSwitches{}, err
	}
	switches := storedServiceSwitches{off: splitServiceNames(stored.Off), neverOn: splitServiceNames(stored.NeverOn)}
	// One on by the first is on, whatever the second says.
	for name := range switches.neverOn {
		if !switches.off[name] {
			delete(switches.neverOn, name)
		}
	}
	return switches, nil
}

// saveServiceSwitches keeps them, apart from the settings' revision: a
// settings page open elsewhere saves as it would have.
func saveServiceSwitches(app core.App, switches storedServiceSwitches) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_server_settings}} SET [[services_off]] = {:off}, [[services_never_on]] = {:neverOn}
		WHERE [[id]] = 'default'`).Bind(dbx.Params{"off": joinServiceNames(switches.off), "neverOn": joinServiceNames(switches.neverOn)}).Execute()
	return err
}

// turnedOn is the switches with these on, and turnedOff with these off.
func (switches storedServiceSwitches) turnedOn(names []string) storedServiceSwitches {
	next := storedServiceSwitches{off: map[string]bool{}, neverOn: map[string]bool{}}
	for name := range switches.off {
		next.off[name] = true
	}
	for name := range switches.neverOn {
		next.neverOn[name] = true
	}
	for _, name := range names {
		delete(next.off, name)
		delete(next.neverOn, name)
	}
	return next
}

func (switches storedServiceSwitches) turnedOff(names []string) storedServiceSwitches {
	next := switches.turnedOn(names)
	for _, name := range names {
		next.off[name] = true
	}
	return next
}

// beginWithPagesAlone has a data folder just made begin with every service
// that turns off, off and never on.
func beginWithPagesAlone(app core.App) error {
	fresh := storedServiceSwitches{off: map[string]bool{}, neverOn: map[string]bool{}}
	for _, service := range switchedServices() {
		fresh.off[service.Name], fresh.neverOn[service.Name] = true, true
	}
	if len(fresh.off) == 0 {
		return nil
	}
	return saveServiceSwitches(app, fresh)
}

// notedOnByEnvironment keeps that the services the environment has on were
// on: those never on till now are on by the server's own setting too, for a
// start without the environment's.
func notedOnByEnvironment(app core.App, setting servicesSetting) error {
	if !setting.set {
		return nil
	}
	switches, err := loadServiceSwitches(app)
	if err != nil {
		return err
	}
	came := []string{}
	for name := range switches.neverOn {
		if !setting.off[name] {
			came = append(came, name)
		}
	}
	if len(came) == 0 {
		return nil
	}
	return saveServiceSwitches(app, switches.turnedOn(came))
}
