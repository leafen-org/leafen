package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
// growing pause when it fails, and not while the app is stopped. Where more
// apps keep one running than the server has places for, they take turns
// (long_turns.go). Another version installed ends it and begins it as its own
// (version_runs.go).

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

// keepLongRuns starts each app's long run that should be running, isn't and has
// its turn, and stops those of apps stopped or gone; it is called on the
// platform's tick, and as a run ends, within the platform's opening (ctx ends
// as platform.db closes).
func (service *Service) keepLongRuns(ctx interface {
	context.Context
	Go(string, func())
	Over() bool
}) {
	on := service.goesOn(ctx)
	service.longs.mu.Lock()
	defer service.longs.mu.Unlock()
	if ctx.Over() {
		return
	}
	service.longs.opens(ctx)
	wanted, shut := map[string]*installed{}, map[string]bool{}
	for _, app := range service.installedApps() {
		if app.manifest.LongRunning != nil && app.runs() && app.data != nil && on && !service.leaves(app) {
			wanted[app.manifest.ID] = app
			_, shut[app.manifest.ID] = app.places.people.shuts()
		}
	}
	for _, id := range service.longs.turns(shut, time.Now(), service.longPlaces()) {
		app := wanted[id]
		run, stop := service.longs.begin(id)
		ctx.Go("an app's long run", func() {
			started := time.Now()
			_, err := service.perform(ctx, performance{app: app, action: app.manifest.LongRunning.Action, by: byLongRunning, long: stop,
				told: map[string]any{"longRunning": true}})
			if service.longs.over(run, started, time.Now(), err, ctx.Err() != nil) {
				service.keepLongRuns(ctx)
			}
		})
	}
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
