package platform

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
)

// What the apps do later (later.go), run as it comes due. Each app's lines
// are in its own file (later_rows.go) and go one after another, in the app's
// one place for what runs behind (later_line.go); a line is chosen once that
// place is held, so what was set anew or dropped while the app waited for it
// is what runs.
//
// A line runs at least once. It is marked as under way, and the try counted,
// just before its action begins, and goes once the action came back: one the
// server stopped in the middle of runs again as the server is back. One that
// fails is tried again after 1, 4, 9 and 16 minutes, laterTries times in all;
// finding no place, or its app stopped, is no try. However long the server was
// off between them, no try begins later than laterTriesWithin after the first,
// so whoever remembers what a run did by its name (laterRow.once) may forget
// it then. One never tried runs however late it is: the action is told when it
// was due, and may let it be.
//
// The server keeps in memory only when each app is next to do something, and
// opens no file before: an app with nothing due costs nothing. It goes by the
// clock on the wall, looked at every laterLook at least, so a computer that
// slept, or whose clock was set, is found out within that.

const (
	laterLook = 15 * time.Second
	// laterBusyRest is how long an app's lines rest after no child of the
	// engine came free, or whom a line is for couldn't be read.
	laterBusyRest = time.Second
	// laterTriesWithin is how long after its first try one is tried again at most.
	laterTriesWithin = 30 * 24 * time.Hour
	// laterRetryMost is longer than the longest wait between two tries: one
	// that failed and waits for longer waits by a clock since put back.
	laterRetryMost = 20 * time.Minute
	// laterClearing is how often the lines that ended are cleared.
	laterClearing = time.Hour
)

// errLaterGone is a line set anew, or dropped, before its run began.
var errLaterGone = errors.New("another took its place, or it was dropped")

// laterActions are the actions a version does later.
func (manifest Manifest) laterActions() []string {
	actions := []string{}
	for _, each := range manifest.Jobs {
		actions = append(actions, each.Action)
	}
	return actions
}

// startLater runs the apps' lines for as long as platform.db is open. What
// came back from a backup is settled before it (settleRestores).
func (service *Service) startLater(ctx *datafiles.Opening) {
	service.eachLater(func(app *installed) {
		if app.data.unsettled.Load() {
			return
		}
		if err := service.tellUpgraded(ctx, app, ""); err != nil {
			panicLog.Warn("leafen app's later work: the app wasn't told of its new version, and is at the next start", "service", Name, "app", app.manifest.ID, "error", err)
		}
		if err := app.data.takeUpLater(ctx, appNow()); err != nil {
			panicLog.Warn("leafen app's later work: what the server stopped in the middle of waits for the next start", "service", Name, "app", app.manifest.ID, "error", err)
		}
	})
	ctx.Go("the apps' later work", func() {
		service.guardedLoop("the apps' later work", func() {
			looked, cleared, held := appNow(), time.Time{}, service.held()
			for !ctx.Over() {
				next := appNow().Add(laterLook)
				if held && !service.held() {
					// It may go on because it goes on by itself from here, apart from the server that has its data.
					service.settleRestores(ctx)
				}
				held = service.held()
				if service.works(ctx) && !held {
					// The clock was put back: a line that failed waits no longer for it.
					if now := appNow(); now.Round(0).Before(looked.Round(0)) {
						service.eachLater(func(app *installed) { _ = app.data.clockBack(ctx, now) })
					}
					if appNow().Sub(cleared) >= laterClearing {
						cleared = appNow()
						service.eachLater(func(app *installed) { _ = app.data.clearLater(ctx, appNow()) })
					}
					if soonest := service.beginLater(ctx); soonest.Before(next) {
						next = soonest
					}
				}
				looked = appNow()
				rest := time.NewTimer(next.Sub(appNow()))
				select {
				case <-rest.C:
				case <-service.laterWake:
				case <-ctx.Stopping():
				}
				rest.Stop()
			}
		})
	})
}

