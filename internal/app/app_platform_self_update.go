//go:build !leafen_noapps

package app

import (
	"context"
	"errors"
	"reflect"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/appupdate"
)

// A page plugin from Leafen's own list, or one Leafen carries itself, is
// brought to the version there with no one asked, by the one rule an app on
// the app platform goes by too (internal/appupdate). What a version asks
// beyond the one installed is what its approval says (appPermissionsHash):
// one whose approval isn't the installed one's waits, whether it asks more or
// less, for people who added the plugin themselves are asked to agree again
// and an address opened to anyone closes over it. One that changes what the
// plugin keeps in people's pages waits as well.

const (
	// pluginIdleWait is how long a version waits for the plugin's runs under way to end, before the next look.
	pluginIdleWait = time.Minute
	pluginIdleLook = 50 * time.Millisecond
)

// listedPlugin is a page plugin's version its list has, and how its package is brought and kept here, answering its hash.
type listedPlugin struct {
	appupdate.Listed
	bring func(ctx context.Context) (string, error)
}

// updatePagePlugin brings an installed page plugin to the version its list
// has, where it may come by itself, and says what came of it. official says
// the version installed came from that list.
func updatePagePlugin(ctx context.Context, app core.App, install storedAppInstall, listed listedPlugin, official bool, now time.Time) appupdate.Outcome {
	_, current, err := loadAppPackage(app, install.PackageHash)
	before, unread := loadAppUpdatesKept(app, install.ID)
	if err := errors.Join(err, unread); err != nil {
		return appupdate.Outcome{Wait: appupdate.Unread, Err: err}
	}
	kept := before
	came := func(wait appupdate.Wait, tell bool, err error) appupdate.Outcome {
		if kept != before {
			err = errors.Join(err, keepAppUpdates(app, install, kept))
		}
		return appupdate.Outcome{Wait: wait, Names: current.Name, Version: listed.Version, Target: appNoticeAdministratorTarget, Tell: tell, Err: err}
	}
	if wait := kept.Worth(listed.Listed, appupdate.Installed{Version: current.Version, Official: official}, appupdate.Later(appVersionChange), now); wait != "" {
		return came(wait, false, nil)
	}
	hash, err := listed.bring(ctx)
	switch {
	case errors.Is(err, errAppRevoked):
		return came(appupdate.Revoked, false, nil)
	case ctx.Err() != nil:
		return came(appupdate.Unread, false, ctx.Err())
	case err != nil:
		return came(appupdate.Unread, kept.DidNotCome(now), err)
	}
	_, next, err := loadAppPackage(app, hash)
	if err != nil {
		return came(appupdate.Unread, false, err)
	}
	pages, err := pluginChangesPages(app, install, current, hash, next)
	if err != nil {
		return came(appupdate.Unread, false, err)
	}
	found := appupdate.Found{NeedsLeafen: appNeedsLeafen(next) != "", AsksMore: appPermissionsHash(next) != appPermissionsHash(current), PageData: pages}
	if wait := found.Waits(); wait != "" {
		kept.WaitsFor(wait, now)
		return came(wait, false, nil)
	}
	if !pluginIdle(ctx, install.ID, kept.WaitedLong(now)) {
		return came(appupdate.Busy, false, nil)
	}
	installed, err := installAppPackageOver(app, hash, appPermissionsHash(next), "", false, install.PackageHash)
	switch {
	case errors.Is(err, errAppInstalledSince):
		return appupdate.Outcome{Wait: appupdate.Held}
	case err != nil:
		kept.WaitsFor(appupdate.Failed, now)
		return came(appupdate.Failed, true, err)
	}
	// Its steps are recorded as the new version's in each organization, as after an administrator's update.
	catchUpAppDataEverywhere(ctx, app, installed)
	return appupdate.Outcome{Names: next.Name, Version: next.Version, Target: appNoticeAdministratorTarget, Tell: true}
}

// pluginChangesPages says whether a version changes what the plugin keeps in
// people's pages: its databases and pages in an organization, or each person's own.
func pluginChangesPages(app core.App, install storedAppInstall, current appManifest, hash string, next appManifest) (bool, error) {
	changes, err := appDataUpdateChanges(app, install, hash, next, "")
	if err != nil || len(changes) > 0 {
		return len(changes) > 0, err
	}
	was, err := loadAppPersonDataSteps(app, install.PackageHash, current)
	if err != nil {
		return false, err
	}
	will, err := loadAppPersonDataSteps(app, hash, next)
	return !reflect.DeepEqual(was, will), err
}

// pluginIdle waits for a moment none of the plugin's runs is under way and,
// unless its version waited long for that, no one is in its rooms: false where none came.
func pluginIdle(ctx context.Context, installID string, roomsPass bool) bool {
	free := func() bool {
		return !appWorkers.working(installID) && (roomsPass || !appRoomRegistry.occupied(installID))
	}
	over := time.Now().Add(pluginIdleWait)
	for !free() {
		if time.Now().After(over) || !waitUnlessStopped(ctx, pluginIdleLook) {
			return false
		}
	}
	return true
}

// installedPagePlugins are the page plugins installed and not in the trash, by their app's id, with where each version came from.
func installedPagePlugins(app core.App) (map[string]installedPagePlugin, error) {
	installs, err := loadAppInstalls(app, "[[removed_at]] = 0", dbx.Params{})
	if err != nil {
		return nil, err
	}
	plugins := map[string]installedPagePlugin{}
	for _, install := range installs {
		each := installedPagePlugin{install: install}
		if err := app.DB().NewQuery(`SELECT [[trust]], [[catalog_id]] FROM {{leafen_app_packages}} WHERE [[hash]] = {:hash}`).
			Bind(dbx.Params{"hash": install.PackageHash}).Row(&each.trust, &each.catalogID); err != nil {
			return nil, err
		}
		plugins[install.AppID] = each
	}
	return plugins, nil
}

type installedPagePlugin struct {
	install          storedAppInstall
	trust, catalogID string
}

// leafens says whether the version installed came from Leafen: its own list, or the plugins it carries, one of which may go over to the list.
func (plugin installedPagePlugin) leafens() bool {
	return plugin.trust == appTrustBuiltin || plugin.trust == appTrustCatalog && plugin.catalogID == appOfficialCatalogID
}
