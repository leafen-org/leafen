//go:build !leafen_noapps

package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The version of an app a server is offered. An index has one entry an app,
// at its newest version, and beside it the older versions servers too old for
// that one still install (internal/applisting, OlderMost). Every reader of an
// index has each app at the newest version that installs on this server
// (fitAppCatalog, as the index is read): Browse, an install from a catalog —
// an agent's too —, the versions that come by themselves, the start screen's
// featured app. Where that is an older one the entry keeps its own, which
// Browse names with the Leafen it needs. An app none of whose versions
// installs here stands at its newest, as one that needs a newer Leafen.

// at is the entry with another of its versions in place of its own.
func (entry appCatalogApp) at(version appCatalogVersion) appCatalogApp {
	entry.appCatalogVersion = version
	return entry
}

// fitAppCatalog has each of an index's apps at the newest version this server
// may install. One the index revokes is passed over, as is one that doesn't
// read: the catalog's keeper is told of that as they sign it
// (appCatalogCommand), and it costs a server no more than that version.
func fitAppCatalog(index *appCatalogIndex) {
	packages, platform := map[string]bool{}, map[string]bool{}
	for _, revoked := range index.Revoked {
		packages[revoked.PackageHash] = true
	}
	for _, revoked := range index.PlatformRevoked {
		platform[revoked.Key], platform[revoked.Digest] = true, true
	}
	delete(platform, "")
	revokes := func(version appCatalogVersion) bool {
		return packages[version.Package.PackageHash] || platform[version.KeyFingerprint] || platform[version.Digest]
	}
	for _, apps := range [][]appCatalogApp{index.Apps, index.ServiceApps} {
		for position, entry := range apps {
			if len(entry.Older) == 0 || leafenNeeded(entry.MinLeafen) == "" {
				continue
			}
			fits := (*appCatalogVersion)(nil)
			for at := range entry.Older {
				older := &entry.Older[at]
				if leafenNeeded(older.MinLeafen) == "" && appVersionChange(entry.Version, older.Version) == "downgrade" && !revokes(*older) &&
					(fits == nil || appVersionChange(fits.Version, older.Version) == "update") && appCatalogEntryProblem(entry.at(*older)) == "" {
					fits = older
				}
			}
			if fits == nil {
				continue
			}
			own := entry.appCatalogVersion
			apps[position] = entry.at(*fits)
			if !revokes(own) {
				apps[position].newest = &own
			}
		}
	}
}

// over is the entry for a server with a version of the app installed: an
// older version offered in place of the newest is no step back from the one
// installed, over which the newest stands as one that needs a newer Leafen.
func (entry appCatalogApp) over(installed string) appCatalogApp {
	if entry.newest == nil || appInstalledChange(installed, entry.Version) != "downgrade" {
		return entry
	}
	entry = entry.at(*entry.newest)
	entry.newest = nil
	return entry
}

// catalogPluginNewer names a page plugin's newest version in a catalog that
// offers this server an older one; nil for one offered at its newest.
func catalogPluginNewer(app core.App, catalogID, appID string) (*appCatalogNewerWire, error) {
	if catalogID == appBuiltinCatalogID {
		return nil, nil
	}
	catalog, err := loadAppCatalog(app, catalogID)
	if err != nil {
		return nil, err
	}
	index, _ := readAppCatalogIndex(catalog)
	for _, entry := range index.Apps {
		if entry.ID == appID && entry.newest != nil {
			installed, err := appInstalledVersion(app, appID)
			return entry.over(installed).newer(), err
		}
	}
	return nil, nil
}

// appInstalledVersion is the version of a page plugin installed here, "" for none.
func appInstalledVersion(app core.App, appID string) (string, error) {
	installs, err := loadAppInstalls(app, "[[app_id]] = {:app}", dbx.Params{"app": appID})
	if err != nil || len(installs) == 0 {
		return "", err
	}
	_, manifest, err := loadAppPackage(app, installs[0].PackageHash)
	return manifest.Version, err
}

// shown are the versions Browse may show of it: the one this server is offered, and its newest.
func (entry appCatalogApp) shown() []appCatalogVersion {
	if entry.newest == nil {
		return []appCatalogVersion{entry.appCatalogVersion}
	}
	return []appCatalogVersion{entry.appCatalogVersion, *entry.newest}
}

// newer names the app's newest version where this server is offered an older
// one, with the Leafen it needs; nil for an entry at its newest.
func (entry appCatalogApp) newer() *appCatalogNewerWire {
	if entry.newest == nil {
		return nil
	}
	return &appCatalogNewerWire{Version: entry.newest.Version, MinLeafen: entry.newest.MinLeafen}
}
