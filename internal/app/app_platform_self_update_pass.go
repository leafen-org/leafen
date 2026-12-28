//go:build !leafen_noapps

package app

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/appupdate"
)

// The apps, games and page plugins from Leafen's own list keep themselves at
// the versions it has: once the list is read again, every hour and as the
// server starts, each with a newer version is looked at, one after another,
// and brought to it or left for the administrator (internal/appupdate). The
// administrators have one line of what came, however many did, and one of
// what failed. None come while the administrator turned that off
// (settings.autoUpdateOff), while the server's outside connections are off,
// while it holds its own work — a standby, a moved server —, or while a
// backup or a restore runs; and none by a list that wasn't read lately.

// appListReadLately is how long after the list was read its versions still come by themselves: a look late, no more.
const appListReadLately = (appCatalogRefreshHours + 2) * time.Hour

// appUpdateLooks are the looks asked for: one begins once any is, and those
// who wait for one (lookForAppUpdates) are told as the look that began after
// they asked is over.
var appUpdateLooks = struct {
	sync.Mutex
	wake    chan struct{}
	waiting []chan struct{}
}{wake: make(chan struct{}, 1)}

// lookForAppUpdates has a look begin, the one under way over first, and
// answers what is closed once it is over: the list was read again.
func lookForAppUpdates() <-chan struct{} {
	over := make(chan struct{})
	appUpdateLooks.Lock()
	appUpdateLooks.waiting = append(appUpdateLooks.waiting, over)
	appUpdateLooks.Unlock()
	select {
	case appUpdateLooks.wake <- struct{}{}:
	default:
	}
	return over
}

// startAppUpdates looks for the apps' new versions each time it is asked, one look at a time.
func startAppUpdates(app core.App, background *appPlatformBackground) {
	background.run(func(ctx context.Context) {
		for {
			select {
			case <-ctx.Done():
				return
			case <-appUpdateLooks.wake:
			}
			appUpdateLooks.Lock()
			waiting := appUpdateLooks.waiting
			appUpdateLooks.waiting = nil
			appUpdateLooks.Unlock()
			_ = guardedError(app, "app updates", func() error { updateApps(ctx, app); return nil })
			for _, over := range waiting {
				close(over)
			}
		}
	})
}

// appUpdatesOff says whether the server's administrator has no version come by itself.
func appUpdatesOff(app core.App) bool {
	settings, err := loadAppPlatformSettings(app)
	return err != nil || settings.AutoUpdateOff || outwardConnectionsOff()
}

// appUpdatesHeld says whether no version comes by itself now.
func appUpdatesHeld(app core.App) bool {
	return appUpdatesOff(app) || serverWorkHeld(app) || app.Store().Has(core.StoreKeyActiveBackup)
}

// updateApps is one look: each app the list has a newer version of, in turn.
func updateApps(ctx context.Context, app core.App) {
	came, failed := []appupdate.Outcome{}, []appupdate.Outcome{}
	defer func() { tellAppUpdates(app, came, failed) }()
	take := func(kind, id string, update func(now time.Time) appupdate.Outcome) bool {
		if ctx.Err() != nil || appUpdatesHeld(app) {
			return false
		}
		outcome := update(time.Now())
		if outcome.Err != nil && ctx.Err() == nil {
			app.Logger().Warn("leafen app update didn't come", "kind", kind, "app", id, "version", outcome.Version, "why", string(outcome.Wait), "error", outcome.Err)
		}
		switch {
		case outcome.Wait == "":
			app.Logger().Info("leafen app updated by itself", "kind", kind, "app", id, "version", outcome.Version)
			came = append(came, outcome)
		case outcome.Tell:
			failed = append(failed, outcome)
		}
		return true
	}
	plugins, err := installedPagePlugins(app)
	if err != nil {
		app.Logger().Warn("leafen app updates weren't looked for", "error", err)
		return
	}
	if !appUpdatesOutside(ctx, app, plugins, take) {
		return
	}
	// The plugins Leafen carries itself come with it, and their list is the program's.
	for _, builtin := range loadAppBuiltins() {
		plugin, held := plugins[builtin.Package.Manifest.ID]
		if !held {
			continue
		}
		listed := listedPlugin{Listed: listedBuiltin(builtin),
			bring: func(context.Context) (string, error) { return fetchAppBuiltinPackage(app, plugin.install.AppID, "") }}
		if !take("page-plugin", plugin.install.AppID, func(now time.Time) appupdate.Outcome {
			return updatePagePlugin(ctx, app, plugin.install, listed, plugin.leafens(), now)
		}) {
			return
		}
	}
}

// appUpdatesOutside looks through Leafen's own list, false where the look ends there.
func appUpdatesOutside(ctx context.Context, app core.App, plugins map[string]installedPagePlugin,
	take func(kind, id string, update func(time.Time) appupdate.Outcome) bool) bool {
	catalog, err := loadAppCatalog(app, appOfficialCatalogID)
	// A server whose build names no list has none, nor has one that never read it.
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		app.Logger().Warn("leafen app updates weren't looked for on the list", "error", err)
	}
	if err != nil || catalog.Kind != "official" || catalog.Source != "url" || catalog.LastError != "" ||
		time.Since(time.UnixMilli(catalog.FetchedAt)) > appListReadLately {
		return true
	}
	index, ok := readAppCatalogIndex(catalog)
	if !ok {
		return true
	}
	for _, service := range servicesOn() {
		if service.UpdateApp == nil || !serviceAnswers(ctx, service) {
			continue
		}
		installed := service.AppsInstalled(ctx)
		for _, entry := range index.ServiceApps {
			if version := installed[entry.ID]; version == "" || appInstalledChange(version, entry.Version) != "update" {
				continue
			}
			if !take(appCatalogKindServiceApp, entry.ID, func(time.Time) appupdate.Outcome {
				return service.UpdateApp(ctx, listedVersion(catalog.ID, entry))
			}) {
				return false
			}
		}
	}
	for _, entry := range index.Apps {
		plugin, held := plugins[entry.ID]
		if !held {
			continue
		}
		listed := listedPlugin{Listed: listedVersion(catalog.ID, entry),
			bring: func(ctx context.Context) (string, error) {
				return fetchAppCatalogPackage(ctx, app, catalog.ID, entry.ID, "")
			}}
		if !take(appCatalogKindPagePlugin, entry.ID, func(now time.Time) appupdate.Outcome {
			return updatePagePlugin(ctx, app, plugin.install, listed, plugin.leafens(), now)
		}) {
			return false
		}
	}
	return true
}
