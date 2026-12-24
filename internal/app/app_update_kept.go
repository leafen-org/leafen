package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/appupdate"
)

// What is remembered of a page plugin's updates (appupdate.Kept), beside its install.

func loadAppUpdatesKept(app core.App, installID string) (appupdate.Kept, error) {
	text := ""
	err := app.DB().NewQuery(`SELECT [[updates]] FROM {{leafen_app_installs}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": installID}).Row(&text)
	return appupdate.ReadKept(text), err
}

// keepAppUpdates remembers it, while the version it is about is the one installed.
func keepAppUpdates(app core.App, install storedAppInstall, kept appupdate.Kept) error {
	_, err := app.DB().Update(appInstallsTable, dbx.Params{"updates": kept.Text()},
		dbx.HashExp{"id": install.ID, "package_hash": install.PackageHash}).Execute()
	return err
}

// appUpdatesAfterInstall is what is remembered once a version is installed over the one an install has.
func appUpdatesAfterInstall(app core.App, install storedAppInstall, version string) (string, error) {
	kept, err := loadAppUpdatesKept(app, install.ID)
	if err != nil {
		return "", err
	}
	stored, _, err := loadAppPackage(app, install.PackageHash)
	if err != nil {
		return "", err
	}
	return kept.AfterInstall(stored.Version, version, appupdate.Later(appVersionChange)).Text(), nil
}
