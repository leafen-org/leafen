package platform

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/cron"

	"leafen.org/leafen/internal/appkv"
	"leafen.org/leafen/internal/appturns"
	"leafen.org/leafen/internal/clockback"
	"leafen.org/leafen/internal/keptroom"
)

// What an app does at set times (its manifest's schedules), with no one at
// its page: one of its actions, for each person who uses it on their own
// clock, as them and within what they let the app do, or once for the app
// itself, as no one. A person's run goes only while they may use the app,
// let it all it asks to, and haven't turned the schedule off on the app's
// page; what needs their yes each time isn't asked then. Runs wait in
// platform.db, so one the server was down for goes once it is back, an hour
// late at most, and never twice but where the server's clock is put back
// (clock_back.go), or the app says that twice is the same (Repeatable).

// schedule is a time an app does something at.
type schedule struct {
	Key  string            `json:"key"`
	Name map[string]string `json:"name"`
	// Cron is five fields: minute, hour, day of month, month, day of week.
	Cron   string `json:"cron"`
	Action string `json:"action"`
	// PerPerson runs it for each person who uses the app, on their clock.
	PerPerson bool `json:"perPerson,omitempty"`
	// TimeZone is the zone an app's own schedule runs in, the server's without.
	TimeZone string `json:"timeZone,omitempty"`
	// Repeatable says that a run done twice is the same as done once, so that one
	// the server stopped in the middle of is done once more (endCutOff).
	Repeatable bool `json:"repeatable,omitempty"`
}

const (
	maxSchedules = 10
	// maxHourlyRuns is how often a schedule may come due in an hour.
	maxHourlyRuns = 12
	// lateRuns is how late a run still goes.
	lateRuns  = time.Hour
	runsKept  = 7 * 24 * time.Hour
	tickEvery = 15 * time.Second
)

// checkSchedules holds an app's schedules to the rules.
func (manifest Manifest) checkSchedules() error {
	if len(manifest.Schedules) > maxSchedules {
		return fmt.Errorf("schedules may name at most %d", maxSchedules)
	}
	for index, each := range manifest.Schedules {
		if !seatKeyPattern.MatchString(each.Key) || slices.ContainsFunc(manifest.Schedules[:index], func(other schedule) bool { return other.Key == each.Key }) {
			return fmt.Errorf("schedules key %q must start with a lowercase letter, up to 48 letters, digits, dashes or underscores, given once", each.Key)
		}
		if err := checkNames("schedules "+each.Key, each.Name); err != nil {
			return err
		}
		if !slices.Contains(manifest.Actions, each.Action) {
			return fmt.Errorf("schedules %s must name one of the app's actions", each.Key)
		}
		if _, err := time.LoadLocation(each.TimeZone); err != nil || each.PerPerson && each.TimeZone != "" {
			return fmt.Errorf("schedules %s timeZone must be a zone such as Asia/Seoul, and none for one that runs for each person", each.Key)
		}
		parsed, err := cron.NewSchedule(each.Cron)
		if err != nil || len(strings.Fields(each.Cron)) != 5 {
			return fmt.Errorf("schedules %s cron must be five fields, such as \"0 9 * * 1-5\"", each.Key)
		}
		if len(parsed.Minutes) > maxHourlyRuns {
			return fmt.Errorf("schedules %s comes due more than %d times an hour", each.Key, maxHourlyRuns)
		}
	}
	return nil
}

