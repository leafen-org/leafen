//go:build !leafen_noapps

package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/appturns"
)

// Long-running workers (docs/app-platform.md 12): a worker the manifest
// marks longRunning — approved with the app — keeps its run function going
// in each organization that has it on and a workspace of it: a mail sync holding an
// IMAP connection, a stream without webhooks. Each run is a worker process
// of its own for up to an hour, with its host calls counted by the minute;
// leafen_wait lets it rest and tells it when to stop (the app stopped, the
// hour is nearly up). A run that ends is started again — a minute after it
// returns, at once after its hour, after a growing pause when it fails —
// and nothing runs while the app is stopped. Where there are more than run at
// once (appLongRunsAtOnce) they take turns, by the hour (appturns.Next). One
// of a version another was installed over is told to stop, and the next is
// that version's, in its place.

const (
	// A run lasts as long as the engine lets a long call run.
	appLongRunLifetime       = appengine.MaxLongCall
	appLongRunCallsPerMinute = 600
	appLongRunWaitMax        = 60 * time.Second
	appLongRunCheck          = 30 * time.Second
	appLongRunRest           = time.Minute
	appLongRunGrace          = 10 * time.Second
	appLongRunBackoffMax     = 10 * time.Minute
)

type appLongRun struct {
	installID, tenancy, worker, function string
	// packageHash is the version's that runs.
	packageHash string

	stopping   atomic.Bool
	turnedOff  atomic.Bool
	stopSignal chan struct{}
	cancel     context.CancelFunc
	started    time.Time
	running    bool
	restarts   int
	// nextStart is the moment the next may begin from, by which it has its
	// turn; of one under way it is the moment that one had it by.
	nextStart time.Time
	lastError string
	lastRunID string
}

var appLongRuns = struct {
	sync.Mutex
	runs map[string]*appLongRun
}{runs: map[string]*appLongRun{}}

func init() {
	appStopCleanups = append(appStopCleanups, stopAppLongRuns)
}

