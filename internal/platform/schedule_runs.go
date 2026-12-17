package platform

import (
	"cmp"
	"context"
	"errors"
	"hash/fnv"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
)

// The runs of the apps' schedules (schedules.go) that came due and wait in
// platform.db: whose turn it is, and one made as its person.

type waitingRun struct {
	app, schedule, user, due string
	tries                    int
}

// runWaiting runs what waits, a few side by side, and returns once it is done.
// Nothing that waits is dropped for waiting long: the apps take turns, so one
// app's many runs don't hold back another's, and among the runs due at one
// moment the order of the people changes each time, so the same people aren't
// always last; a person's run that waits behind a later one of the same
// schedule gives it its place.
func (service *Service) runWaiting(ctx context.Context) {
	waiting := service.waitingRuns(ctx)
	waiting = service.inTurn(ctx, waiting)
	places := make(chan struct{}, runsAtOnce)
	for _, each := range waiting {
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
	for range runsAtOnce {
		places <- struct{}{}
	}
}

// runsWindow is about how many waiting runs a batch takes up.
const runsWindow = 400

// waitingRuns are what a batch runs: each app with runs waiting takes its
// share of runsWindow, its earliest first and, among those due at one
// moment, in the order of their turns, which changes with the moment
// (turnOf) — so a batch's room is the apps' alike, and the same people
// aren't the last of every moment.
func (service *Service) waitingRuns(ctx context.Context) []waitingRun {
	db := service.records()
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT app_id FROM schedule_runs WHERE state = 'waiting'`)
	if err != nil {
		return nil
	}
	apps := []string{}
	for rows.Next() {
		app := ""
		if rows.Scan(&app) == nil {
			apps = append(apps, app)
		}
	}
	rows.Close()
	waiting := []waitingRun{}
	if len(apps) == 0 {
		return waiting
	}
	share := max(runsWindow/len(apps), runsAtOnce)
	for _, app := range apps {
		rows, err := db.QueryContext(ctx, `SELECT app_id, schedule, user_id, due_at, tries FROM schedule_runs WHERE state = 'waiting' AND app_id = ?
			ORDER BY due_at, turn LIMIT ?`, app, share)
		if err != nil {
			continue
		}
		for rows.Next() {
			each := waitingRun{}
			if rows.Scan(&each.app, &each.schedule, &each.user, &each.due, &each.tries) == nil {
				waiting = append(waiting, each)
			}
		}
		rows.Close()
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

// runOne makes one run, and keeps what came of it.
func (service *Service) runOne(ctx context.Context, each waitingRun) {
	db := service.records()
	settle := func(state, why string) {
		_, _ = db.ExecContext(ctx, `UPDATE schedule_runs SET state = ?, error = ?, ended_at = ? WHERE app_id = ? AND schedule = ? AND user_id = ? AND due_at = ?`,
			state, why, stamp(time.Now()), each.app, each.schedule, each.user, each.due)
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
	if each.user != "" {
		may := false
		if person, may = service.scheduledAs(ctx, app, each.user); !may {
			settle("skipped", "the person may not use the app as this now")
			return
		}
		clock = service.clock(ctx, each.user)
	}
	settle("running", "")
	told := map[string]any{"schedule": map[string]string{"key": each.schedule, "due": due.In(clock).Format(time.RFC3339)}}
	_, err = service.perform(ctx, performance{app: app, person: person, action: app.manifest.Schedules[at].Action, told: told})
	// An engine too busy for it gets one more turn.
	if (errors.Is(err, errAppBusy) || errors.Is(err, appengine.ErrBusy)) && each.tries == 0 {
		_, _ = db.ExecContext(ctx, `UPDATE schedule_runs SET state = 'waiting', tries = 1 WHERE app_id = ? AND schedule = ? AND user_id = ? AND due_at = ?`,
			each.app, each.schedule, each.user, each.due)
		return
	}
	if err != nil {
		message, _, _ := strings.Cut(err.Error(), "\n")
		settle("failed", message)
		return
	}
	settle("done", "")
}

// inTurn orders the runs that wait: the apps by turns, and the people due at
// one moment in an order that changes with the moment. A run behind a later
// one of the same schedule for the same person is skipped, saying so.
func (service *Service) inTurn(ctx context.Context, waiting []waitingRun) []waitingRun {
	latest := map[string]string{}
	for _, each := range waiting {
		key := each.app + "\x00" + each.schedule + "\x00" + each.user
		if each.due > latest[key] {
			latest[key] = each.due
		}
	}
	byApp, apps := map[string][]waitingRun{}, []string{}
	for _, each := range waiting {
		if each.due != latest[each.app+"\x00"+each.schedule+"\x00"+each.user] {
			_, _ = service.records().ExecContext(ctx, `UPDATE schedule_runs SET state = 'skipped', error = 'a later run of it took its place', ended_at = ?
				WHERE app_id = ? AND schedule = ? AND user_id = ? AND due_at = ?`, stamp(time.Now()), each.app, each.schedule, each.user, each.due)
			continue
		}
		if _, seen := byApp[each.app]; !seen {
			apps = append(apps, each.app)
		}
		byApp[each.app] = append(byApp[each.app], each)
	}
	turn := func(each waitingRun) int64 { return turnOf(each.due, each.user) }
	for _, app := range apps {
		slices.SortStableFunc(byApp[app], func(one, other waitingRun) int {
			if one.due != other.due {
				return strings.Compare(one.due, other.due)
			}
			return cmp.Compare(turn(one), turn(other))
		})
	}
	ordered := []waitingRun{}
	for len(ordered) < len(waiting) {
		took := false
		for _, app := range apps {
			if runs := byApp[app]; len(runs) > 0 {
				ordered, byApp[app], took = append(ordered, runs[0]), runs[1:], true
			}
		}
		if !took {
			break
		}
	}
	return ordered
}

// scheduledAs is a person a run goes as: who may use the app, and let it all
// it asks to do as them.
func (service *Service) scheduledAs(ctx context.Context, app *installed, userID string) (account.Identity, bool) {
	if service.checks.MayAct != nil {
		if may, err := service.checks.MayAct(ctx, userID); err != nil || !may {
			return account.Identity{}, false
		}
	}
	held, err := service.allowed(ctx, app, userID)
	if err != nil || !held.Covers(asking(service.uses(ctx, app.manifest.Uses, ""))) || !service.mayUse(ctx, app, userID) || service.checks.Accounts == nil {
		return account.Identity{}, false
	}
	found, err := service.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
	if err != nil || len(found) != 1 {
		return account.Identity{}, false
	}
	return account.Identity{UserID: userID, Name: found[0].Name, Email: found[0].Email}, true
}
