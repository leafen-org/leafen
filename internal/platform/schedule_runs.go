package platform

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
)

// The runs of the apps' schedules (schedules.go) that came due and wait in
// platform.db: each app's in batches of its own, and one made as its person.

type waitingRun struct {
	app, schedule, user, due string
}

// errPersonMayNot is a person's run that they, or whom the app is given to, don't let go now.
var errPersonMayNot = errors.New("the person may not use the app as this now")

// runsWindow is how many of an app's waiting runs a batch of its own takes up.
const runsWindow = 400

// runWaiting starts a batch of each app's runs that wait, unless one of its
// is under way: the apps' batches go side by side, so one app's many runs, or
// slow ones, hold back no other's, and none waits for another's batch to end.
// The batches outlast it, for as long as ctx: the server's (openings), never a
// request's. Nothing that waits is dropped for waiting long. Among an app's
// runs due at one moment the order of the people changes each time, so the
// same people aren't always last; a person's run that waits behind a later
// one of the same schedule gives it its place.
func (service *Service) runWaiting(ctx context.Context) {
	rows, err := service.records().QueryContext(ctx, `SELECT app_id, max(state = 'running') FROM schedule_runs WHERE state IN ('waiting', 'running') GROUP BY app_id`)
	if err != nil {
		return
	}
	// The apps, each with whether one of its runs says it is under way.
	apps := map[string]bool{}
	for rows.Next() {
		app, running := "", false
		if rows.Scan(&app, &running) == nil {
			apps[app] = running
		}
	}
	rows.Close()
	for app, running := range apps {
		end, begun := service.batches.Begin(app)
		if !begun {
			service.pressBatch(ctx, app)
			continue
		}
		go func() {
			defer end()
			defer service.caughtUp(ctx, app)
			guarded("a batch of scheduled runs", func() {
				if running {
					service.endLeftRunning(ctx, app)
				}
				service.runBatch(ctx, app)
			})
		}()
	}
}

// endLeftRunning ends the runs of an app that say they are under way as a
// batch of its begins, when none is: how they ended couldn't be kept (settleRun).
// They may have done something, so they aren't run again.
func (service *Service) endLeftRunning(ctx context.Context, app string) {
	if _, err := service.records().ExecContext(ctx, `UPDATE schedule_runs SET state = 'failed', error = 'how it ended could not be kept', ended_at = ?
		WHERE state = 'running' AND app_id = ?`, stamp(appNow()), app); err != nil {
		unsettled("a schedule's", app, err)
	}
}

// endCutOff ends the runs that were under way as the server stopped, as it
// starts. They may have done something, so they aren't run again but where
// the app says that done twice is the same (schedule.Repeatable): such a one
// waits once more (tries), and no more than once, so that one the server went
// down of doesn't take it down for good. What came back with a backup is
// passed over before (passTimes).
func (service *Service) endCutOff(ctx context.Context) {
	for _, app := range service.installedApps() {
		for _, each := range app.manifest.Schedules {
			if each.Repeatable {
				// dropped write: one that can't be put down ends below, as any other
				_, _ = service.records().ExecContext(ctx, `UPDATE schedule_runs SET state = 'waiting', tries = tries + 1
					WHERE state = 'running' AND tries = 0 AND app_id = ? AND schedule = ?`, actorID(app.manifest.ID), each.Key)
			}
		}
	}
	// dropped write: what still says it is under way ends as its app's next batch begins (endLeftRunning)
	_, _ = service.records().ExecContext(ctx, `UPDATE schedule_runs SET state = 'failed', error = 'the server stopped', ended_at = ? WHERE state = 'running'`, stamp(appNow()))
}

// runBatch runs what waits of an app, as many side by side as an app may have
// under way where the server has room (later_line.go; elsewhere the second
// waits its turn there), and returns once it is done.
func (service *Service) runBatch(ctx context.Context, app string) {
	places := make(chan struct{}, maxAppSecond)
	for _, each := range service.inTurn(ctx, service.waitingRuns(ctx, app)) {
		places <- struct{}{}
		done, started := service.running()
		if !started {
			<-places
			break
		}
		go func() {
			defer func() { <-places }()
			defer done()
			service.runOne(ctx, each)
		}()
	}
	for range maxAppSecond {
		places <- struct{}{}
	}
}

