//go:build !leafen_noapps

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/appturns"
)

// The calls of an app that wait their turn: a hook's call come in, a change of
// the data it follows, its schedules, an automation's or a button's action.
// Each runs its worker, and one that fails is tried again later, five times in
// all. The store busy or unavailable before the function was called is no try
// of it: the call waits for the store. Once the function was called it isn't
// called again for the store's sake: what came of it waits to be noted
// (app_platform_run_outcomes.go).

const (
	appHookMaxAttempts = 5
	appHookRetryBase   = 30 * time.Second
	// Longer than the longest wait between two tries: a call that waits for
	// longer waits by a clock since put back.
	appHookRetryMost    = 10 * time.Minute
	appExecutorInterval = 3 * time.Second
)

// waitingAppCall is a call waiting its turn.
type waitingAppCall struct {
	ID          string `db:"id"`
	InstallID   string `db:"install_id"`
	Hook        string `db:"hook"`
	Delivery    string `db:"delivery"`
	ContentType string `db:"content_type"`
	Body        []byte `db:"body"`
	Attempts    int    `db:"attempts"`
	ReceivedAt  int64  `db:"received_at"`
	Kind        string `db:"kind"`
	Topic       string `db:"topic"`
	PersonID    string `db:"person_id"`
}

// startWaitingAppCalls starts the workers of the calls whose turn has come
// and returns while they run: each app's own, the oldest first and as many at
// once as it has workers (turns), so one app's slow or many calls hold back
// no other's; a failed call waits longer each time, five times in all. None
// is called while what came of others waits for the store, which would keep
// what comes of it waiting too.
func startWaitingAppCalls(ctx context.Context, app core.App, now time.Time, turns *appturns.Turns) error {
	if err := saveAppOutcomes(app); err != nil {
		return err
	}
	installs := []string{}
	if err := app.DB().NewQuery(`SELECT [[install]].[[id]] FROM {{leafen_app_installs}} [[install]]
		WHERE [[install]].[[status]] = 'active' AND [[install]].[[removed_at]] = 0 AND EXISTS (SELECT 1 FROM {{leafen_app_hook_events}} [[event]]
			WHERE [[event]].[[install_id]] = [[install]].[[id]] AND [[event]].[[status]] = 'waiting'
				AND ([[event]].[[next_attempt_at]] <= {:now} OR [[event]].[[next_attempt_at]] > {:over}))`).
		Bind(dbx.Params{"now": now.UnixMilli(), "over": now.Add(appHookRetryMost).UnixMilli()}).Column(&installs); err != nil {
		return err
	}
	for _, installID := range installs {
		// A server stopping claims no more calls.
		if ctx.Err() != nil {
			return nil
		}
		if err := startWaitingAppCallsOf(ctx, app, installID, now, turns); err != nil {
			return err
		}
	}
	return nil
}