// startSchedules keeps the schedules going for as long as platform.db is
// open, from when the server gives its checks about a person (Routes): a run
// goes by the checks of the server that is on, never by one's that stopped.
func (service *Service) startSchedules() {
	ctx := service.openings.Now()
	if ctx.Err() != nil {
		// platform.db isn't open: under maintenance, the apps have nothing to settle or run.
		return
	}
	ctx.Once(func() {
		// What came back from a backup is settled before anything of the apps
		// runs, or a request is answered (restored_marks.go).
		guarded("what tries left", func() {
			if err := service.leaveTries(ctx); err != nil {
				panicLog.Error("leafen apps: what trying apps left here couldn't be let go of, and is at the next start", "service", Name, "error", err)
			}
		})
		// A version whose steps a stop cut off stands or doesn't, so each app has its data.
		guarded("the versions a stop cut off", func() { service.finishUpdates(ctx) })
		guarded("the apps' data that came back", func() { service.startsOwnWork(ctx) })
		service.startLater(ctx)
		service.startTakeouts(ctx)
		for _, app := range service.installedApps() {
			service.readySoon(app)
		}
		ctx.Go("the schedules", func() {
			guarded("the schedules' start", func() {
				service.endCutOff(ctx)
				// One that came due more than lateRuns before the server was on again isn't run: its moment passed while it was off.
				// One that waits its turn while the server runs goes however late it gets (runOne).
				_, _ = service.records().ExecContext(ctx, `UPDATE schedule_runs SET state = 'skipped', error = 'the server was off when it came due', ended_at = ?
					WHERE state = 'waiting' AND due_at < ?`, stamp(appNow()), stamp(appNow().Add(-lateRuns)))
			})
			// The apps hear their events, and their places keep to who may use them (tables.go).
			service.startTables(ctx)
			// What people without an account sent and no app took goes after a day (guest_files.go).
			ctx.Go("the guests' files", func() { service.forgetGuestFiles(ctx) })
			// What outside services sent waits for its app's action, run as it arrives (hooks.go).
			lines := appturns.New(hooksAtOnce)
			ctx.Go("the webhooks", func() {
				service.guardedLoop("the webhooks' loop", func() {
					ticks := time.NewTicker(30 * time.Second)
					defer ticks.Stop()
					for ticked := true; !ctx.Over(); {
						if service.Answers(ctx) {
							if service.goesOn(ctx) {
								service.runHooks(ctx, lines)
							}
							// What is cleared and kept is looked at on the tick alone: a call that came wakes the runner for itself.
							if ticked {
								service.clearHooks(ctx)
								service.clearLostEvents(ctx)
								service.doFilesLeft(ctx)
								// Who asked for a part hears of what the server has for it since, however it came (explain.go).
								service.ServerSet(ctx, "")
								service.endNobody(ctx)
								// The actions apps keep running, and their stores' keys that ran out (live.go).
								service.tellLongRuns(ctx)
								service.keepLongRuns(ctx)
								appkv.Default.Sweep(appNow())
							}
						}
						select {
						case <-ticks.C:
							ticked = true
						case <-service.hookWake:
							ticked = false
						case <-ctx.Stopping():
						}
					}
				})
			})
			// A panic in the loop starts it again after a rest (guard.go), the runs under way going on.
			service.guardedLoop("the schedules' loop", func() {
				lookedRevoked := time.Time{}
				ticks := time.NewTicker(tickEvery)
				defer ticks.Stop()
				for !ctx.Over() {
					if service.Answers(ctx) {
						// What a trusted catalog revoked stops before anything of it runs (revoked.go).
						if time.Since(lookedRevoked) >= revokedEvery && service.applyRevocations(ctx) {
							lookedRevoked = time.Now()
						}
						// What comes due is queued each minute, a batch of runs under way or not.
						if service.goesOn(ctx) {
							service.queueDue(ctx, appNow())
						}
						// The guests' sessions and links that ended go (guests.go).
						service.clearGuests(ctx)
						service.forgetRooms(ctx)
						service.lookOverRooms(ctx)
						service.kept.tellAll()
						// Someone who left the group an app is given to, or whose account was turned off, leaves its rooms (audience.go).
						service.endTakenBack(ctx, service.installedApps()...)
						service.endLeft(ctx)
						if service.goesOn(ctx) {
							service.runWaiting(ctx)
						}
					}
					select {
					case <-ticks.C:
					case <-ctx.Stopping():
					}
				}
			})
		})
	})
}

