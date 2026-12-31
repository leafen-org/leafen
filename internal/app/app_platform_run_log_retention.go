//go:build !leafen_noapps

package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How long what apps ran stays on record. Every run of a worker is a row
// (leafen_app_runs), and a program at an app's endpoint makes one with each
// request — a WebDAV client copying a folder of small files, some twenty a
// file — so a record no one cuts outgrows the server's data and its backups.
//
//   - Of an app's endpoint requests the newest are kept: so many that went
//     well and as many that didn't. The ones before them go on as the hour's
//     sums (leafen_app_endpoint_usage), so the usage window's last day counts
//     every one.
//   - A run is kept thirty days, as the relay's records and the log an
//     administrator downloads are (appLogExportDays).
//   - A person's run of an app's action that changed something stays: their
//     list of what the app did is where they look at it and take it back.
//
// What administrators did to an app is another record (leafen_app_audit_events),
// which nothing here cuts.

const (
	appRunKeep = appLogExportDays * 24 * time.Hour
	// appEndpointRunsKept is how many of an app's endpoint requests that went
	// well, and of those that didn't, are kept one by one; a record is cut
	// again once appEndpointRunsPast more came.
	appEndpointRunsKept = 10000
	appEndpointRunsPast = 2000
)

// appEndpointRunsCame counts each app's endpoint requests recorded since its
// record was last cut.
var appEndpointRunsCame = struct {
	sync.Mutex
	apps map[string]int
}{apps: map[string]int{}}

func noteAppEndpointRun(installID string) {
	appEndpointRunsCame.Lock()
	defer appEndpointRunsCame.Unlock()
	appEndpointRunsCame.apps[installID]++
}

// appEndpointRunsDue are the apps whose record is due to be cut, their
// counts begun again.
func appEndpointRunsDue() []string {
	appEndpointRunsCame.Lock()
	defer appEndpointRunsCame.Unlock()
	due := []string{}
	for installID, came := range appEndpointRunsCame.apps {
		if came >= appEndpointRunsPast {
			due = append(due, installID)
			delete(appEndpointRunsCame.apps, installID)
		}
	}
	return due
}

// appRunLogUpkeep cuts the record as it grows. It keeps how far it has read,
// so a pass looks only at the rows that came of age since the one before,
// and only the first after a start at all of them.
type appRunLogUpkeep struct {
	app core.App
	// keptTo is how far the thirty days reached; endpointsTo, how far each
	// app's endpoint requests did, by the app and how they ended.
	keptTo      int64
	endpointsTo map[string]int64
}

