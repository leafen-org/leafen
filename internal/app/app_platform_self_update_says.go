//go:build !leafen_noapps

package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/appupdate"
)

// What the lists of installed apps say beside a newer version: whether it
// comes by itself, or why it waits for the administrator — by the very rule
// the versions come by (internal/appupdate), and by what the last look found.

const (
	appSelfUpdateComes = "comes"
	appSelfUpdateOff   = "off"
)

// listedVersion is a catalog's entry as the rule reads it: a page plugin by
// its package's own hash, an app on the app platform by its file's SHA-256.
func listedVersion(catalogID string, entry appCatalogApp) appupdate.Listed {
	listed := appupdate.Listed{Catalog: catalogID, App: entry.ID, Version: entry.Version, Package: entry.Package.PackageHash,
		NeedsLeafen: leafenNeeded(entry.MinLeafen) != ""}
	if entry.Kind == appCatalogKindServiceApp {
		listed.Package = entry.Package.SHA256
	}
	return listed
}

// listedBuiltin is a plugin Leafen carries, as the rule reads it.
func listedBuiltin(builtin appBuiltin) appupdate.Listed {
	return appupdate.Listed{Catalog: appBuiltinCatalogID, App: builtin.Package.Manifest.ID, Version: builtin.Package.Manifest.Version, Package: builtin.Package.Hash}
}

// appSelfUpdates says it of any listed version, "" for one that is no update.
type appSelfUpdates struct {
	app     core.App
	off     bool
	plugins map[string]installedPagePlugin
}

func readAppSelfUpdates(app core.App) (appSelfUpdates, error) {
	plugins, err := installedPagePlugins(app)
	return appSelfUpdates{app: app, off: appUpdatesOff(app), plugins: plugins}, err
}

// says is what stands beside a version its catalog lists, change what installing it would do (appInstalledChange).
//
// What is remembered of a plugin that couldn't be read says nothing beside
// it: the version is offered as any was, and the log has why.
func (updates appSelfUpdates) says(ctx context.Context, listed appupdate.Listed, change, kind string) string {
	if change != "update" {
		return ""
	}
	if updates.off {
		return appSelfUpdateOff
	}
	wait, err := updates.pluginWaits(listed)
	if err != nil {
		updates.app.Logger().Warn("leafen page plugin's updates weren't read", "app", listed.App, "error", err)
		return ""
	}
	if kind == appCatalogKindServiceApp {
		wait = appupdate.Elsewhere
		for _, service := range servicesOn() {
			if service.UpdateWaits != nil && serviceAnswers(ctx, service) && service.AppsInstalled(ctx)[listed.App] != "" {
				wait = service.UpdateWaits(ctx, listed)
			}
		}
	}
	if wait == "" || wait == appupdate.Busy {
		return appSelfUpdateComes
	}
	return string(wait)
}

func (updates appSelfUpdates) pluginWaits(listed appupdate.Listed) (appupdate.Wait, error) {
	plugin, held := updates.plugins[listed.App]
	if !held {
		return appupdate.Elsewhere, nil
	}
	kept, err := loadAppUpdatesKept(updates.app, plugin.install.ID)
	if err != nil {
		return "", err
	}
	stored, _, err := loadAppPackage(updates.app, plugin.install.PackageHash)
	if err != nil {
		return "", err
	}
	official := plugin.leafens() && (listed.Catalog == appBuiltinCatalogID || listed.Catalog == appOfficialCatalogID)
	return kept.Says(listed, appupdate.Installed{Version: stored.Version, Official: official}, appupdate.Later(appVersionChange), time.Now()), nil
}
