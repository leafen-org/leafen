package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/internal/account"
)

// Whether an app's data came back from a backup since it was last looked at,
// for what an app's file keeps that must not go on as if nothing had happened:
// a reminder set for tomorrow, a room's document that an open screen still has
// a newer copy of.
//
// restored_marks has the last time each of the server's data files came back,
// as the server says it (account.DataHistory), each time with a mark of its
// own; an app's file has the mark it saw last (keptRestored). The two differ
// once the file came back alone, or the server's data whole: what the file
// keeps is settled then, in one transaction with the mark, before anything of
// the app runs or is served (settleRestores, restoredSettles). A standby that
// takes over, a replica restored in its server's place and a server moved go
// on where the data stood: they make no mark, and nothing is settled.
//
// A server whose data went on at another one, told to go on by itself after
// all, is as a backup unpacked elsewhere to what its apps do later: the other
// does it too, and did what came due since. It is settled as it is told so, with
// no start between.
//
// A backup unpacked elsewhere is told by the server's name (keptServer): the
// file has the name of the server it was last at, and this one goes by
// another, and took over from none of that name.

const (
	// keptServer is the name of the server the file was last at.
	keptServer = "server"
	// keptDrive is the mark of the drive's last coming back that the app was
	// told of, for one that keeps files there.
	keptDrive = "drive"
)

// restoredMark is one time data came back: the server's whole ("" for
// service), or one file's.
type restoredMark struct {
	service, mark string
	at            time.Time
	// backup is the moment the backup is of, zero where it isn't known.
	backup time.Time
	// apart says the data parted from another server's that went on with it, and
	// anew that it went where there was none of a server's own
	// (account.DataRestored).
	apart, anew bool
}

// cameBack is what an app's file hears as it is settled.
type cameBack struct {
	restoredMark
	// what came back, as an app is told it (toldRestored.What).
	what string
	// elsewhere says the backup is another server's than this.
	elsewhere bool
}

// restoredSettles are what settles an app's file whose data came back, each in
// the one transaction and with the turn held. A part of the platform that
// keeps something in the file that can't go on as it was adds its own.
var restoredSettles = []func(ctx context.Context, tx *sql.Tx, app *installed, came cameBack, now time.Time) error{
	settleLater, settleRooms,
}

// settleRestores looks at every app's file for whether its data came back, and
// settles it where it did; it runs as the server starts, before a request is
// answered. One that couldn't be settled is looked at again at the next start,
// and does nothing later meanwhile (appData.unsettled). It says whether where
// the server's data came from is known: while it isn't, none of the apps' own
// work goes on, and it is looked at again before any does (goesOn).
func (service *Service) settleRestores(ctx context.Context) bool {
	apps := []*installed{}
	service.eachLater(func(app *installed) { apps = append(apps, app) })
	history, err := account.DataHistory{}, error(nil)
	if service.checks.DataHistory != nil {
		history, err = service.checks.DataHistory(ctx)
	}
	marks, fresh, elsewhere := map[string]restoredMark{}, map[string]bool{}, map[string]time.Time{}
	if err == nil {
		marks, fresh, elsewhere, err = service.keepMarks(ctx, history)
	}
	if err == nil {
		err = errors.Join(service.saysServer(ctx, history.Servers), service.readHeld(ctx))
	}
	if service.checks.DataHistory == nil {
		return err == nil
	}
	if err == nil {
		service.came.Store(&dataCame{marks: marks, servers: history.Servers})
		if err := service.locationsRestored(ctx, fresh); err != nil {
			panicLog.Error("leafen apps: who let an app know where they are, before the data came back from a backup, couldn't be forgotten",
				"service", Name, "error", err)
		}
		service.filesOfRestored(ctx, marks, fresh)
		service.tellRestoredManaged(ctx)
	}
	settled := []settledApp{}
	for _, app := range apps {
		came, found, unread := cameBack{}, false, err
		if unread == nil {
			came, found, unread = app.data.cameBack(ctx, app, marks, fresh, history.Servers)
		}
		if unread == nil {
			each := settledApp{app: app, came: came}
			if each.missed, each.held, unread = app.data.settle(ctx, app, came, found, marks, history.Servers, appNow()); found {
				settled = append(settled, each)
			}
		}
		app.data.unsettled.Store(unread != nil)
		if unread != nil {
			panicLog.Error("leafen app's data: whether it came back from a backup couldn't be settled, so nothing it does later runs until the next start",
				"service", Name, "app", app.manifest.ID, "error", unread)
		}
	}
	if err != nil {
		panicLog.Error("leafen apps: where the server's data came from couldn't be read or kept, so nothing the apps do on their own time runs until it is",
			"service", Name, "error", err)
		return false
	}
	service.tellRestored(ctx, settled, marks, elsewhere)
	if len(elsewhere) > 0 {
		// An administrator with a screen open is asked there (later_admin.go).
		service.appsChanged()
	}
	return true
}

