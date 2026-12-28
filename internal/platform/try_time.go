package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/cron"

	"leafen.org/leafen/internal/tryapps"
)

// The apps' clock put ahead. It isn't set to a time and left there: a month of
// a daily schedule is thirty runs, and one that failed is tried again after a
// minute and after four. So it goes from one moment something is due at to the
// next, and at each waits until all that came due has run, by the same line and
// the same runners as on any server. What runs at a moment finds the clock
// there, and what it sets for later is found on the way.

const (
	// tryStretch is how long one request puts the clock ahead for: what is left
	// is said, for the next to go on with.
	tryStretch = 25 * time.Second
	// tryMostRuns is how many runs one request waits for.
	tryMostRuns = 500
	// tryFurthest is as far ahead as what an app does later may be.
	tryFurthest = laterMost
	// mostWaitsSaid is how much of what waits is said.
	mostWaitsSaid = 50
)

// tryWait is something an app is to do, as whoever makes it reads it.
type tryWait struct {
	App    string `json:"app"`
	Action string `json:"action"`
	// By is what will set it going: a job, a schedule or a hook.
	By    string `json:"by"`
	Which string `json:"which,omitempty"`
	At    string `json:"at"`
	// Try is which try it is next, and Error why the last failed.
	Try   int    `json:"try,omitempty"`
	Error string `json:"error,omitempty"`
	// For is whose run it will be: a person's, a guest's, the app's own.
	For string `json:"for,omitempty"`
	at  time.Time
}

// tryTime puts the clock ahead: {"to": "2026-12-24T09:00:00+09:00"} or
// {"ahead": "72h"}, further than it stands. It answers what ran on the way;
// more says it stopped before it was there, and asked again with the same "to"
// goes on.
func (service *Service) tryTime(response http.ResponseWriter, request *http.Request) {
	if _, ok := service.triesHere(response, request); !ok {
		return
	}
	asked := struct{ To, Ahead string }{}
	from := appNow()
	to, err := from, readJSON(request, &asked)
	switch {
	case err != nil:
	case asked.To != "":
		to, err = time.Parse(time.RFC3339, asked.To)
	default:
		ahead := time.Duration(0)
		ahead, err = time.ParseDuration(asked.Ahead)
		to = from.Add(ahead)
	}
	switch {
	case err != nil:
		refuse(response, http.StatusBadRequest, "time_invalid", `The apps' clock is put ahead with {"to": "2026-12-24T09:00:00+09:00"} or {"ahead": "72h"}.`)
		return
	case to.Before(from.Add(-time.Minute)):
		refuse(response, http.StatusBadRequest, "time_back", "The apps' clock stands at "+from.Format(time.RFC3339)+" and only goes ahead: start another server to begin again.")
		return
	case to.After(from.Add(tryFurthest)):
		refuse(response, http.StatusBadRequest, "time_far", "The apps' clock is put ahead a year at a time at most.")
		return
	}
	if !service.tries.moving.TryLock() {
		refuse(response, http.StatusConflict, "time_moving", "The apps' clock is being put ahead already.")
		return
	}
	defer service.tries.moving.Unlock()
	ctx := request.Context()
	tryapps.Here().Moving()
	_, before := service.tries.since(0)
	more, err := service.tryUntil(ctx, to, before)
	runs, last := service.tries.since(before)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "time_stopped", "The apps' clock stopped at "+appNow().Format(time.RFC3339)+": "+err.Error())
		return
	}
	said := clockSaid(tryapps.Here())
	waits, err := service.tryWaits(ctx, mostWaitsSaid)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "tries_unread", err.Error())
		return
	}
	said["from"], said["to"], said["more"], said["ran"], said["last"], said["waits"] = from.Format(time.RFC3339), to.Format(time.RFC3339), more, runs, last, waits
	answer(response, said)
}

// tryUntil goes to a time from one moment something is due at to the next; it
// says whether it stopped before, for having gone on long enough.
func (service *Service) tryUntil(ctx context.Context, to time.Time, before int) (more bool, err error) {
	over := time.Now().Add(tryStretch)
	for {
		if quiet, err := service.tryQuiet(ctx, over); err != nil || !quiet {
			return true, err
		}
		if !appNow().Before(to) {
			return false, nil
		}
		if _, count := service.tries.since(before); count-before >= tryMostRuns || time.Now().After(over) {
			return true, nil
		}
		next, err := service.tryNext(ctx, appNow(), to)
		if err != nil {
			return false, err
		}
		// A moment past it, so that what is due at it is due.
		stood := appNow()
		if err := tryapps.Here().MoveTo(next.Add(2 * time.Millisecond)); err != nil {
			return false, err
		}
		if err := service.pushesSooner(service.openings.Now(), appNow().Sub(stood)); err != nil {
			return false, err
		}
	}
}

