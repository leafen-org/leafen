package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/appkv"
	"leafen.org/leafen/internal/outbound"
)

// What lives while the server runs (docs/platform-apps.md "The store" and
// "A worker that keeps running"), as a page plugin's: a small in-memory store
// for each app (kv, leafen_kv — internal/appkv, the page plugins' too), and
// an action the manifest marks longRunning, which the platform keeps running
// as the app's own — a mail sync holding a connection, a stream without
// webhooks: up to an hour a run, leafen_wait to rest and hear when to stop,
// started again a minute after it returns, at once after its hour, after a
// growing pause when it fails, and not while the app is stopped. Another
// version installed ends it and begins it as its own (version_runs.go).

const (
	longRunWaitMax    = time.Minute
	longRunRest       = time.Minute
	longRunBackoffMax = 10 * time.Minute
	longRunCheck      = 30 * time.Second
	// longRunHostCalls bounds a long run's host calls: ten a second for its hour.
	longRunHostCalls = 36000
)

var kvLimits = outbound.NewLimits(6000, 64)

// longRunPart names the action the platform keeps running.
type longRunPart struct {
	Action string `json:"action"`
}

func (manifest Manifest) checkLive() error {
	if kv := manifest.KV; kv != nil && (kv.MaxBytes < 1 || kv.MaxBytes > appkv.MostBytes || kv.MaxTTLSeconds < 1 || kv.MaxTTLSeconds > appkv.MostTTL) {
		return fmt.Errorf("kv takes maxBytes 1–%d and maxTtlSeconds 1–%d", appkv.MostBytes, appkv.MostTTL)
	}
	if run := manifest.LongRunning; run != nil && !slices.Contains(manifest.Actions, run.Action) {
		return errors.New("longRunning must name one of the app's actions")
	}
	return nil
}

// kv is leafen_kv for a run: one command on the app's store.
func (service *Service) kv(app *installed, person account.Identity, reads bool) appengine.HostFunc {
	return func(_ context.Context, payload []byte) ([]byte, error) {
		if no := app.keptShut("kv"); no != nil {
			return nil, no
		}
		if app.manifest.KV == nil {
			return nil, saysNo(reasonNotDeclared, "the app declares no store (kv)")
		}
		request := appkv.Request{}
		if err := json.Unmarshal(payload, &request); err != nil {
			return nil, saysNo(reasonRequest, `leafen_kv takes {"command", "key", …}`)
		}
		if reads && !request.Reads() {
			return nil, saysNo(reasonChanges, "the manifest says this action only reads (reads): the store's reads alone")
		}
		release, admitted := kvLimits.Admit(app.manifest.ID, person.UserID, appNow())
		if !admitted {
			no := saysNo(reasonTooMany, "too many store commands this minute")
			no.RetryAfter = 60
			return nil, no
		}
		defer release()
		result, err := appkv.Default.For(app.manifest.ID, "").Run(request, *app.manifest.KV, appNow())
		switch {
		case errors.Is(err, appkv.ErrFull):
			return nil, saysNo(reasonSize, "%v", err)
		case errors.Is(err, appkv.ErrRefused):
			return nil, saysNo(reasonRequest, "%v", err)
		case err != nil:
			return nil, err
		}
		return json.Marshal(map[string]any{"result": result})
	}
}

// longRun is one app's action kept running.
type longRun struct {
	stop      *runStop
	running   bool
	failures  int
	nextStart time.Time
	lastError string
}

type longRuns struct {
	mu   sync.Mutex
	runs map[string]*longRun
}

// keepLongRuns starts each app's long run that should be running and isn't,
// and stops those of apps stopped or gone; it is called on the platform's
// tick, within the platform's opening (ctx ends as platform.db closes).
func (service *Service) keepLongRuns(ctx interface {
	context.Context
	Go(string, func())
}) {
	service.longs.mu.Lock()
	defer service.longs.mu.Unlock()
	if service.longs.runs == nil {
		service.longs.runs = map[string]*longRun{}
	}
	wanted := map[string]*installed{}
	for _, app := range service.installedApps() {
		if app.manifest.LongRunning != nil && app.runs() && app.data != nil && !service.held() {
			wanted[app.manifest.ID] = app
		}
	}
	for id, run := range service.longs.runs {
		if wanted[id] == nil && run.running {
			run.stop.tell()
			run.running = false
		}
		if wanted[id] == nil {
			delete(service.longs.runs, id)
		}
	}
	now := time.Now()
	for id, app := range wanted {
		run := service.longs.runs[id]
		if run == nil {
			run = &longRun{}
			service.longs.runs[id] = run
		}
		if _, shut := app.places.people.shuts(); shut || run.running || now.Before(run.nextStart) {
			continue
		}
		run.running, run.stop = true, newRunStop()
		stop := run.stop
		ctx.Go("an app's long run", func() {
			started := time.Now()
			_, err := service.perform(ctx, performance{app: app, action: app.manifest.LongRunning.Action, by: byLongRunning, long: stop,
				told: map[string]any{"longRunning": true}})
			if service.longRunOver(run, stop, started, err, ctx.Err() != nil) {
				service.keepLongRuns(ctx)
			}
		})
	}
}

// longRunOver keeps how an app's long run ended and when the next begins, and
// says whether that is now, as another version of the app is installed.
func (service *Service) longRunOver(run *longRun, stop *runStop, started time.Time, err error, over bool) (anew bool) {
	service.longs.mu.Lock()
	defer service.longs.mu.Unlock()
	run.running, anew = false, stop.renews()
	stop.renewed()
	switch {
	case anew:
		run.failures, run.nextStart = 0, time.Time{}
	case err != nil && !over:
		run.failures++
		run.lastError = runFailureCode(err)
		run.nextStart = time.Now().Add(min(time.Duration(run.failures*run.failures)*longRunRest, longRunBackoffMax))
	case time.Since(started) >= appengine.MaxLongCall-longRunWaitMax:
		// It ran its hour: again at once.
		run.failures, run.nextStart = 0, time.Time{}
	default:
		run.failures, run.nextStart = 0, time.Now().Add(longRunRest)
	}
	return anew
}

// wait is leafen_wait for a long run: it rests up to a minute, and says
// whether to stop — the app stopped or the server stops, or its hour is
// nearly up.
func wait(stop *runStop) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		if stop == nil {
			return nil, saysNo(reasonRequest, "leafen_wait is for an action the manifest marks longRunning")
		}
		request := struct {
			Ms int64 `json:"ms"`
		}{}
		_ = json.Unmarshal(payload, &request)
		timer := time.NewTimer(min(max(time.Duration(request.Ms)*time.Millisecond, 0), longRunWaitMax))
		defer timer.Stop()
		if told, stopped := stop.now(); !stopped {
			select {
			case <-timer.C:
			case <-told:
			case <-ctx.Done():
			}
		}
		_, stopped := stop.now()
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < longRunWaitMax {
			stopped = true
		}
		return json.Marshal(map[string]bool{"stop": stopped || ctx.Err() != nil})
	}
}
