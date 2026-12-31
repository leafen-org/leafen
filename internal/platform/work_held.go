package platform

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"time"
)

// The apps' own work — what they do at set times, the actions they keep
// running, the webhooks' calls that waited — on a server whose data another
// server may have too: a backup unpacked elsewhere, or a server whose data went
// on at another one and that goes on by itself from here. Both did it all, so
// people had the same mail twice, and an administrator who only tried a backup
// wrote to real customers (2026-12-29).
//
// So it is left to the other server until an administrator says that this one
// takes it on, as what the apps set for later is (later_admin.go): each app
// that did any of it as the data came has a line in work_held, written in the
// transaction that keeps that the data came (keepMarks). What reached this
// server since is this one's alone and goes on: an app installed after, a
// webhook's call that came after. Taken on, a set time goes from its next one;
// those that passed meanwhile were the other's.
//
// A server restored from its own backup, one moved here and a standby that took
// over have no such line, nor has one whose data came before there were any: it
// goes on as it did.

const stepWorkHeld = `
	-- The apps whose own work waits for an administrator to say that this
	-- server takes it on, by their IDs, and since when: what reached the server
	-- after is its own (work_held.go).
	CREATE TABLE work_held (
		app_id TEXT PRIMARY KEY,
		since TEXT NOT NULL
	);
	-- The server this file was last at, by the name its data folder goes by
	-- (account.DataHistory.Servers).
	CREATE TABLE data_server (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		server TEXT NOT NULL
	);`

// whyOtherServer is why a part of an app that goes on its own time doesn't
// work here, beside the names of refusals.go: another server may do it too, and
// the administrator hasn't said that this one takes it on.
const whyOtherServer = "other_server"

// freeFirst is how long a server that held its own work has to have been free
// of that before the apps' goes on: what made it free says so in the data a
// moment after (settleRestores).
const freeFirst = 5 * time.Second

// ownWork is what stands before the apps' work on their own time.
type ownWork struct {
	mu sync.Mutex
	// settles says that where the data came from is to be looked at first, and
	// free since when the server no longer holds its own work.
	settles bool
	free    time.Time

	// held are the apps whose own work waits (work_held), as the table has them.
	heldMu sync.RWMutex
	held   map[string]time.Time
}

// goesOn says whether the apps' work on their own time goes on here now. Each
// that does some asks it first, so a server that goes on by itself from here,
// apart from the one that has its data, has settled what both have before any
// of it runs; so has one whose data couldn't be looked at as it started.
func (service *Service) goesOn(ctx context.Context) bool {
	service.own.mu.Lock()
	defer service.own.mu.Unlock()
	if service.held() {
		service.own.settles, service.own.free = true, time.Time{}
		return false
	}
	if !service.own.settles {
		return true
	}
	if service.own.free.IsZero() {
		service.own.free = time.Now()
	}
	if time.Since(service.own.free) < freeFirst {
		return false
	}
	service.own.settles = !service.settleRestores(ctx)
	return !service.own.settles
}

// startsOwnWork settles where the data came from as the server starts.
func (service *Service) startsOwnWork(ctx context.Context) {
	service.own.mu.Lock()
	defer service.own.mu.Unlock()
	service.own.settles = !service.settleRestores(ctx)
}

// leaves says that an app's own work waits for the administrator's word.
func (service *Service) leaves(app *installed) bool {
	service.own.heldMu.RLock()
	defer service.own.heldMu.RUnlock()
	_, held := service.own.held[app.manifest.ID]
	return held
}