// queueDue queues what came due since the last time it looked. The minute is
// written down while an app that runs has a schedule, for a server that was off
// to find what came due meanwhile. With no schedule there is nothing to find:
// written all the same, it was the one thing a server nobody used wrote, twice a
// minute with what the write of it takes, and each was sent to its replica.
func (service *Service) queueDue(ctx context.Context, now time.Time) {
	db, minute := service.records(), now.Truncate(time.Minute)
	service.looked.mu.Lock()
	defer service.looked.mu.Unlock()
	last, looked, written := "", service.looked.at, false
	if err := db.QueryRowContext(ctx, `SELECT at FROM schedule_clock WHERE id = 1`).Scan(&last); err == nil {
		if at, err := time.Parse(time.RFC3339, last); err == nil && looked.IsZero() {
			looked = at
		}
		written = true
	}
	if clockback.Ahead(looked, minute) {
		goesOn := false
		if looked, goesOn = service.goesOnBack(ctx, looked, now); !goesOn {
			return
		}
	} else {
		service.looked.back.Over()
	}
	if looked.IsZero() {
		looked = minute.Add(-time.Minute)
	}
	// What came due while nothing looked — the server, or its platform, was
	// off: it is looked at each minute it runs, a batch of runs under way or
	// not — is looked at as far back as lateRuns.
	if earliest := minute.Add(-lateRuns); looked.Before(earliest) {
		looked = earliest
	}
	if !looked.Before(minute) {
		return
	}
	scheduled, unkept := false, error(nil)
	for _, app := range service.installedApps() {
		if !app.runs() || service.leaves(app) {
			continue
		}
		for _, each := range app.manifest.Schedules {
			scheduled = true
			unkept = cmp.Or(service.queueSchedule(ctx, app, each, looked, minute), unkept)
		}
	}
	if unkept != nil {
		// What came due couldn't be put down, for want of disk space most of
		// all: it is looked for again at the next look, as what came due while
		// the server was off is — gone past, it never ran, and no one was told.
		service.looked.at = looked
		if keptroom.Full(unkept) {
			service.holdTimes(ctx, &service.looked.held, minute)
		} else if ctx.Err() == nil {
			unsettled("what came due at "+stamp(minute), "every app", unkept)
		}
		return
	}
	service.letTimesGo(ctx, &service.looked.held)
	service.looked.at = minute
	if scheduled {
		_, _ = db.ExecContext(ctx, `INSERT INTO schedule_clock (id, at) VALUES (1, ?) ON CONFLICT (id) DO UPDATE SET at = excluded.at`, stamp(minute))
	} else if written {
		// Left behind, it would have the first schedule an app brings look back past the app.
		_, _ = db.ExecContext(ctx, `DELETE FROM schedule_clock`)
	}
	// A piece a minute of those past their days (pieces.go).
	_ = deleteOnePiece(ctx, db, "schedule_runs", `due_at < ?`, stamp(now.Add(-runsKept)))
}

// scheduleLook is the minute the schedules were last looked at, had by who looks:
// their loop, or a try that goes on in time (try_time.go).
type scheduleLook struct {
	mu sync.Mutex
	at time.Time
	// back is the clock found put back, and waited for (clock_back.go).
	back clockback.Back
	// held is what came due and waits for disk space to be put down (disk_room.go).
	held timesHeld
}

// dueIn is the latest minute after looked, up to minute, a schedule comes due at on a clock.
func dueIn(parsed *cron.Schedule, clock *time.Location, looked, minute time.Time) (time.Time, bool) {
	for at := minute; at.After(looked); at = at.Add(-time.Minute) {
		if parsed.IsDue(cron.NewMoment(at.In(clock))) {
			return at, true
		}
	}
	return time.Time{}, false
}