// startAppLongRunner keeps the long-running workers going until the server stops.
func startAppLongRunner(app core.App, background *appPlatformBackground) {
	if appWorkerLimits.longRuns == 0 {
		return
	}
	background.run(func(ctx context.Context) {
		ticker := time.NewTicker(appLongRunCheck)
		defer ticker.Stop()
		for {
			if err := reconcileAppLongRuns(app, time.Now()); err != nil {
				app.Logger().Warn("leafen long-running app workers failed", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
}

func appLongRunKey(installID, worker, tenancy string) string {
	return installID + "\x00" + worker + "\x00" + tenancy
}

// reconcileAppLongRuns starts the runs that are due and stops those whose
// app or workspace is gone, or all while the server holds its work.
func reconcileAppLongRuns(app core.App, now time.Time) error {
	installs, err := loadAppInstalls(app, "[[status]] = 'active' AND [[removed_at]] = 0", dbx.Params{})
	if err != nil {
		return err
	}
	// None runs while the server holds its work (server_work_held.go): those
	// running stop, and they start again once it no longer does.
	if serverWorkHeld(app) {
		installs = nil
	}
	type wantedRun struct {
		install  storedAppInstall
		manifest appManifest
		function string
	}
	type due struct {
		wantedRun
		run *appLongRun
		ctx context.Context
	}
	background := appPlatformBackgroundOf(app)
	starting := []due{}
	wanted := map[string]wantedRun{}
	appLongRuns.Lock()
	for _, install := range installs {
		_, manifest, err := loadAppPackage(app, install.PackageHash)
		// dropped read: a turn of the long-run upkeep; unread, this app's runs wait for the next turn
		if err != nil {
			continue
		}
		workspaces, err := loadAppWorkspacesOn(app, install.ID)
		if err != nil {
			appLongRuns.Unlock()
			return err
		}
		for _, worker := range manifest.Workers {
			if !worker.LongRunning || worker.Run == "" {
				continue
			}
			for _, workspace := range workspaces {
				key := appLongRunKey(install.ID, worker.Name, workspace.TenancyKey)
				wanted[key] = wantedRun{install: install, manifest: manifest, function: worker.Run}
				run := appLongRuns.runs[key]
				if run == nil {
					run = &appLongRun{installID: install.ID, tenancy: workspace.TenancyKey, worker: worker.Name, function: worker.Run, nextStart: now}
					appLongRuns.runs[key] = run
				}
				if run.packageHash != install.PackageHash {
					run.stop()
				}
			}
		}
	}
	for key, run := range appLongRuns.runs {
		if _, is := wanted[key]; is {
			continue
		}
		run.stop()
		if !run.running {
			delete(appLongRuns.runs, key)
		}
	}
	for _, key := range nextAppLongRuns(now) {
		run, next := appLongRuns.runs[key], wanted[key]
		// Ready to be stopped before it begins.
		// A run ends with the server too.
		ctx, cancel := context.WithTimeout(background.ctx, appLongRunLifetime)
		run.running, run.started, run.cancel, run.stopSignal = true, now, cancel, make(chan struct{})
		run.packageHash, run.function = next.install.PackageHash, next.function
		run.stopping.Store(false)
		run.turnedOff.Store(false)
		starting = append(starting, due{wantedRun: next, run: run, ctx: ctx})
	}
	appLongRuns.Unlock()
	for _, next := range starting {
		next.run.begin(next.ctx, app, next.install, next.manifest, background)
	}
	return nil
}

// nextAppLongRuns is whose turn it is among the runs that aren't under way;
// one told to stop holds its place until it ends. appLongRuns is locked.
func nextAppLongRuns(now time.Time) []string {
	due, running := map[string]time.Time{}, 0
	for key, run := range appLongRuns.runs {
		if run.running {
			running++
		} else {
			due[key] = run.nextStart
		}
	}
	return appturns.Next(due, now, appLongRunsAtOnce()-running)
}

// begin runs the function once on a worker of its own, then sets when it
// starts again.
func (run *appLongRun) begin(ctx context.Context, app core.App, install storedAppInstall, manifest appManifest,
	background *appPlatformBackground) {
	appLongRuns.Lock()
	started, restarts, cancel := run.started, run.restarts, run.cancel
	appLongRuns.Unlock()
	input, _ := json.Marshal(map[string]any{"run": run.function, "tenancy": run.tenancy, "startedAt": started.UnixMilli(), "restarts": restarts})
	launched := background.run(func(context.Context) {
		defer cancel()
		_, runID, err := runAppWorker(ctx, app, install, manifest, appRun{Trigger: "long", Ref: run.worker, Worker: run.worker,
			Function: run.function, Input: input, Tenancy: run.tenancy}, run)
		appLongRuns.Lock()
		defer appLongRuns.Unlock()
		now := time.Now()
		run.running, run.lastRunID = false, runID
		switch {
		case run.stopping.Load():
			// Its turn goes on, as the version installed, before those that wait.
		case err != nil && now.Sub(started) < appLongRunLifetime-appLongRunWaitMax:
			run.restarts++
			run.lastError = appOneLine(err.Error(), 300)
			pause := 30 * time.Second << min(run.restarts-1, 5)
			run.nextStart = now.Add(min(pause, appLongRunBackoffMax))
		case now.Sub(started) >= appLongRunLifetime-appLongRunWaitMax:
			run.restarts, run.nextStart = 0, now
		default:
			run.restarts, run.nextStart = 0, now.Add(appLongRunRest)
		}
	})
	if !launched {
		// The server is stopping: the run doesn't start.
		cancel()
		appLongRuns.Lock()
		run.running = false
		appLongRuns.Unlock()
	}
}

// stop tells the run to end, and ends it if it doesn't soon.
func (run *appLongRun) stop() {
	if !run.running || run.stopping.Load() {
		return
	}
	run.stopping.Store(true)
	close(run.stopSignal)
	cancel := run.cancel
	time.AfterFunc(appLongRunGrace, cancel)
}

// cut ends the run at once: its app was turned off where it runs.
func (run *appLongRun) cut() {
	if !run.running {
		return
	}
	run.turnedOff.Store(true)
	run.stop()
	run.cancel()
}

// cutAppLongRuns ends the runs an app has in an organization it is turned off
// in; the upkeep starts them again once it is on (reconcileAppLongRuns).
func cutAppLongRuns(installID, tenancyKey string) {
	appLongRuns.Lock()
	defer appLongRuns.Unlock()
	for key, run := range appLongRuns.runs {
		if run.installID != installID || run.tenancy != tenancyKey {
			continue
		}
		run.cut()
		if !run.running {
			delete(appLongRuns.runs, key)
		}
	}
}

// stopAppLongRuns stops an app's runs when it stops or goes.
func stopAppLongRuns(installID string) {
	appLongRuns.Lock()
	defer appLongRuns.Unlock()
	for key, run := range appLongRuns.runs {
		if run.installID != installID {
			continue
		}
		run.stop()
		if !run.running {
			delete(appLongRuns.runs, key)
		}
	}
}

// runAppLongWorker runs one long call on a worker process of its own,
// ended with the run's context.
func runAppLongWorker(ctx context.Context, call appWorkerCall, host appWorkerAnswers) ([]byte, error) {
	conn, err := appWorkerStart()
	if err != nil {
		return nil, err
	}
	defer conn.stop()
	stopWatch := context.AfterFunc(ctx, conn.stop)
	defer stopWatch()
	return appWorkers.exchange(conn, call, host)
}

// wait answers leafen_wait {ms}: a long-running worker rests up to a minute
// and hears whether to stop.
func (host *appWorkerHost) wait(payload []byte) ([]byte, error) {
	if host.long == nil {
		return nil, errors.New("leafen_wait is for long-running workers")
	}
	request := struct {
		Ms int64 `json:"ms"`
	}{}
	_ = json.Unmarshal(payload, &request)
	pause := min(max(time.Duration(request.Ms)*time.Millisecond, 0), appLongRunWaitMax)
	timer := time.NewTimer(pause)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-host.long.stopSignal:
	case <-host.ctx.Done():
	}
	stop := host.long.stopping.Load() || host.ctx.Err() != nil
	if deadline, ok := host.ctx.Deadline(); ok && time.Until(deadline) < appLongRunWaitMax {
		stop = true
	}
	return json.Marshal(map[string]bool{"stop": stop})
}

// appLongRunStates is each long-running worker's state, for the
// administrators' jobs window.
func appLongRunStates(installID string) []appLongRunWire {
	appLongRuns.Lock()
	defer appLongRuns.Unlock()
	now := time.Now()
	next, states := nextAppLongRuns(now), []appLongRunWire{}
	for key, run := range appLongRuns.runs {
		if run.installID != installID {
			continue
		}
		state := appLongRunWire{Worker: run.worker, TenancyKey: run.tenancy, Status: "waiting", Restarts: run.restarts, LastError: run.lastError}
		switch {
		case run.running:
			state.Status, state.StartedAt = "running", run.started.UnixMilli()
		case !now.Before(run.nextStart) && !slices.Contains(next, key):
			// It would run by now, had others not all the places.
			state.Status = "queued"
		default:
			if run.restarts > 0 {
				state.Status = "failing"
			}
			state.NextStart = run.nextStart.UnixMilli()
		}
		states = append(states, state)
	}
	return states
}