// startWaitingAppCallsOf starts one app's calls whose turn has come, up to
// its free turns.
func startWaitingAppCallsOf(ctx context.Context, app core.App, installID string, now time.Time, turns *appturns.Turns) error {
	free := turns.Free(installID)
	if free <= 0 {
		return nil
	}
	events := []waitingAppCall{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[install_id]], [[hook]], [[delivery]], [[content_type]], [[body]], [[attempts]], [[received_at]],
			[[kind]], [[topic]], [[person_id]]
		FROM {{leafen_app_hook_events}} WHERE [[install_id]] = {:install} AND [[status]] = 'waiting'
			AND ([[next_attempt_at]] <= {:now} OR [[next_attempt_at]] > {:over})
		ORDER BY [[received_at]] LIMIT {:limit}`).Bind(dbx.Params{"install": installID, "now": now.UnixMilli(),
		"over": now.Add(appHookRetryMost).UnixMilli(), "limit": free}).All(&events); err != nil {
		return err
	}
	for _, event := range events {
		end, begun := turns.Begin(installID)
		if !begun {
			return nil
		}
		claimed, err := app.DB().NewQuery(`UPDATE {{leafen_app_hook_events}} SET [[status]] = 'running'
			WHERE [[id]] = {:id} AND [[status]] = 'waiting'`).Bind(dbx.Params{"id": event.ID}).Execute()
		if err != nil {
			end()
			return err
		}
		if count, _ := claimed.RowsAffected(); count != 1 {
			end()
			continue
		}
		go func() {
			runWaitingAppCall(ctx, app, event)
			end()
			// The app's next waits for this turn.
			wakeAppCalls()
		}()
	}
	return nil
}

// runWaitingAppCall runs the worker of one claimed call and notes what came
// of it.
func runWaitingAppCall(ctx context.Context, app core.App, event waitingAppCall) {
	called := false
	runErr := guardedError(app, "app call "+event.Kind+" "+event.Hook, func() error {
		install, err := loadAppInstall(app, event.InstallID)
		if err != nil {
			return err
		}
		_, manifest, err := loadAppPackage(app, install.PackageHash)
		if err != nil {
			return err
		}
		// A run names what it ran — the event, schedule or hook key — so its
		// list can say it by name (2026-10-16).
		run := appRun{Trigger: event.Kind, Ref: event.Hook}
		// The call is for the organization it names, but a change of its data
		// for the one whose workspace it was in: turned off there, it isn't run.
		if event.Kind != appQueueEvent {
			if err := appRunsIn(app, install.ID, event.Topic); err != nil {
				return err
			}
		}
		switch event.Kind {
		case appQueueEvent:
			declared, found := appManifestEventByKey(manifest, event.Hook)
			if !found {
				return fmt.Errorf("the app no longer has the event %s", event.Hook)
			}
			change := map[string]any{}
			_ = json.Unmarshal(event.Body, &change)
			workspaceID, _ := change["workspaceId"].(string)
			run.Worker, run.Function = declared.Worker, declared.Function
			if run.Tenancy, err = appWorkspaceTenancy(app, install.ID, workspaceID); err != nil {
				return err
			}
			run.Input, _ = json.Marshal(map[string]any{"event": event.Hook, "change": change, "tenancy": run.Tenancy, "receivedAt": event.ReceivedAt})
		case appQueueSchedule:
			declared, found := appManifestScheduleByKey(manifest, event.Hook)
			if !found {
				return fmt.Errorf("the app no longer has the schedule %s", event.Hook)
			}
			run.Worker, run.Function, run.Tenancy, run.Subject = declared.Worker, declared.Function, event.Topic, event.PersonID
			if declared.PerPerson {
				if run.Person, err = appPersonAuthority(app, install, manifest, event.Topic, event.PersonID); err != nil {
					return err
				}
			}
			run.Input, _ = json.Marshal(map[string]any{"schedule": event.Hook, "at": event.ReceivedAt, "tenancy": event.Topic,
				"person": event.PersonID})
		case appQueueAutomation:
			// A database automation's or button's call of an app action.
			action, err := appAutomationRunAction(app, install, event.Hook, event.PersonID, event.Topic)
			if err != nil {
				return err
			}
			call := struct {
				Input json.RawMessage   `json:"input"`
				Via   map[string]string `json:"via"`
			}{}
			var input any
			if json.Unmarshal(event.Body, &call) != nil || json.Unmarshal(call.Input, &input) != nil {
				return refuse(errAppInputInvalid, "the automation's call of %s holds no action input in JSON", event.Hook)
			}
			if err := validateAppActionInput(action, input); err != nil {
				return fmt.Errorf("the input doesn't fit the action: %w", err)
			}
			run.Worker, run.Function, run.Tenancy, run.Subject, run.Ref = action.Worker, action.Function, event.Topic, event.PersonID, action.Key
			if action.RunAs == "person" {
				if run.Person, err = appPersonAuthority(app, install, manifest, event.Topic, event.PersonID); err != nil {
					return err
				}
			}
			run.Input, _ = json.Marshal(map[string]any{"action": action.Key, "input": input, "person": event.PersonID, "tenancy": event.Topic,
				"via": call.Via})
		default:
			hook, found := appManifestHook(manifest, event.Hook)
			if !found {
				return fmt.Errorf("the app no longer has the hook %s", event.Hook)
			}
			// A call to an organization's address runs for it.
			run.Worker, run.Function, run.Tenancy = hook.Worker, hook.Function, event.Topic
			run.Input, _ = json.Marshal(map[string]any{"hook": event.Hook, "delivery": event.Delivery,
				"contentType": event.ContentType, "body": event.Body, "receivedAt": event.ReceivedAt, "tenancy": event.Topic})
		}
		_, runID, err := runAppWorkerFunction(ctx, app, install, manifest, run)
		called = runID != ""
		return err
	})
	finished := time.Now()
	if runErr == nil {
		noteAppOutcome(app, appOutcomeOfCall, event.ID, dbx.Params{"status": "done", "error": "", "finished_at": finished.UnixMilli(),
			"attempts": event.Attempts + 1})
		return
	}
	if errors.Is(runErr, errAppTurnedOff) {
		// Let go of, as those that waited as the app was turned off there.
		noteAppOutcome(app, appOutcomeOfCall, event.ID, dbx.Params{"status": appTurnedOff, "error": "", "finished_at": finished.UnixMilli(),
			"attempts": event.Attempts + 1})
		return
	}
	attempts := event.Attempts + 1
	next := dbx.Params{"status": "waiting", "attempts": attempts, "error": appCallFailure(runErr),
		"next_attempt_at": finished.Add(appHookRetryBase << (attempts - 1)).UnixMilli()}
	if errors.Is(runErr, errAppWorkerBusy) || errors.Is(runErr, errAppWorkerHalted) || ctx.Err() != nil || !called && storePassing(runErr) {
		// Busy isn't a failure, nor the app stopped before the call ran or
		// by an emergency stop, the server stopping or a store that kept the
		// call from being made: the call keeps its attempts and waits — for
		// a moment, or until the app or the server runs again.
		next["attempts"], next["next_attempt_at"] = event.Attempts, finished.Add(appExecutorInterval).UnixMilli()
	} else if attempts >= appHookMaxAttempts {
		next["status"], next["finished_at"] = "failed", finished.UnixMilli()
	}
	noteAppOutcome(app, appOutcomeOfCall, event.ID, next)
}

// startAppWorkerExecutor runs waiting hook calls as they come and ends idle
// or stopped apps' workers, until the server stops. Calls cut off by a
// restart wait again, once the store takes it.
func startAppWorkerExecutor(app core.App, background *appPlatformBackground) {
	began := time.Now()
	settled := settleAppCallsCutOff(app, began)
	fileAppOutcomesAtStop(app, background)
	background.run(func(ctx context.Context) {
		ticker := time.NewTicker(appExecutorInterval)
		defer ticker.Stop()
		// Waited for whatever ends this: what came of a call is noted before the server's store closes, and what the hooks
		// refused with it.
		turns, refusals := appturns.New(appWorkerLimits.perApp), appHookRefusalsOf(app)
		defer func() { _ = refusals.Keep() }()
		defer turns.Wait()
		lastSweep, lastMinute := time.Now(), time.Time{}
		back := appClockBack{}
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-appHookWake:
			}
			// The apps' schedules and hooks wait while the server holds its
			// work (server_work_held.go); the sweep below goes on.
			held := serverWorkHeld(app)
			if now := time.Now(); !held && now.Truncate(time.Minute) != lastMinute {
				lastMinute = now.Truncate(time.Minute)
				if err := back.queue(app, now); err != nil {
					app.Logger().Warn("leafen app schedules failed", "error", err)
				}
			}
			if settled != nil {
				if settled = settleAppCallsCutOff(app, began); settled != nil {
					app.Logger().Warn("leafen app calls cut off by the last stop wait for the store", "error", settled)
				}
			} else if !held {
				if err := startWaitingAppCalls(ctx, app, time.Now(), turns); err != nil {
					app.Logger().Warn("leafen app hooks run failed", "error", err)
				}
			}
			if time.Since(lastSweep) > time.Minute {
				lastSweep = time.Now()
				if err := refusals.Keep(); err != nil {
					app.Logger().Warn("leafen app hooks: the calls refused weren't kept, and are counted on", "error", err)
				}
				appKV.Sweep(time.Now())
				appGuests.seen.Forget(time.Now())
				appWorkers.endIdle(time.Now(), func(installID string) bool {
					install, err := loadAppInstall(app, installID)
					return err != nil || install.Status != "active" || install.RemovedAt != 0
				})
			}
		}
	})
}

// settleAppCallsCutOff has the calls and runs the last server ended amid wait
// again and end: not those whose outcome it left to be noted, which is noted
// first, nor runs this server began.
func settleAppCallsCutOff(app core.App, began time.Time) error {
	takeFiledAppOutcomes(app)
	if err := saveAppOutcomes(app); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_app_hook_events}} SET [[status]] = 'waiting' WHERE [[status]] = 'running'`).Execute(); err != nil {
		return err
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_app_runs}} SET [[status]] = 'failed', [[error]] = 'server_restarted'
		WHERE [[status]] = 'running' AND [[created]] < {:began}`).Bind(dbx.Params{"began": began.UnixMilli()}).Execute()
	return err
}