// readHeld reads which apps' own work waits.
func (service *Service) readHeld(ctx context.Context) error {
	rows, err := service.records().QueryContext(ctx, `SELECT app_id, since FROM work_held`)
	if err != nil {
		return err
	}
	held := map[string]time.Time{}
	for rows.Next() {
		appID, since := "", ""
		if err := rows.Scan(&appID, &since); err != nil {
			return errors.Join(err, rows.Close())
		}
		// dropped read: a moment that doesn't read is one long past
		held[appID], _ = time.Parse(time.RFC3339, since)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	service.own.heldMu.Lock()
	service.own.held = held
	service.own.heldMu.Unlock()
	return nil
}

// worksAlone says a version does something on its own time that its data has no
// line of: what it set for later has (later_rows.go).
func (manifest Manifest) worksAlone() bool {
	return len(manifest.Schedules) > 0 || manifest.LongRunning != nil
}

// cameElsewhere are the apps whose data came new from another server's, each
// with when: all of them with the whole server's data, or with platform.db.
func (service *Service) cameElsewhere(ctx context.Context, marks map[string]restoredMark, fresh map[string]bool, servers []string) (map[string]time.Time, error) {
	other := func(server string) bool { return server != "" && len(servers) > 0 && !slices.Contains(servers, server) }
	was := ""
	if err := service.records().QueryRowContext(ctx, `SELECT server FROM data_server WHERE id = 1`).Scan(&was); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	whole := marks[""]
	// A server that had parted from another's before this file said which it was
	// at has done the work since: it isn't stopped for having been updated.
	all, since := fresh[""] && (whole.apart && was != "" || whole.anew || other(was)), whole.at
	if !all && fresh[Name] && other(was) {
		all, since = true, marks[Name].at
	}
	came := map[string]time.Time{}
	for _, app := range service.installedApps() {
		own := marks[appFilePrefix+app.manifest.Slug]
		if (fresh[""] || fresh[own.service]) && app.data != nil && app.data.keepsLater.Load() {
			kept, err := app.data.kept(ctx)
			if err != nil {
				return nil, err
			}
			if at := kept[keptServer]; other(at) {
				if fresh[""] {
					// A platform.db from before it said which server it was at.
					all = true
				} else {
					came[app.manifest.ID] = own.at
				}
			}
		}
	}
	if all {
		for _, app := range service.installedApps() {
			came[app.manifest.ID] = since
		}
	}
	return came, nil
}

// holdWork has the own work of apps whose data came from another server's wait
// for the administrator's word: their set times' runs that waited are let go
// of, as the other server has them, and the administrator is asked anew.
func holdWork(ctx context.Context, tx *sql.Tx, apps []*installed, came map[string]time.Time) error {
	for _, app := range apps {
		since, elsewhere := came[app.manifest.ID]
		if !elsewhere {
			continue
		}
		waits := false
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM hook_events WHERE app_id = ? AND state = 'waiting' AND received_at <= ?)`,
			app.manifest.ID, stamp(since)).Scan(&waits); err != nil {
			return err
		}
		if waits || app.manifest.worksAlone() {
			if _, err := tx.ExecContext(ctx, `INSERT INTO work_held (app_id, since) VALUES (?, ?) ON CONFLICT (app_id) DO UPDATE SET since = excluded.since`,
				app.manifest.ID, stamp(since)); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM schedule_runs WHERE app_id = ? AND state IN ('waiting', 'running')`, actorID(app.manifest.ID)); err != nil {
			return err
		}
	}
	if len(came) == 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM platform_settings WHERE key = ?`, settingLaterHeld)
	return err
}

// saysServer has platform.db say which server it is at.
func (service *Service) saysServer(ctx context.Context, servers []string) error {
	if len(servers) == 0 {
		return nil
	}
	_, err := service.records().ExecContext(ctx, `INSERT INTO data_server (id, server) VALUES (1, ?) ON CONFLICT (id) DO UPDATE SET server = excluded.server WHERE server <> excluded.server`, servers[0])
	return err
}

// heldWork is how much of an app's own work waits for the administrator's
// word, beside what it set for later: each set time, the action it keeps
// running and each webhook's call that waited count for one.
func (service *Service) heldWork(ctx context.Context, app *installed) int {
	if !service.leaves(app) {
		return 0
	}
	calls := 0
	// dropped read: the next look has it
	_ = service.records().QueryRowContext(ctx, `SELECT count(*) FROM hook_events JOIN work_held USING (app_id) WHERE app_id = ? AND state = 'waiting' AND received_at <= since`,
		app.manifest.ID).Scan(&calls)
	if app.manifest.LongRunning != nil {
		calls++
	}
	return calls + len(app.manifest.Schedules)
}

// takeUpWork has this server do the apps' own work from here, each set time from its next one.
func (service *Service) takeUpWork(ctx context.Context) error {
	if _, err := service.records().ExecContext(ctx, `DELETE FROM work_held`); err != nil {
		return err
	}
	if err := service.readHeld(ctx); err != nil {
		return err
	}
	service.wakeHooks()
	return nil
}

// leftToOther is why a part of an app that goes on its own time doesn't work now, "" where it does.
func leftToOther(_ context.Context, service *Service, app *installed) string {
	if service.leaves(app) {
		return whyOtherServer
	}
	return ""
}

// endHeldWork lets go of an app's line as it is removed: installed again, it begins here.
func (service *Service) endHeldWork(ctx context.Context, appID string) error {
	if _, err := service.records().ExecContext(ctx, `DELETE FROM work_held WHERE app_id = ?`, appID); err != nil {
		return err
	}
	return service.readHeld(ctx)
}
