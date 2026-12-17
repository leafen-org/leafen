//go:build !leafen_noapps

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The calls of an app that wait their turn: a hook's call come in, a change of
// the data it follows, its schedules, an automation's or a button's action.
// Each runs its worker, and one that fails is tried again later, five times in
// all. The store busy or unavailable before the function was called is no try
// of it: the call waits for the store. Once the function was called it isn't
// called again for the store's sake: what came of it waits to be noted
// (app_platform_run_outcomes.go).

const (
	appHookMaxAttempts  = 5
	appHookRetryBase    = 30 * time.Second
	appExecutorInterval = 3 * time.Second
)

// runWaitingAppHooks runs the workers of hook calls whose turn has come,
// a few at once; a failed call waits longer each time, five times in all.
// None is called while what came of others waits for the store, which would
// keep what comes of it waiting too.
func runWaitingAppHooks(ctx context.Context, app core.App, now time.Time) error {
	if err := saveAppOutcomes(app); err != nil {
		return err
	}
	events := []struct {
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
	}{}
	if err := app.DB().NewQuery(`SELECT [[event]].[[id]], [[event]].[[install_id]], [[event]].[[hook]], [[event]].[[delivery]],
			[[event]].[[content_type]], [[event]].[[body]], [[event]].[[attempts]], [[event]].[[received_at]],
			[[event]].[[kind]], [[event]].[[topic]], [[event]].[[person_id]]
		FROM {{leafen_app_hook_events}} [[event]] JOIN {{leafen_app_installs}} [[install]] ON [[install]].[[id]] = [[event]].[[install_id]]
		WHERE [[event]].[[status]] = 'waiting' AND [[event]].[[next_attempt_at]] <= {:now}
			AND [[install]].[[status]] = 'active' AND [[install]].[[removed_at]] = 0
		ORDER BY [[event]].[[received_at]] LIMIT {:limit}`).Bind(dbx.Params{"now": now.UnixMilli(), "limit": appWorkerLimits.atOnce * 2}).All(&events); err != nil {
		return err
	}
	// Waited for whatever ends this: a call's note comes before any later one.
	var group sync.WaitGroup
	defer group.Wait()
	for _, event := range events {
		// A server stopping claims no more calls.
		if ctx.Err() != nil {
			break
		}
		claimed, err := app.DB().NewQuery(`UPDATE {{leafen_app_hook_events}} SET [[status]] = 'running'
			WHERE [[id]] = {:id} AND [[status]] = 'waiting'`).Bind(dbx.Params{"id": event.ID}).Execute()
		if err != nil {
			return err
		}
		if count, _ := claimed.RowsAffected(); count != 1 {
			continue
		}
		group.Add(1)
		go func() {
			defer group.Done()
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
			attempts := event.Attempts + 1
			next := dbx.Params{"status": "waiting", "attempts": attempts, "error": truncateAppRunError(runErr),
				"next_attempt_at": finished.Add(appHookRetryBase << (attempts - 1)).UnixMilli()}
			if errors.Is(runErr, errAppWorkerBusy) || errors.Is(runErr, errAppWorkerHalted) || ctx.Err() != nil || !called && storePassing(runErr) {
				// Busy isn't a failure, nor an emergency stop, the server
				// stopping or a store that kept the call from being made: the
				// call keeps its attempts and waits — for a moment, or until the
				// app or the server runs again.
				next["attempts"], next["next_attempt_at"] = event.Attempts, finished.Add(appExecutorInterval).UnixMilli()
			} else if attempts >= appHookMaxAttempts {
				next["status"], next["finished_at"] = "failed", finished.UnixMilli()
			}
			noteAppOutcome(app, appOutcomeOfCall, event.ID, next)
		}()
	}
	return nil
}

func truncateAppRunError(err error) string {
	message := err.Error()
	if len(message) > 2000 {
		return message[:2000]
	}
	return message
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
		lastSweep, lastMinute := time.Now(), time.Time{}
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
				if err := queueDueAppSchedules(app, now); err != nil {
					app.Logger().Warn("leafen app schedules failed", "error", err)
				}
			}
			if settled != nil {
				if settled = settleAppCallsCutOff(app, began); settled != nil {
					app.Logger().Warn("leafen app calls cut off by the last stop wait for the store", "error", settled)
				}
			} else if !held {
				if err := runWaitingAppHooks(ctx, app, time.Now()); err != nil {
					app.Logger().Warn("leafen app hooks run failed", "error", err)
				}
			}
			if time.Since(lastSweep) > time.Minute {
				lastSweep = time.Now()
				appKV.sweep(time.Now())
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