// eachLater hands each installed app whose file holds the platform's tables.
func (service *Service) eachLater(do func(app *installed)) {
	for _, app := range service.installedApps() {
		if app.data != nil && app.data.keepsLater.Load() {
			do(app)
		}
	}
}

// wakeLater has the runner look at what waits now rather than at its next look.
func (service *Service) wakeLater() {
	select {
	case service.laterWake <- struct{}{}:
	default:
	}
}

// beginLater has each app's rows whose first line came due run, unless they
// do, and says when the next one of all comes due.
func (service *Service) beginLater(ctx *datafiles.Opening) (soonest time.Time) {
	soonest = appNow().Add(laterLook)
	service.eachLater(func(app *installed) {
		if !app.runs() || len(app.manifest.Jobs) == 0 || app.data.unsettled.Load() {
			return
		}
		for row := range app.data.laterNext {
			if at := app.data.laterNext[row].Load(); at > appNow().UnixMilli() {
				if at < soonest.UnixMilli() {
					soonest = time.UnixMilli(at)
				}
				continue
			}
			appID := app.manifest.ID
			end, begun := service.laterRuns.Begin(appID + "\x00" + strconv.Itoa(row))
			if !begun {
				continue
			}
			came, at := app.data.laterChanges.Load(), app.data.laterNext[row].Load()
			ctx.Go("an app's later work", func() {
				guarded("an app's later work", func() { service.runLaterOf(ctx, appID, row) })
				end()
				if app.data.laterChanges.Load() != came || app.data.laterNext[row].Load() != at {
					// What changed as this ended found it still there, or the next is at another time: looked for again.
					service.wakeLater()
				}
			})
		}
	})
	return soonest
}

// runLaterOf runs an app's lines of one row that came due, one after another,
// each in a turn of its own at the app's place.
func (service *Service) runLaterOf(ctx *datafiles.Opening, appID string, row int) {
	kind := jobRun
	if row == backRow {
		kind = pieceRun
	}
	for !ctx.Over() && !service.held() {
		app := service.appByID(appID)
		if app == nil || !app.runs() || app.data == nil || app.data.laterNext[row].Load() > appNow().UnixMilli() {
			return
		}
		leave, err := service.takeTurn(ctx, app, kind, scheduledWait)
		if err != nil {
			return
		}
		again, rests := service.runFirstLater(ctx, appID, row, kind)
		leave()
		if !again {
			return
		}
		if rests {
			select {
			case <-time.After(laterBusyRest):
			case <-ctx.Stopping():
			}
		}
	}
}

// runFirstLater runs the line whose turn it is, in the place its caller took:
// whether there may be another, and whether to rest before it.
func (service *Service) runFirstLater(ctx context.Context, appID string, row int, kind lineKind) (again, rests bool) {
	app := service.appByID(appID)
	if app == nil || !app.runs() || app.data == nil {
		return false, false
	}
	done, started := service.running()
	if !started {
		return false, false
	}
	defer done()
	each, found, err := app.data.firstLater(ctx, row, app.manifest.laterActions(), appNow())
	if err != nil || !found {
		return false, false
	}
	if now := appNow(); each.pastTries(now) {
		return app.data.failPast(ctx, now) == nil, false
	}
	run, err := service.laterRun(ctx, app, each)
	if err == nil {
		run.line, run.placed = kind, true
		err = service.performLater(ctx, run)
	} else if !errors.Is(err, errPersonMayNot) && !errors.Is(err, errAskedAnew) {
		return true, true
	}
	keeping, kept := toSettle(ctx)
	defer kept()
	settled := func(err error) bool {
		if err != nil {
			unsettled("the later "+each.Action+"'s", appID, err)
		}
		return err == nil
	}
	stopped := appPaused{}
	switch {
	case err == nil, errors.Is(err, errPersonMayNot):
		return settled(app.data.dropLater(keeping, each)), false
	case errors.Is(err, errAskedAnew):
		// It waits for its person's answer, with all else that came due for them, and no try of it is counted.
		return settled(app.data.putOffLater(keeping, each.Person, appNow())), false
	case errors.Is(err, errLaterGone):
		return true, false
	case errors.Is(err, errAppGone), errors.As(err, &stopped), ctx.Err() != nil:
		// It waits for the app to run again, or the server.
		return false, false
	case tooBusy(err):
		return true, true
	}
	return settled(app.data.failLater(keeping, each, runFailureCode(err), appNow())), false
}