// startAppRunLogUpkeep keeps the record for as long as the server runs: every
// app's as it starts — one no one ever cut may take a while, in pieces —, the
// thirty days each hour, and an app's endpoint requests within a minute of
// enough more.
func startAppRunLogUpkeep(app core.App, background *appPlatformBackground) {
	background.run(func(ctx context.Context) {
		upkeep := &appRunLogUpkeep{app: app, endpointsTo: map[string]int64{}}
		minute := time.NewTicker(time.Minute)
		defer minute.Stop()
		warn := func(err error) {
			if err != nil && ctx.Err() == nil {
				app.Logger().Warn("leafen app run log upkeep failed", "error", err)
			}
		}
		for turn := 0; ; turn++ {
			installs := appEndpointRunsDue()
			if turn == 0 {
				installs = []string{}
				warn(app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_app_installs}}`).Column(&installs))
			}
			if turn%60 == 0 {
				warn(upkeep.cutPastKeep(ctx, time.Now()))
			}
			for _, installID := range installs {
				warn(upkeep.cutEndpointRuns(ctx, installID))
			}
			select {
			case <-ctx.Done():
				return
			case <-minute.C:
			}
		}
	})
}

// cutPastKeep deletes the runs past their thirty days but the ones a person
// may take back.
func (upkeep *appRunLogUpkeep) cutPastKeep(ctx context.Context, now time.Time) error {
	before := now.Add(-appRunKeep).UnixMilli()
	if err := retireLogRows(ctx, upkeep.app, retiredLog{Table: appRunsTable, Time: "created", From: upkeep.keptTo, Before: before,
		Picked: func(alias string) string { return "NOT " + appRunTakenBackSQL(alias) }}); err != nil {
		return err
	}
	upkeep.keptTo = before
	return nil
}

// appRunTakenBackSQL holds for the aliased run when it is in a person's list
// of what the app did (appRunHistorySQL) and changed something they may take
// back there: a page or a row it wrote, or an undo of the app's own. A run
// from before runs recorded the pages they made may have, so it stays too, and
// so does one that took another back: it says that one was (app_run_undos.go).
func appRunTakenBackSQL(alias string) string {
	return `(` + alias + `.[[trigger]] IN ('action', 'tool', 'automation') AND ` + alias + `.[[subject]] != ''
		AND (EXISTS (SELECT 1 FROM {{` + appRunUndosTable + `}} AS [[undone]] WHERE [[undone]].[[undo_run_id]] = ` + alias + `.[[id]])
			OR ` + alias + `.[[writes]] > 0 OR ` + alias + `.[[undo_input]] != '' OR ` + alias + `.[[pages_recorded]] = 0
			OR EXISTS (SELECT 1 FROM {{leafen_app_run_versions}} AS [[made]] WHERE [[made]].[[run_id]] = ` + alias + `.[[id]])))`
}

// cutEndpointRuns deletes an app's endpoint requests before the newest of
// those that went well, and of those that didn't, each added to its hour's
// sums as it goes.
func (upkeep *appRunLogUpkeep) cutEndpointRuns(ctx context.Context, installID string) error {
	failures := []error{}
	for _, ended := range []string{"= 'ok'", "NOT IN ('ok', 'running')"} {
		picked := func(alias string) string {
			return alias + `.[[trigger]] = 'endpoint' AND ` + alias + `.[[status]] ` + ended
		}
		// The first request past the newest; with none there is nothing to cut.
		var last int64
		found, err := queryRow(upkeep.app.DB().NewQuery(`SELECT [[run]].[[created]] FROM {{leafen_app_runs}} AS [[run]]
			WHERE [[run]].[[install_id]] = {:install} AND `+picked("[[run]]")+` ORDER BY [[run]].[[created]] DESC LIMIT 1 OFFSET {:kept}`).
			WithContext(ctx).Bind(dbx.Params{"install": installID, "kept": appEndpointRunsKept}), &last)
		if err != nil || !found {
			failures = append(failures, err)
			continue
		}
		key := installID + " " + ended
		if err := retireLogRows(ctx, upkeep.app, retiredLog{Table: appRunsTable, Time: "created", Install: installID,
			From: upkeep.endpointsTo[key], Before: last + 1, Picked: picked, Counted: countCutAppEndpointRuns}); err != nil {
			failures = append(failures, err)
			continue
		}
		upkeep.endpointsTo[key] = last
	}
	return errors.Join(failures...)
}

// countCutAppEndpointRuns adds the runs about to go to their hours' sums.
func countCutAppEndpointRuns(tx core.App, rows string) error {
	_, err := tx.DB().NewQuery(`INSERT INTO {{leafen_app_endpoint_usage}}
			([[install_id]], [[hour]], [[cut_runs]], [[cut_failures]], [[cut_run_ms]], [[cut_host_calls]])
		SELECT [[run]].[[install_id]], [[run]].[[created]] / 3600000 * 3600000 AS [[at]], COUNT(*), SUM([[run]].[[status]] NOT IN ('ok', '` + appTurnedOff + `')),
			SUM([[run]].[[duration_ms]]), SUM([[run]].[[host_calls]])
		FROM {{leafen_app_runs}} AS [[run]] WHERE [[run]].rowid IN (SELECT [[value]] FROM json_each({:rows}))
		GROUP BY [[run]].[[install_id]], [[at]]
		ON CONFLICT ([[install_id]], [[hour]]) DO UPDATE SET [[cut_runs]] = [[cut_runs]] + excluded.[[cut_runs]],
			[[cut_failures]] = [[cut_failures]] + excluded.[[cut_failures]], [[cut_run_ms]] = [[cut_run_ms]] + excluded.[[cut_run_ms]],
			[[cut_host_calls]] = [[cut_host_calls]] + excluded.[[cut_host_calls]]`).Bind(dbx.Params{"rows": rows}).Execute()
	return err
}
