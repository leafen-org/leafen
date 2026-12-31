package platform

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"slices"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appturns"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/outbound"
)

// The calls outside services made to the apps' webhooks (hooks.go), run as
// they wait in platform.db. Their callers were told they were taken, so each
// runs, or someone is told it didn't. Each app's run in a line of its own, one
// after another, oldest first, until none of its can run now: an app whose
// calls are slow, or whose places are all taken, holds back no other's; the
// lines share with the rest of what runs unattended the app's places and the
// server's for it (perform.go). A stopped app's
// calls wait where they are and run once it is on again; when it has been
// stopped a week since its last one came, they go, and the administrators
// are told how many.

const (
	// hooksAtOnce is how many of an app's calls run at once: one, so they run
	// in the order they came.
	hooksAtOnce = 1
	// hookBusyRest is how long an app's line rests after the app, or the
	// engine, was too busy for the call whose turn it is, as its later jobs'
	// do (laterBusyRest); found busy again, it rests twice as long, up to
	// hookBusyMost. The call is next again: put off itself, the ones that
	// came after it went first.
	hookBusyRest = laterBusyRest
	hookBusyMost = 30 * time.Second
	// hooksCleared is how many calls that ended one look clears away.
	hooksCleared = 200
)

// waitingHook is a call waiting to run.
type waitingHook struct {
	id, hook, contentType, receivedAt string
	body                              []byte
	tries                             int
	app                               *installed
}

// runHooks starts a line for each app with a call that can run now and no
// line yet; the lines are the opening's, as what runs in them is. A call that
// waits for its next try (runHook) opens none: its app's line found nothing
// to run, woke the runner, and was opened again at once, round and round
// for the whole wait, a core busy and platform.db's write lock taken without
// end. It runs at the first look once its time came, on the runner's tick.
func (service *Service) runHooks(ctx *datafiles.Opening, lines *appturns.Turns) {
	for _, appID := range service.hookedApps(ctx) {
		end, begun := lines.Begin(appID)
		if !begun {
			continue
		}
		came := service.hooksCame.Load()
		ctx.Go("an app's webhooks", func() {
			ranOut := false
			guarded("an app's webhooks", func() { ranOut = service.runHooksOf(ctx, appID) })
			end()
			if ranOut && service.hooksCame.Load() != came {
				// One that came as the line ended found it still there: looked for again.
				service.wakeHooks()
			}
		})
	}
}

// runHooksOf runs an app's calls one after another; it says whether it ran
// out of them, rather than stopping at one whose end it couldn't keep, which
// waits for the next look. As it rests for a busy one it holds no place.
func (service *Service) runHooksOf(ctx *datafiles.Opening, appID string) bool {
	rest := time.Duration(0)
	for !ctx.Over() && service.goesOn(ctx) {
		each, waits, err := service.nextHook(ctx, appID)
		if err != nil {
			return false
		}
		if !waits {
			return true
		}
		kept, busy := service.runHook(ctx, each)
		if !busy {
			if rest = 0; !kept {
				return false
			}
			continue
		}
		rest = min(max(2*rest, hookBusyRest), hookBusyMost)
		select {
		case <-time.After(rest):
		case <-ctx.Stopping():
		}
	}
	return false
}

// hookNow is a call that can run now: its next try's time came, and it isn't
// one that came before the server's data went on at another one too, left to
// that one (work_held.go). It takes the time now, and hookRestMost later.
const hookNow = `(next_at = '' OR next_at <= ? OR next_at > ?) AND NOT EXISTS (SELECT 1 FROM work_held WHERE work_held.app_id = hook_events.app_id AND received_at <= since)`