// queueSchedule puts down the runs of a schedule that came due after looked, up
// to minute; asked again, it is the same runs. Its error is what kept them
// from being put down.
func (service *Service) queueSchedule(ctx context.Context, app *installed, each schedule, looked, minute time.Time) error {
	parsed, err := cron.NewSchedule(each.Cron)
	if err != nil {
		return nil
	}
	// Whose run came due, and when, is found out before the write below begins:
	// it reads everyone's clock, and most minutes nothing is due.
	whose, came := []string{}, []time.Time{}
	if each.PerPerson {
		for _, userID := range service.scheduledPeople(ctx, app, each.Key) {
			if due, comes := dueIn(parsed, service.clock(ctx, userID), looked, minute); comes {
				whose, came = append(whose, userID), append(came, due)
			}
		}
	} else {
		clock := time.Local
		if each.TimeZone != "" {
			if clock, err = time.LoadLocation(each.TimeZone); err != nil {
				return nil
			}
		}
		if due, comes := dueIn(parsed, clock, looked, minute); comes {
			whose, came = append(whose, ""), append(came, due)
		}
	}
	if len(whose) == 0 {
		return nil
	}
	// The people whose run came due go in at once, in one write.
	return service.keepNote(ctx, func() error {
		tx, err := service.records().BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		for index, userID := range whose {
			due := stamp(came[index])
			if _, err := tx.ExecContext(ctx, `INSERT INTO schedule_runs (app_id, schedule, user_id, due_at, state, turn) VALUES (?, ?, ?, ?, 'waiting', ?)
				ON CONFLICT DO NOTHING`, actorID(app.manifest.ID), each.Key, userID, due, turnOf(due, userID)); err != nil {
				return err
			}
		}
		return tx.Commit()
	})
}

// clock is a person's clock, the server's when theirs isn't known. It is kept
// for clockKept: the schedules look at every person who uses an app each
// minute, and a clock is a read of the person's settings and of a zone file.
func (service *Service) clock(ctx context.Context, userID string) *time.Location {
	if service.checks.Clock == nil {
		return time.Local
	}
	service.clocks.mu.Lock()
	kept, held := service.clocks.kept[userID]
	service.clocks.mu.Unlock()
	if held && appNow().Before(kept.until) {
		return kept.clock
	}
	clock := service.checks.Clock(ctx, userID)
	service.clocks.mu.Lock()
	if service.clocks.kept == nil || len(service.clocks.kept) > maxClocksKept {
		service.clocks.kept = map[string]keptClock{}
	}
	service.clocks.kept[userID] = keptClock{clock: clock, until: appNow().Add(clockKept)}
	service.clocks.mu.Unlock()
	return clock
}

const (
	clockKept     = time.Hour
	maxClocksKept = 100_000
)

// clocks are people's clocks as last read.
type clocks struct {
	mu   sync.Mutex
	kept map[string]keptClock
}

type keptClock struct {
	clock *time.Location
	until time.Time
}

// scheduledPeople are those who used the app and didn't turn the schedule off.
func (service *Service) scheduledPeople(ctx context.Context, app *installed, key string) []string {
	rows, err := service.records().QueryContext(ctx, `SELECT user_id FROM app_people WHERE slug = ?
		AND user_id NOT IN (SELECT user_id FROM schedules_off WHERE app_id = ? AND schedule = ?) ORDER BY user_id`,
		app.manifest.Slug, actorID(app.manifest.ID), key)
	if err != nil {
		return nil
	}
	defer rows.Close()
	people := []string{}
	for rows.Next() {
		userID := ""
		if rows.Scan(&userID) == nil {
			people = append(people, userID)
		}
	}
	return people
}

// scheduleOf is a schedule as its person sees it on the app's page.
type scheduleOf struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	On   bool   `json:"on"`
}

// schedulesOf are the schedules an app runs for a person.
func (service *Service) schedulesOf(ctx context.Context, app *installed, userID, language string) []scheduleOf {
	shown := []scheduleOf{}
	for _, each := range app.manifest.Schedules {
		if !each.PerPerson {
			continue
		}
		shown = append(shown, scheduleOf{Key: each.Key, Name: nameIn(each.Name, language), On: !service.scheduleOff(ctx, app, each.Key, userID)})
	}
	return shown
}