// performLater runs a line's action; one that panics is a try of it that
// failed, so it doesn't stay first in its app's row for ever.
func (service *Service) performLater(ctx context.Context, run performance) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = &panicked{where: "the run", reference: logPanic("the later work of "+run.app.manifest.ID, recovered)}
		}
	}()
	_, err = service.perform(ctx, run)
	return err
}

// laterRun is the run a line makes, as whom it was set for: errPersonMayNot
// for a person's that they, or whom the app is given to, let go no more.
func (service *Service) laterRun(ctx context.Context, app *installed, each laterRow) (performance, error) {
	run := performance{app: app, action: each.Action, by: byJob, as: each.As, later: &each}
	clock, err := time.Local, error(nil)
	switch each.As {
	case runOfPerson:
		if run.person, err = service.laterAs(ctx, app, each); err != nil {
			return run, err
		}
		clock = service.clock(ctx, each.Person)
	case runOfGuest:
		run.guests, run.reaches = true, app.manifest.reachesOf(each.First)
		// None is named for a room's loop.
		if each.Guest != "" {
			run.guest = &toldGuest{ID: each.Guest}
		}
		if each.Link != "" && run.guest != nil {
			run.guest.Link = &toldGuestLink{ID: each.Link, Open: each.Open}
		}
	}
	// Once it has its child: what let it may have been taken back as it waited,
	// and only then is it a try.
	run.stands = func(ctx context.Context, app *installed) error {
		if each.As == runOfPerson {
			if _, err := service.laterAs(ctx, app, each); err != nil {
				return err
			}
		}
		return app.data.tryLater(ctx, each, appNow())
	}
	run.told = map[string]any{"input": json.RawMessage(each.Input), "job": toldJob{ID: each.ID, Try: each.Tries + 1,
		Due: time.UnixMilli(each.Due).In(clock).Format(time.RFC3339), On: each.Moment, LeftMS: laterRunLimit.Milliseconds()}}
	if each.Moment == onRestored {
		run.told["input"], run.told["restored"] = nil, json.RawMessage(each.Input)
	}
	if each.Language != "" {
		run.told["language"] = each.Language
	}
	return run, nil
}

// laterAs is the person a line runs as, with the grade of the agent that set
// it going: one who may act, whom the app is given to, and who has taken back
// nothing of what they let it do as it was set (errPersonMayNot), nor is to be
// asked for it again first (errAskedAnew).
func (service *Service) laterAs(ctx context.Context, app *installed, each laterRow) (account.Identity, error) {
	may, err := service.mayStay(ctx, app, each.Person)
	if err != nil {
		return account.Identity{}, err
	}
	held, outgrown, err := service.letNow(ctx, app, each.Person)
	if err != nil {
		return account.Identity{}, err
	}
	let := account.AppAccess{}
	if may && outgrown && each.Allowed != "" && json.Unmarshal([]byte(each.Allowed), &let) == nil && len(let) > 0 {
		return account.Identity{}, errAskedAnew
	}
	if each.Allowed != "" && json.Unmarshal([]byte(each.Allowed), &let) != nil || !may || !held.Covers(let) || service.checks.Accounts == nil {
		return account.Identity{}, errPersonMayNot
	}
	found, err := service.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{each.Person}, Most: 1})
	switch {
	case err != nil:
		return account.Identity{}, err
	case len(found) != 1:
		return account.Identity{}, errPersonMayNot
	}
	return account.Identity{UserID: each.Person, Name: found[0].Name, Email: found[0].Email, Grade: account.Grade(each.Grade)}, nil
}