// hookedApps are the apps that run now and have a call that can run now (as
// nextHook finds it). The calls of an app that is gone end here, those that
// wait for a next try too.
func (service *Service) hookedApps(ctx context.Context) []string {
	db := service.records()
	rows, err := db.QueryContext(ctx, `SELECT app_id, max(`+hookNow+`) FROM hook_events WHERE state = 'waiting' GROUP BY app_id`,
		stamp(appNow()), stamp(appNow().Add(hookRestMost)))
	if err != nil {
		return nil
	}
	apps, gone := []string{}, []string{}
	for rows.Next() {
		id, due := "", false
		if rows.Scan(&id, &due) != nil {
			continue
		}
		switch app := service.appByID(id); {
		case app == nil:
			gone = append(gone, id)
		case due && app.runs():
			apps = append(apps, id)
		}
	}
	rows.Close()
	for _, id := range gone {
		_, _ = db.ExecContext(ctx, `UPDATE hook_events SET state = 'gone', error = 'the app is gone', ended_at = ? WHERE app_id = ? AND state = 'waiting'`,
			stamp(appNow()), id)
	}
	return apps
}

// nextHook is an app's oldest call that can run now, false for none: no call
// of an app stopped meanwhile can.
func (service *Service) nextHook(ctx context.Context, appID string) (waitingHook, bool, error) {
	app := service.appByID(appID)
	if app == nil || !app.runs() {
		return waitingHook{}, false, nil
	}
	each := waitingHook{app: app}
	err := service.records().QueryRowContext(ctx, `SELECT id, hook, content_type, body, received_at, tries FROM hook_events
		WHERE state = 'waiting' AND app_id = ? AND `+hookNow+` ORDER BY received_at, rowid LIMIT 1`,
		appID, stamp(appNow()), stamp(appNow().Add(hookRestMost))).
		Scan(&each.id, &each.hook, &each.contentType, &each.body, &each.receivedAt, &each.tries)
	if errors.Is(err, sql.ErrNoRows) {
		return waitingHook{}, false, nil
	}
	return each, err == nil, err
}

// runHook runs the app's action for one call and keeps what came of it; it
// says whether that was kept, and so whether the call isn't next again, and
// whether nothing ran, the app or the engine too busy for it: it is next yet.
func (service *Service) runHook(ctx context.Context, each waitingHook) (kept, busy bool) {
	mark := func(statement string, values ...any) bool {
		return service.keepHookEnd(ctx, each, hookEnd{statement: statement, values: values})
	}
	settle := func(statement string, values ...any) bool {
		if mark(statement, values...) {
			return true
		}
		// It ran, and how that ended is kept at a look to come: run anew at each, a
		// call that came before the disk was full was done again twice a minute.
		service.hookEnds.Store(each.id, hookEnd{statement: statement, values: values})
		return false
	}
	if end, ran := service.hookEnds.Load(each.id); ran {
		if kept = service.keepHookEnd(ctx, each, end.(hookEnd)); kept {
			service.hookEnds.Delete(each.id)
		}
		return kept, false
	}
	hook, declared := each.app.manifest.hook(each.hook)
	if !declared {
		return mark(`state = 'gone', error = 'the webhook is gone', ended_at = ?`, stamp(appNow())), false
	}
	told := map[string]any{"id": each.id, "key": each.hook, "contentType": each.contentType, "receivedAt": each.receivedAt}
	if utf8.Valid(each.body) {
		told["body"] = string(each.body)
	} else {
		told["body"], told["bodyBase64"] = base64.StdEncoding.EncodeToString(each.body), true
	}
	err := service.performHook(ctx, each, hook.Action, told)
	tries := each.tries + 1
	stopped := appPaused{}
	switch {
	case err == nil:
		return settle(`state = 'done', tries = ?, ended_at = ?`, tries, stamp(appNow())), false
	case ctx.Err() != nil:
		// Cut off as the server stops: it waits as it did, for the server to be back.
		return false, false
	case errors.As(err, &stopped):
		// It was stopped meanwhile: the call waits for it to run again, untried.
		return mark(`error = ?`, runFailureCode(err)), false
	case errors.Is(err, errOtherVersion):
		// It waits as it did, the app's next still.
		return true, false
	case tooBusy(err):
		// Nothing ran: busy is no try of it, as a page plugin's call.
		return mark(`error = ?, next_at = ''`, runFailureCode(err)), true
	case tries < hookTries:
		// Again a little later each time: a minute, then 4, 9, 16.
		return settle(`tries = ?, error = ?, next_at = ?`, tries, runFailureCode(err), stamp(appNow().Add(time.Duration(tries*tries)*time.Minute))), false
	default:
		return settle(`state = 'failed', tries = ?, error = ?, ended_at = ?`, tries, runFailureCode(err), stamp(appNow())), false
	}
}

