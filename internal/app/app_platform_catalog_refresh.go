//go:build !leafen_noapps

package app

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// refreshAppCatalog reads an address catalog again; a failure keeps the
// index last read and when it was read (fetched_at), saying why, so the
// market tells a catalog it couldn't read, and since when, from one that
// lists no app. Reading ends as the server begins to stop, so an address that
// doesn't answer doesn't keep the server from stopping, and that isn't the
// catalog's failure: it stays due.
func refreshAppCatalog(app core.App, catalog storedAppCatalog, now time.Time) error {
	if catalog.Source != "url" {
		return nil
	}
	return appCatalogReads.once(catalog.ID, func() error { return readAppCatalogAgain(app, catalog, now) })
}

func readAppCatalogAgain(app core.App, catalog storedAppCatalog, now time.Time) error {
	stopping := appPlatformBackgroundOf(app).ctx
	ctx, cancel := context.WithTimeout(stopping, 90*time.Second)
	defer cancel()
	index, _, err := fetchVerifiedAppCatalog(ctx, catalog.URL, catalog.PublicKey)
	if err != nil && stopping.Err() != nil {
		return err
	}
	if err != nil {
		_, _ = app.DB().Update(appCatalogsTable, dbx.Params{"last_error": appOneLine(err.Error(), 300)},
			dbx.HashExp{"id": catalog.ID}).Execute()
		return err
	}
	if _, err := app.DB().Update(appCatalogsTable, dbx.Params{"index_json": string(index), "fetched_at": now.UnixMilli(), "last_error": ""},
		dbx.HashExp{"id": catalog.ID}).Execute(); err != nil {
		return err
	}
	return applyAppCatalogRevocations(app, now)
}

// ensureOfficialAppCatalog trusts the official catalog on a server whose
// build names one, as it lists the built-in apps: Leafen's apps that aren't
// built in, as Drive, come from it, and an administrator chooses which to
// install. A build that names another address or key reads it anew.
func ensureOfficialAppCatalog(app core.App, now time.Time) error {
	if appOfficialCatalogURL == "" || appOfficialCatalogKey == "" {
		return nil
	}
	catalog, err := loadAppCatalog(app, appOfficialCatalogID)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = app.DB().Insert(appCatalogsTable, dbx.Params{
			"id": appOfficialCatalogID, "name": "Leafen", "kind": "official", "source": "url", "url": appOfficialCatalogURL,
			"public_key": appOfficialCatalogKey, "index_json": "", "fetched_at": 0, "created_by": "", "created": now.UnixMilli(),
		}).Execute()
		return err
	}
	if err != nil || (catalog.URL == appOfficialCatalogURL && catalog.PublicKey == appOfficialCatalogKey) {
		return err
	}
	_, err = app.DB().Update(appCatalogsTable, dbx.Params{"url": appOfficialCatalogURL, "public_key": appOfficialCatalogKey, "fetched_at": 0},
		dbx.HashExp{"id": appOfficialCatalogID}).Execute()
	return err
}

// refreshDueAppCatalogs reads again the catalogs not read for a while, the
// official one first put in place: one that couldn't be read stays due, read
// again each time the upkeep runs until it reads.
func refreshDueAppCatalogs(app core.App, now time.Time) error {
	if err := ensureOfficialAppCatalog(app, now); err != nil {
		return err
	}
	catalogs, err := loadAppCatalogs(app)
	if err != nil {
		return err
	}
	for _, catalog := range catalogs {
		if catalog.Source == "url" && now.Sub(time.UnixMilli(catalog.FetchedAt)) >= appCatalogRefreshHours*time.Hour && outwardURLRefused(catalog.URL) == nil {
			_ = refreshAppCatalog(app, catalog, now)
		}
	}
	return applyAppCatalogRevocations(app, now)
}