// scheduleOff says a person turned one of an app's schedules off.
func (service *Service) scheduleOff(ctx context.Context, app *installed, key, userID string) bool {
	off := false
	_ = service.records().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schedules_off WHERE app_id = ? AND schedule = ? AND user_id = ?)`,
		actorID(app.manifest.ID), key, userID).Scan(&off)
	return off
}

// switchSchedule turns a schedule on or off for its person: {"key": "…", "on": false}.
func (service *Service) switchSchedule(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	asked := struct {
		Key string `json:"key"`
		On  *bool  `json:"on"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.On == nil ||
		!slices.ContainsFunc(app.manifest.Schedules, func(each schedule) bool { return each.PerPerson && each.Key == asked.Key }) {
		refuse(response, http.StatusBadRequest, "schedule_invalid", `Turning a schedule on or off takes {"key": "…", "on": true}, one the app runs for each person.`)
		return
	}
	statement := `INSERT INTO schedules_off (app_id, schedule, user_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`
	if *asked.On {
		statement = `DELETE FROM schedules_off WHERE app_id = ? AND schedule = ? AND user_id = ?`
	}
	if _, err := service.records().ExecContext(request.Context(), statement, actorID(app.manifest.ID), asked.Key, identity.UserID); err != nil {
		refuse(response, http.StatusInternalServerError, "schedule_unkept", "It wasn't kept.")
		return
	}
	answer(response, map[string]any{"ok": true, "on": *asked.On})
}

// scheduleNames are what an app does at set times, named in a language.
func scheduleNames(manifest Manifest, language string) []string {
	names := []string{}
	for _, each := range manifest.Schedules {
		names = append(names, nameIn(each.Name, language))
	}
	return names
}

// failedRun is the last run of an app's schedules that failed in a day, for
// the administrator.
type failedRun struct {
	Name  string `json:"name"`
	At    string `json:"at"`
	Error string `json:"error"`
}

func (service *Service) lastFailure(ctx context.Context, app *installed, language string) *failedRun {
	key, failed := "", failedRun{}
	err := service.records().QueryRowContext(ctx, `SELECT schedule, ended_at, error FROM schedule_runs WHERE app_id = ? AND state = 'failed' AND due_at >= ?
		ORDER BY ended_at DESC LIMIT 1`, actorID(app.manifest.ID), stamp(appNow().Add(-24*time.Hour))).Scan(&key, &failed.At, &failed.Error)
	if err != nil {
		return nil
	}
	failed.Name = key
	for _, each := range app.manifest.Schedules {
		if each.Key == key {
			failed.Name = nameIn(each.Name, language)
		}
	}
	return &failed
}

// scheduleTrouble is what didn't run of one of an app's schedules in the last
// day: runs skipped, each with why, and runs that failed.
type scheduleTrouble struct {
	Name    string `json:"name"`
	Skipped int    `json:"skipped"`
	Failed  int    `json:"failed"`
}

// troubles are an app's schedules' troubles of the last day, for its administrator.
func (service *Service) troubles(ctx context.Context, app *installed, language string) []scheduleTrouble {
	rows, err := service.records().QueryContext(ctx, `SELECT schedule, state, COUNT(*) FROM schedule_runs
		WHERE app_id = ? AND state IN ('skipped', 'failed') AND ended_at >= ? GROUP BY schedule, state ORDER BY schedule`,
		actorID(app.manifest.ID), stamp(appNow().Add(-24*time.Hour)))
	if err != nil {
		return nil
	}
	defer rows.Close()
	troubles := []scheduleTrouble{}
	for rows.Next() {
		key, state, count := "", "", 0
		if rows.Scan(&key, &state, &count) != nil {
			continue
		}
		name := key
		for _, each := range app.manifest.Schedules {
			if each.Key == key {
				name = nameIn(each.Name, language)
			}
		}
		if len(troubles) == 0 || troubles[len(troubles)-1].Name != name {
			troubles = append(troubles, scheduleTrouble{Name: name})
		}
		if state == "skipped" {
			troubles[len(troubles)-1].Skipped = count
		} else {
			troubles[len(troubles)-1].Failed = count
		}
	}
	return troubles
}

// dropSchedules lets go of the runs and switches of an app ("" for every
// app) for a person ("" for everyone).
func (service *Service) dropSchedules(ctx context.Context, appID, userID string) error {
	errs := []error{}
	for _, table := range []string{"schedule_runs", "schedules_off"} {
		_, err := service.records().ExecContext(ctx, `DELETE FROM `+table+` WHERE (? = '' OR app_id = ?) AND (? = '' OR user_id = ?)`, appID, appID, userID, userID)
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