// hookEnd is what became of a call, as it is kept in its row.
type hookEnd struct {
	statement string
	values    []any
}

func (service *Service) keepHookEnd(ctx context.Context, each waitingHook, end hookEnd) bool {
	ctx, done := toSettle(ctx)
	defer done()
	err := service.keepNote(ctx, func() error {
		_, err := service.records().ExecContext(ctx, `UPDATE hook_events SET `+end.statement+` WHERE id = ?`, append(slices.Clone(end.values), each.id)...)
		return err
	})
	if err != nil {
		unsettled("the webhook "+each.hook+"'s", each.app.manifest.ID, err)
	}
	return err == nil
}

// performHook runs the action of one call; one that panics is a try of it
// that failed, so it doesn't stay first in its app's line for ever.
func (service *Service) performHook(ctx context.Context, each waitingHook, action string, told map[string]any) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = &panicked{where: "the run", reference: logPanic("a webhook's call to "+each.app.manifest.ID, recovered)}
		}
	}()
	_, err = service.perform(ctx, performance{app: each.app, person: account.Identity{}, action: action, by: byHook, told: map[string]any{"hook": told}, line: hookRun})
	return err
}

// clearHooks clears away the calls that ended a week after they came, and
// those still waiting for an app stopped a week since its last one came: the
// administrators are told of these first, and the calls stay while they
// can't be.
func (service *Service) clearHooks(ctx context.Context) {
	service.clearHookRefusals(ctx)
	db, week := service.records(), stamp(appNow().Add(-outbound.HookKeep))
	_, _ = db.ExecContext(ctx, `DELETE FROM hook_events WHERE rowid IN
		(SELECT rowid FROM hook_events WHERE received_at < ? AND state <> 'waiting' LIMIT ?)`, week, hooksCleared)
	rows, err := db.QueryContext(ctx, `SELECT app_id, count(*), max(received_at) FROM hook_events WHERE state = 'waiting' GROUP BY app_id HAVING max(received_at) < ?`, week)
	if err != nil {
		return
	}
	type unrun struct {
		appID, last string
		calls       int
	}
	lost := []unrun{}
	for rows.Next() {
		each := unrun{}
		if rows.Scan(&each.appID, &each.calls, &each.last) == nil {
			lost = append(lost, each)
		}
	}
	rows.Close()
	for _, each := range lost {
		app := service.appByID(each.appID)
		if app == nil {
			// An app removed: what its hooks heard goes with it (dropHookCalls).
			_ = deleteInPieces(ctx, db, "hook_events", `app_id = ? AND state = 'waiting' AND received_at <= ?`, each.appID, each.last)
			continue
		}
		if app.runs() {
			continue
		}
		if service.checks.TellAdministrators != nil {
			if err := service.checks.TellAdministrators(ctx, account.AppNotice{Kind: account.AppCallsLost, Count: each.calls,
				Key: actorID(each.appID) + ":" + each.last, Names: app.manifest.Name, Target: adminPage(app.manifest.Slug)}); err != nil {
				continue
			}
		}
		_ = deleteInPieces(ctx, db, "hook_events", `app_id = ? AND state = 'waiting' AND received_at <= ?`, each.appID, each.last)
	}
}
