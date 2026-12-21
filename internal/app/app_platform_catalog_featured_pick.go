//go:build !leafen_noapps

package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The app the start screen offers its administrators
// (account_start_screen_featured.go) is the official catalog's choice: the
// first of its featured apps that is an app on the app platform. Only it, and
// only while it can be installed here as Browse would — not retired, revoked
// by a catalog, nor needing a newer Leafen — and isn't installed already: then
// nothing is offered, not the next one. The catalog is the one Leafen's build
// trusts by itself, as last read: none while it couldn't be read the last time
// it was asked, nor while the server's outside connections are off, where its
// package couldn't be fetched. Which app that is changes only as the catalogs
// are read again, so it is worked out once for what they last read; whether
// it is installed is asked each time.

func init() {
	startScreenFeaturedPick = officialFeaturedPick
}

// featuredPickKept is the catalogs' choice as last worked out, for the
// catalogs as they were read then (featuredPickReads).
var featuredPickKept struct {
	sync.Mutex
	reads string
	entry *appCatalogApp
}

func officialFeaturedPick(ctx context.Context, app core.App) *accountStartScreenFeatured {
	if outwardConnectionsOff() {
		return nil
	}
	installed, platform := appPlatformInstalls(ctx)
	if !platform {
		return nil
	}
	entry := officialFeaturedEntry(app)
	if entry == nil || installed[entry.ID] != "" {
		return nil
	}
	return &accountStartScreenFeatured{App: entry.ID, Catalog: appOfficialCatalogID, Name: appTextOrEmpty(entry.Name), Version: entry.Version,
		IconURL: appCatalogEntryIcon(entry.Icon)}
}

// featuredPickReads says how the trusted catalogs were last read: each by its
// id, when, and whether that read failed.
func featuredPickReads(app core.App) (string, error) {
	rows := []struct {
		ID        string `db:"id"`
		FetchedAt int64  `db:"fetched_at"`
		Failed    bool   `db:"failed"`
	}{}
	err := app.DB().NewQuery(`SELECT [[id]], [[fetched_at]], [[last_error]] != '' AS [[failed]] FROM {{leafen_app_catalogs}} ORDER BY [[id]]`).All(&rows)
	reads := strings.Builder{}
	for _, row := range rows {
		fmt.Fprintf(&reads, "%s:%d:%t;", row.ID, row.FetchedAt, row.Failed)
	}
	return reads.String(), err
}

// officialFeaturedEntry is the official catalog's entry for the app it
// features, nil for none or one that can't be installed here.
func officialFeaturedEntry(app core.App) *appCatalogApp {
	reads, err := featuredPickReads(app)
	if err != nil {
		app.Logger().Warn("leafen: the catalogs weren't read for the start screen's featured app", "error", err)
		return nil
	}
	featuredPickKept.Lock()
	defer featuredPickKept.Unlock()
	if featuredPickKept.reads != reads {
		entry, err := featuredEntryOf(app)
		if err != nil {
			app.Logger().Warn("leafen: the start screen's featured app wasn't worked out", "error", err)
			return nil
		}
		featuredPickKept.reads, featuredPickKept.entry = reads, entry
	}
	return featuredPickKept.entry
}

// featuredEntryOf works the official catalog's featured app out from what the
// catalogs last read.
func featuredEntryOf(app core.App) (*appCatalogApp, error) {
	catalog, err := loadAppCatalog(app, appOfficialCatalogID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	index, ok := readAppCatalogIndex(catalog)
	if catalog.Kind != "official" || catalog.LastError != "" || !ok {
		return nil, nil
	}
	var entry *appCatalogApp
	for _, id := range index.Featured {
		if at := slices.IndexFunc(index.ServiceApps, func(each appCatalogApp) bool { return each.ID == id }); at >= 0 {
			found := index.ServiceApps[at]
			entry = &found
			break
		}
	}
	if entry == nil || appCatalogIndexRetires(index, entry.ID) || appNeedsLeafen(appManifest{MinLeafen: entry.MinLeafen}) != "" {
		return nil, nil
	}
	revoked, err := serviceAppRevocations(app)
	if err != nil {
		return nil, err
	}
	if revoked.Revoked(entry.KeyFingerprint, entry.Digest) != "" {
		return nil, nil
	}
	return entry, nil
}