// keepMarks writes what the server says came back beside what is kept of
// before, with the lines of the apps passed on that it is to do with
// (noteRestored) and those of the apps whose own work waits, as another server
// may do it (holdWork). It answers the last mark of each file, which are new,
// and the apps whose data came new from another server's.
func (service *Service) keepMarks(ctx context.Context, history account.DataHistory) (marks map[string]restoredMark, fresh map[string]bool, elsewhere map[string]time.Time, err error) {
	marks, fresh = map[string]restoredMark{}, map[string]bool{}
	db := service.records()
	rows, err := db.QueryContext(ctx, `SELECT service, mark, backup_at, at FROM restored_marks`)
	if err != nil {
		return nil, nil, nil, err
	}
	for rows.Next() {
		each, backup, at := restoredMark{}, "", ""
		if err := rows.Scan(&each.service, &each.mark, &backup, &at); err != nil {
			return nil, nil, nil, errors.Join(err, rows.Close())
		}
		// dropped read: a moment that doesn't read is one not known
		each.backup, _ = time.Parse(time.RFC3339, backup)
		each.at, _ = time.Parse(time.RFC3339Nano, at)
		marks[each.service] = each
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, nil, nil, err
	}
	for _, each := range history.Restored {
		if last := marks[each.Service]; last.mark == each.Mark {
			last.apart = each.Apart
			marks[each.Service] = last
			continue
		}
		mark := restoredMark{service: each.Service, mark: each.Mark, at: appTime(each.At), backup: appTime(each.Backup), apart: each.Apart, anew: each.Anew}
		if each.Service == "" && mark.backup.IsZero() && !mark.apart {
			// A backup that doesn't say: the schedules' clock came back with the
			// rest, and stands at the minute it was made in.
			looked := ""
			if db.QueryRowContext(ctx, `SELECT at FROM schedule_clock WHERE id = 1`).Scan(&looked) == nil {
				mark.backup, _ = time.Parse(time.RFC3339, looked)
			}
		}
		marks[mark.service], fresh[mark.service] = mark, true
	}
	if len(fresh) == 0 {
		return marks, fresh, nil, nil
	}
	lines, err := service.restoredLines(ctx, marks, fresh)
	if err != nil {
		return nil, nil, nil, err
	}
	if elsewhere, err = service.cameElsewhere(ctx, marks, fresh, history.Servers); err != nil {
		return nil, nil, nil, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	for name := range fresh {
		mark := marks[name]
		if _, err := tx.ExecContext(ctx, `INSERT INTO restored_marks (service, mark, backup_at, at) VALUES (?, ?, ?, ?)
			ON CONFLICT (service) DO UPDATE SET mark = excluded.mark, backup_at = excluded.backup_at, at = excluded.at`,
			mark.service, mark.mark, mark.backupStamp(), mark.at.UTC().Format(time.RFC3339Nano)); err != nil {
			return nil, nil, nil, err
		}
	}
	if err := errors.Join(noteRestored(ctx, tx, marks, fresh, lines), holdWork(ctx, tx, service.installedApps(), elsewhere), passTimes(ctx, tx, marks, fresh)); err != nil {
		return nil, nil, nil, err
	}
	return marks, fresh, elsewhere, tx.Commit()
}

// passTimes has the set times that came before platform.db came back stay
// passed, as what an app was to do later does (settleLater): the server did them
// between the backup and then, as like as not, and what says so went with the
// rest. Found not done, those of the last hour went a second time, a mail to a
// customer among them (2026-12-29). Each schedule goes on from its next time. A
// webhook's call that waited in the backup runs once more all the same: what it
// brought isn't in the app's data any more. Where the data only parted from
// another server's, nothing came back.
func passTimes(ctx context.Context, tx *sql.Tx, marks map[string]restoredMark, fresh map[string]bool) error {
	for _, name := range []string{"", Name} {
		if !fresh[name] || marks[name].apart {
			continue
		}
		at := stamp(marks[name].at.Truncate(time.Minute))
		if _, err := tx.ExecContext(ctx, `UPDATE schedule_clock SET at = ?1 WHERE at < ?1`, at); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE schedule_runs SET state = 'skipped', error = 'the data came back from a backup after it came due', ended_at = ?
			WHERE state IN ('waiting', 'running') AND due_at <= ?`, stamp(marks[name].at), at); err != nil {
			return err
		}
	}
	return nil
}

// backupStamp is the moment the backup is of, "" where it isn't known.
func (mark restoredMark) backupStamp() string {
	if mark.backup.IsZero() {
		return ""
	}
	return stamp(mark.backup)
}

// lastMark is the later of the times an app's file came back alone, and the
// server's data whole.
func lastMark(marks map[string]restoredMark, slug string) restoredMark {
	last := marks[""]
	if own, held := marks[appFilePrefix+slug]; held && !own.at.Before(last.at) {
		last = own
	}
	return last
}

// cameBack says whether an app's file came back since it was last looked at,
// or the drive its files are in. A file that never said what it saw is one
// made here, unless what came back is new at this start.
func (data *appData) cameBack(ctx context.Context, app *installed, marks map[string]restoredMark, fresh map[string]bool, servers []string) (cameBack, bool, error) {
	kept, err := data.kept(ctx)
	if err != nil {
		return cameBack{}, false, err
	}
	differs := func(name string, mark restoredMark) bool {
		saw, said := kept[name]
		return mark.mark != "" && (said && saw != mark.mark || !said && fresh[mark.service])
	}
	last := lastMark(marks, app.manifest.Slug)
	if differs(keptRestored, last) {
		what := restoredApp
		if last.service == "" {
			what = restoredServer
		}
		return cameBack{restoredMark: last, what: what, elsewhere: last.apart || kept[keptServer] != "" && !slices.Contains(servers, kept[keptServer])}, true, nil
	}
	if drive := marks[driveService]; app.manifest.Files != nil && differs(keptDrive, drive) {
		return cameBack{restoredMark: drive, what: restoredDrive}, true, nil
	}
	return cameBack{}, false, nil
}

// settledMark says whether an app's own file has seen a mark of its data, or of
// its files in the drive: that restore was settled before, however new it is to a
// platform.db that came back from a backup.
func (service *Service) settledMark(ctx context.Context, app *installed, mark restoredMark) bool {
	kept := map[string]string{driveService: keptDrive}[mark.service]
	if app != nil && mark.service == appFilePrefix+app.manifest.Slug {
		kept = keptRestored
	}
	if app == nil || app.data == nil || kept == "" {
		return false
	}
	// dropped read: one that can't be read hasn't seen it
	saw, _ := app.data.kept(ctx)
	return saw[kept] == mark.mark
}

// kept is what the platform keeps in an app's file by name.
func (data *appData) kept(ctx context.Context) (map[string]string, error) {
	if err := data.take(ctx); err != nil {
		return nil, err
	}
	defer data.give()
	rows, err := data.conn.QueryContext(ctx, `SELECT name, value FROM _leafen_kept`)
	if err != nil {
		return nil, err
	}
	kept := map[string]string{}
	for rows.Next() {
		name, value := "", ""
		if err := rows.Scan(&name, &value); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		kept[name] = value
	}
	return kept, errors.Join(rows.Err(), rows.Close())
}

// settle settles an app's file where its data came back (came, found), and has
// it say what it saw, and at which server; it answers how many of its lines
// weren't done, and how many wait for the administrator.
func (data *appData) settle(ctx context.Context, app *installed, came cameBack, found bool, marks map[string]restoredMark, servers []string, now time.Time) (missed, held int, err error) {
	err = data.changeLater(ctx, func(tx *sql.Tx) (int64, int64, error) {
		if found {
			settling := restoredSettles
			if came.apart {
				// Nothing else in it is older than what a screen or a link has.
				settling = restoredSettles[:1]
			}
			for _, settles := range settling {
				if err := settles(ctx, tx, app, came, now); err != nil {
					return 0, 0, err
				}
			}
		}
		saw := map[string]string{keptRestored: lastMark(marks, app.manifest.Slug).mark, keptDrive: marks[driveService].mark}
		if len(servers) > 0 {
			saw[keptServer] = servers[0]
		}
		for name, value := range saw {
			if _, err := tx.ExecContext(ctx, keepValue, name, value); err != nil {
				return 0, 0, err
			}
		}
		if !found {
			return 0, 0, nil
		}
		return 0, 0, tx.QueryRowContext(ctx, `SELECT coalesce(sum(state = 'missed' AND next = ?), 0), `+heldLines+` FROM _leafen_later`, now.UnixMilli()).
			Scan(&missed, &held)
	})
	if err == nil && found {
		// What was put in for the moment is counted anew.
		err = data.recount(ctx)
	}
	return missed, held, err
}

// dataCame is where the server's data came from, as it stood at this start.
type dataCame struct {
	marks   map[string]restoredMark
	servers []string
}

// seenHere has an app's file that is new here, or came back into use with the
// app installed again, say what it saw and at which server, so that a backup
// of it is told apart from then on.
func (service *Service) seenHere(ctx context.Context, app *installed) {
	came := service.came.Load()
	if came == nil || app.data == nil || !app.data.keepsLater.Load() {
		return
	}
	// dropped write: the next start has it say so
	_, _, _ = app.data.settle(ctx, app, cameBack{}, false, came.marks, came.servers, appNow())
}

// keepValue keeps a value of the platform's in an app's file.
const keepValue = `INSERT INTO _leafen_kept (name, value) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET value = excluded.value WHERE value <> excluded.value`

// settleLater settles what an app does later. What was due before the data
// came back isn't done: the server did it between the backup and now, as like
// as not, and nothing says so any more. What is due from now on goes on, on
// the server the backup was made at; elsewhere it waits until an
// administrator says that this server does it, as the other may be at work
// yet. Then the app hears that its data came back, to set again what it lost.
func settleLater(ctx context.Context, tx *sql.Tx, app *installed, came cameBack, now time.Time) error {
	if came.what != restoredDrive {
		if _, err := tx.ExecContext(ctx, `UPDATE _leafen_later SET state = 'missed', next = ? WHERE state IN ('waiting', 'running') AND moment = '' AND due <= ?`,
			now.UnixMilli(), now.UnixMilli()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE _leafen_later SET state = 'waiting', next = 0 WHERE state = 'running'`); err != nil {
			return err
		}
	}
	told, err := json.Marshal(toldRestored{What: came.what, From: came.backupStamp()})
	if err != nil {
		return err
	}
	if err := putMoment(ctx, tx, app, onRestored, "", string(told), now); err != nil || !came.elsewhere {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE _leafen_later SET state = 'held' WHERE state = 'waiting'`)
	return err
}

// settledApp is an app whose data came back, with what came of its lines.
type settledApp struct {
	app          *installed
	came         cameBack
	missed, held int
}

// tellRestored tells the server's administrators what the apps' later work
// came to: how much wasn't done, and, for a backup of another server's, how
// much of what each does on its own time, that among it, waits for their word.
func (service *Service) tellRestored(ctx context.Context, settled []settledApp, marks map[string]restoredMark, elsewhere map[string]time.Time) {
	if service.checks.TellAdministrators == nil {
		return
	}
	tell := func(kind string, app *installed, count int, mark string) {
		if count == 0 {
			return
		}
		// dropped write: the app's line in Server admin says the same
		_ = service.checks.TellAdministrators(ctx, account.AppNotice{Kind: kind, Count: count, Key: actorID(app.manifest.ID) + ":" + mark,
			Names: app.manifest.Name, Target: adminPage(app.manifest.Slug)})
	}
	for _, each := range settled {
		tell(account.AppLaterMissed, each.app, each.missed, each.came.mark)
		if _, came := elsewhere[each.app.manifest.ID]; !came {
			tell(account.AppLaterHeld, each.app, each.held, each.came.mark)
		}
	}
	for _, app := range service.installedApps() {
		if _, came := elsewhere[app.manifest.ID]; came {
			count, _ := service.heldOf(ctx, app)
			tell(account.AppLaterHeld, app, count, lastMark(marks, app.manifest.Slug).mark)
		}
	}
}