// tryQuiet has all that is due now run, and waits until it did, while there is
// time: false where there was none left. What runs is the server's, as on any:
// whoever put the clock ahead may break that off, and it goes on to its end.
func (service *Service) tryQuiet(ctx context.Context, over time.Time) (bool, error) {
	server, rest := service.openings.Now(), 2*time.Millisecond
	for {
		service.queueDue(server, appNow())
		service.runWaiting(server)
		service.wakeLater()
		service.wakeHooks()
		due, err := service.tryDue(ctx)
		if err != nil || !due {
			return !due, err
		}
		if time.Now().After(over) {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(rest):
			rest = min(rest*2, 100*time.Millisecond)
		}
	}
}

// tryDue says whether something of the apps' is due now, or runs.
func (service *Service) tryDue(ctx context.Context) (bool, error) {
	if service.line.busy() {
		return true, nil
	}
	var failed error
	due := false
	service.eachLater(func(app *installed) {
		if due || failed != nil || !app.runs() || app.data.unsettled.Load() {
			return
		}
		for row := range app.data.laterNext {
			_, found, err := app.data.firstLater(ctx, row, app.manifest.laterActions(), appNow())
			due, failed = due || found, err
		}
	})
	if due || failed != nil {
		return due, failed
	}
	waits := false
	if err := service.records().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schedule_runs WHERE state IN ('waiting', 'running'))
		OR ? AND EXISTS (SELECT 1 FROM `+mailOutbox+` WHERE status IN ('pending', 'claimed'))
		OR EXISTS (SELECT 1 FROM `+pushOutbox+` WHERE status = 'pending' AND attempts = 0 AND next_attempt_at <= ?)`, !service.mailsHeld(ctx), time.Now().UnixMilli()).Scan(&waits); err != nil || waits {
		return waits, err
	}
	return len(service.hookedApps(ctx)) > 0, nil
}

// busy says a run stands in the line, or goes by it.
func (line *waitingLine) busy() bool {
	line.mu.Lock()
	defer line.mu.Unlock()
	return line.under > 0 || len(line.waiting) > 0
}

// tryNext is the first moment after now something is due at, or to.
func (service *Service) tryNext(ctx context.Context, now, to time.Time) (time.Time, error) {
	next := to
	waits, err := service.tryKept(ctx, now, 1)
	if err != nil {
		return next, err
	}
	for _, each := range waits {
		if each.at.Before(next) {
			next = each.at
		}
	}
	push, wall := sql.NullInt64{}, time.Now()
	if err := service.records().QueryRowContext(ctx, `SELECT min(next_attempt_at) FROM `+pushOutbox+` WHERE status = 'pending' AND next_attempt_at > ?`, wall.UnixMilli()).Scan(&push); err != nil {
		return next, err
	}
	if at := now.Add(time.UnixMilli(push.Int64).Sub(wall)); push.Valid && at.Before(next) {
		next = at
	}
	for _, app := range service.installedApps() {
		if !app.runs() {
			continue
		}
		for _, each := range app.manifest.Schedules {
			for _, clock := range service.scheduleClocks(ctx, app, each) {
				if at, comes := nextOf(each, clock, now, next); comes {
					next = at
				}
			}
		}
	}
	return next, nil
}

// pushesSooner has the pushes that wait go by as much sooner as the apps' clock
// was put ahead: their line goes by the wall's.
func (service *Service) pushesSooner(ctx context.Context, by time.Duration) error {
	if _, err := service.records().ExecContext(ctx, `UPDATE `+pushOutbox+` SET next_attempt_at = max(next_attempt_at - ?, 0) WHERE status = 'pending'`, by.Milliseconds()); err != nil {
		return err
	}
	service.notices.mu.Lock()
	push := service.notices.push
	service.notices.mu.Unlock()
	if push != nil {
		push.Wake()
	}
	return nil
}

// scheduleClocks are the clocks a schedule goes by: its zone's, or each of its people's.
func (service *Service) scheduleClocks(ctx context.Context, app *installed, each schedule) []*time.Location {
	if !each.PerPerson {
		clock := time.Local
		if each.TimeZone != "" {
			if zone, err := time.LoadLocation(each.TimeZone); err == nil {
				clock = zone
			}
		}
		return []*time.Location{clock}
	}
	clocks := []*time.Location{}
	for _, userID := range service.scheduledPeople(ctx, app, each.Key) {
		clock := service.clock(ctx, userID)
		if !slices.ContainsFunc(clocks, func(other *time.Location) bool { return other.String() == clock.String() }) {
			clocks = append(clocks, clock)
		}
	}
	return clocks
}

// nextOf is the first minute after now, before most, a schedule comes due at on a clock.
func nextOf(each schedule, clock *time.Location, now, most time.Time) (time.Time, bool) {
	parsed, err := cron.NewSchedule(each.Cron)
	if err != nil {
		return time.Time{}, false
	}
	for at := now.Truncate(time.Minute).Add(time.Minute); at.Before(most); at = at.Add(time.Minute) {
		if parsed.IsDue(cron.NewMoment(at.In(clock))) {
			return at, true
		}
	}
	return time.Time{}, false
}

// tryKept is what is kept to be done after a time, the first of each app and
// kind up to most: its later jobs, and the webhooks' calls to be tried again.
func (service *Service) tryKept(ctx context.Context, after time.Time, most int) ([]tryWait, error) {
	waits := []tryWait{}
	var failed error
	service.eachLater(func(app *installed) {
		if failed != nil || !app.runs() {
			return
		}
		rows, err := app.data.laterAfter(ctx, app.manifest.laterActions(), after, most)
		if failed = err; err != nil {
			return
		}
		for _, each := range rows {
			waits = append(waits, tryWait{App: app.manifest.Slug, Action: each.Action, By: byJob, Which: each.ID, Try: each.Tries + 1, Error: whyFailed(each.why),
				For: service.laterFor(ctx, each.laterRow), at: time.UnixMilli(max(each.Next, after.UnixMilli()))})
		}
	})
	if failed != nil {
		return nil, failed
	}
	rows, err := service.records().QueryContext(ctx, `SELECT app_id, hook, tries, error, next_at FROM hook_events WHERE state = 'waiting' AND next_at > ? ORDER BY next_at LIMIT ?`,
		stamp(after), most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		each, appID, at := tryWait{By: byHook, For: "app"}, "", ""
		if err := rows.Scan(&appID, &each.Which, &each.Try, &each.Error, &at); err != nil {
			return nil, err
		}
		app := service.appByID(appID)
		if app == nil || !app.runs() {
			continue
		}
		hook, _ := app.manifest.hook(each.Which)
		if each.at, err = time.Parse(time.RFC3339, at); err != nil {
			return nil, err
		}
		each.App, each.Action, each.Try, each.Error = app.manifest.Slug, hook.Action, each.Try+1, whyFailed(each.Error)
		waits = append(waits, each)
	}
	return waits, rows.Err()
}

// whyFailed is why a run failed, as it said it itself (runFailureCode).
func whyFailed(code string) string {
	return strings.TrimPrefix(strings.TrimPrefix(code, "refused:"), "failed:")
}

// laterFor says whose run a line will be.
func (service *Service) laterFor(ctx context.Context, each laterRow) string {
	switch each.As {
	case runOfPerson:
		return service.calledOf(ctx, each.Person)
	case runOfGuest:
		return "guest"
	}
	return "app"
}

// laterWhy is a line with why its last try failed.
type laterWhy struct {
	laterRow
	why string
}

// laterAfter are the first lines that wait past a time, of the actions a version does later.
func (data *appData) laterAfter(ctx context.Context, actions []string, after time.Time, most int) ([]laterWhy, error) {
	if err := data.take(ctx); err != nil {
		return nil, err
	}
	defer data.give()
	named, _ := json.Marshal(actions)
	rows, err := data.conn.QueryContext(ctx, `SELECT `+laterColumns+`, error FROM _leafen_later WHERE state = 'waiting' AND next > ?
		AND action IN (SELECT value FROM json_each(?)) ORDER BY next, round LIMIT ?`, after.UnixMilli(), string(named), most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []laterWhy{}
	for rows.Next() {
		each := laterWhy{}
		if err := each.scan(withMore{rows, &each.why}); err != nil {
			return nil, err
		}
		found = append(found, each)
	}
	return found, rows.Err()
}

// withMore scans one column more than it is asked for.
type withMore struct {
	rows *sql.Rows
	last any
}

func (more withMore) Scan(into ...any) error { return more.rows.Scan(append(into, more.last)...) }

// tryWaits is what the apps are to do from now on, the soonest first.
func (service *Service) tryWaits(ctx context.Context, most int) ([]tryWait, error) {
	now := appNow()
	waits, err := service.tryKept(ctx, now, most)
	if err != nil {
		return nil, err
	}
	for _, app := range service.installedApps() {
		if !app.runs() {
			continue
		}
		for _, each := range app.manifest.Schedules {
			whose := "app"
			if each.PerPerson {
				whose = "each person"
			}
			for _, clock := range service.scheduleClocks(ctx, app, each) {
				if at, comes := nextOf(each, clock, now, now.Add(tryFurthest)); comes {
					waits = append(waits, tryWait{App: app.manifest.Slug, Action: each.Action, By: bySchedule, Which: each.Key, For: whose, at: at})
				}
			}
		}
	}
	slices.SortStableFunc(waits, func(one, other tryWait) int { return one.at.Compare(other.at) })
	waits = waits[:min(len(waits), most)]
	for index := range waits {
		waits[index].At = waits[index].at.Format(time.RFC3339)
	}
	return waits, nil
}

// wholeNumber is a number given in an address, 0 for none.
func wholeNumber(given string) int {
	number, err := strconv.Atoi(strings.TrimSpace(given))
	if err != nil || number < 0 {
		return 0
	}
	return number
}