// pressBatch has an app whose batch under way falls behind go on at two places
// (press), till it has caught up (caughtUp): some of its set times came due
// since the runs that wait of it did.
func (service *Service) pressBatch(ctx context.Context, app string) {
	behind := false
	// dropped read: unread, it goes on at the pace it has till the next look
	if service.records().QueryRowContext(ctx, `SELECT coalesce(min(due_at) < max(due_at), 0) FROM schedule_runs WHERE state = 'waiting' AND app_id = ?`, app).Scan(&behind) == nil && behind {
		service.pressed(app, true)
	}
}

// caughtUp has an app that fell behind go on at that pace until nothing of
// its set times waits any more: what came due during a batch that was late is
// late itself as the next begins.
func (service *Service) caughtUp(ctx context.Context, app string) {
	waits := true
	// dropped read: unread, it goes on at the pace it has till the next batch ends
	if service.records().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schedule_runs WHERE state = 'waiting' AND app_id = ?)`, app).Scan(&waits) == nil && !waits {
		service.pressed(app, false)
	}
}

// pressed tells the line of an app named as its runs are (actorID).
func (service *Service) pressed(app string, behind bool) {
	if installed, held := service.appByActor(app); held {
		service.line.press(installed.manifest.ID, behind)
	}
}

// waitingRuns are what a batch of an app's runs, its earliest first and,
// among those due at one moment, in the order of their turns, which changes
// with the moment (turnOf), so the same people aren't the last of every one.
func (service *Service) waitingRuns(ctx context.Context, app string) []waitingRun {
	waiting := []waitingRun{}
	rows, err := service.records().QueryContext(ctx, `SELECT app_id, schedule, user_id, due_at FROM schedule_runs WHERE state = 'waiting' AND app_id = ?
		ORDER BY due_at, turn LIMIT ?`, app, runsWindow)
	if err != nil {
		return waiting
	}
	defer rows.Close()
	for rows.Next() {
		each := waitingRun{}
		if rows.Scan(&each.app, &each.schedule, &each.user, &each.due) == nil {
			waiting = append(waiting, each)
		}
	}
	return waiting
}

// turnOf is a run's place among those due at its moment: a digest of the
// moment and the person, so the order of the people changes each time.
func turnOf(due, userID string) int64 {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(due + "\x00" + userID))
	return int64(hash.Sum64() >> 1)
}

// settleRun keeps where a run stands now, and why; it says whether it was kept.
func (service *Service) settleRun(ctx context.Context, each waitingRun, state, why string) bool {
	ctx, done := toSettle(ctx)
	defer done()
	err := service.keepNote(ctx, func() error {
		_, err := service.records().ExecContext(ctx, `UPDATE schedule_runs SET state = ?, error = ?, ended_at = ? WHERE app_id = ? AND schedule = ? AND user_id = ? AND due_at = ?`,
			state, why, stamp(appNow()), each.app, each.schedule, each.user, each.due)
		return err
	})
	if err != nil {
		unsettled("the schedule "+each.schedule+"'s", each.app, err)
	}
	return err == nil
}

// runOne makes one run, and keeps what came of it.
func (service *Service) runOne(ctx context.Context, each waitingRun) {
	settle := func(state, why string) bool {
		// Cut off as the server stops, one that didn't come to its end stays as
		// it stands: under way, or waiting still (startSchedules).
		return ctx.Err() != nil && state != "done" || service.settleRun(ctx, each, state, why)
	}
	// A run that panics fails alone, saying where its panic was logged (guard.go).
	defer func() {
		if recovered := recover(); recovered != nil {
			settle("failed", (&panicked{where: "the run", reference: logPanic("a scheduled run of "+each.app, recovered)}).Error())
		}
	}()
	due, err := time.Parse(time.RFC3339, each.due)
	app, held := service.appByActor(each.app)
	if err != nil || !held || app.data == nil {
		settle("skipped", "the app isn't there, or its data can't be used")
		return
	}
	at := slices.IndexFunc(app.manifest.Schedules, func(other schedule) bool { return other.Key == each.schedule })
	if at < 0 {
		settle("skipped", "the app's version has no such schedule")
		return
	}
	person, clock := account.Identity{}, time.Local
	// It is under way once it has its place, no sooner: one the server stopped
	// on while it waited for it did nothing, and goes when the server is back.
	// One whose beginning can't be kept doesn't begin (errUnnoted).
	stands := func(context.Context, *installed) error {
		if !settle("running", "") {
			return errUnnoted
		}
		return nil
	}
	if each.user != "" {
		may := false
		if person, may = service.scheduledAs(ctx, app, each.schedule, each.user); !may {
			settle("skipped", errPersonMayNot.Error())
			return
		}
		clock = service.clock(ctx, each.user)
		begins := stands
		stands = func(ctx context.Context, app *installed) error {
			if _, may := service.scheduledAs(ctx, app, each.schedule, each.user); !may {
				return errPersonMayNot
			}
			return begins(ctx, app)
		}
	}
	told := map[string]any{"schedule": map[string]string{"key": each.schedule, "due": due.In(clock).Format(time.RFC3339)}}
	_, err = service.perform(ctx, performance{app: app, person: person, action: app.manifest.Schedules[at].Action, by: bySchedule, told: told, stands: stands, line: scheduleRun})
	// What it waited for came too late: the app was stopped, or the person took back what they let it do.
	if stopped := (appPaused{}); errors.As(err, &stopped) || errors.Is(err, errPersonMayNot) {
		settle("skipped", err.Error())
		return
	}
	// It was made for the version before: made again for this one.
	if errors.Is(err, errOtherVersion) {
		service.runOne(ctx, each)
		return
	}
	// Nothing ran: it waits for the next batch, however often it finds the app
	// or the engine too busy, until a later run of its schedule takes its place (inTurn).
	if tooBusy(err) {
		settle("waiting", "")
		return
	}
	if err != nil {
		message, _, _ := strings.Cut(err.Error(), "\n")
		settle("failed", message)
		return
	}
	settle("done", "")
}

// inTurn orders an app's runs that wait: by when they came due, and the
// people due at one moment in an order that changes with the moment. A run
// behind a later one of the same schedule for the same person is skipped,
// saying so.
func (service *Service) inTurn(ctx context.Context, waiting []waitingRun) []waitingRun {
	key := func(each waitingRun) string { return each.schedule + "\x00" + each.user }
	latest := map[string]string{}
	for _, each := range waiting {
		latest[key(each)] = max(latest[key(each)], each.due)
	}
	ordered := []waitingRun{}
	for _, each := range waiting {
		if each.due != latest[key(each)] {
			service.settleRun(ctx, each, "skipped", "a later run of it took its place")
			continue
		}
		ordered = append(ordered, each)
	}
	slices.SortStableFunc(ordered, func(one, other waitingRun) int {
		return cmp.Or(strings.Compare(one.due, other.due), cmp.Compare(turnOf(one.due, one.user), turnOf(other.due, other.user)))
	})
	return ordered
}

// scheduledAs is a person a schedule's run goes as: who may use the app, let
// it all it asks to do as them in the server's services, and didn't turn the
// schedule off. Another app it asks for, which may come and go as the
// administrator installs it, holds no run back: a call of it is refused alone.
func (service *Service) scheduledAs(ctx context.Context, app *installed, key, userID string) (account.Identity, bool) {
	if service.scheduleOff(ctx, app, key, userID) {
		return account.Identity{}, false
	}
	person, err := service.unaskedAs(ctx, app, userID)
	return person, err == nil
}

// wantsUnasked is what a person lets an app do for it to run as them with no
// request of theirs: all it asks to do in the server's services. Another app
// it asks for holds no run back, nor does an invitation: without their leave
// the mail gives its date alone.
func (service *Service) wantsUnasked(ctx context.Context, app *installed) account.AppAccess {
	wants := asking(service.uses(ctx, app.manifest, ""))
	delete(wants, account.AppInvitations)
	return wants
}

// unaskedAs is the person an app runs as with no request of theirs, at a set
// time or for a database it follows: who may use it and lets it all it asks
// for as them now, else errPersonMayNot. Any other error is a read that failed
// (account.ErrAppNotRun).
func (service *Service) unaskedAs(ctx context.Context, app *installed, userID string) (account.Identity, error) {
	unread := func(err error) (account.Identity, error) {
		return account.Identity{}, fmt.Errorf("%w: %w", account.ErrAppNotRun, err)
	}
	may, err := service.mayStay(ctx, app, userID)
	if err != nil {
		return unread(err)
	}
	held, err := service.allowed(ctx, app, userID)
	if err != nil {
		return unread(err)
	}
	if !may || !held.Covers(service.wantsUnasked(ctx, app)) || service.checks.Accounts == nil {
		return account.Identity{}, errPersonMayNot
	}
	found, err := service.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
	switch {
	case err != nil:
		return unread(err)
	case len(found) != 1:
		return account.Identity{}, errPersonMayNot
	}
	return account.Identity{UserID: userID, Name: found[0].Name, Email: found[0].Email}, nil
}
