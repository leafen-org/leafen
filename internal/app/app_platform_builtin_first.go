//go:build !leafen_noapps

package app

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Built-in apps installed at first (builtin.json "installedAtFirst"): an app
// Leafen puts in place itself rather than waiting for an administrator to find
// it in "앱 둘러보기". No shipped app is marked so now. Leafen installs such
// an app once on a server that never had it, under its own name, as an
// administrator would, and lets everyone of each organization use it the
// first time it meets that organization: at start for those already there (a
// server that ran before the app came too), and as each new one is made (the
// first setup's, an agent's start). What an administrator chose stands: an
// app ever installed on the server, removed since or not, isn't installed
// again, and an organization whose people were ever set for it, narrowed or
// emptied since or not, isn't set again. One Leafen installed follows the
// executable's newer versions. An app an administrator or a person installs
// for the same files, before or after, is the one they open in by default
// (grantedApps' order), and Leafen's stays under "이 앱으로 열기".

// appBuiltinsAtFirst keeps the offers one at a time: the start's and a new
// organization's may come together.
var appBuiltinsAtFirst sync.Mutex

// startAppPlatformWorkers starts the app platform's own work as the server
// starts: the apps' workers, the saving of their usage, their long runs and
// the built-in apps installed at first, offered now and to each new
// organization.
func startAppPlatformWorkers(app core.App, background *appPlatformBackground) {
	startAppWorkerExecutor(app, background)
	followAppPeople(app)
	startAppUsageSaving(app, background)
	startAppLongRunner(app, background)
	offer := func() {
		background.run(func(context.Context) {
			if err := offerAppBuiltinsAtFirst(app); err != nil {
				app.Logger().Warn("leafen built-in apps at first failed", "error", err)
			}
		})
	}
	app.OnRecordAfterCreateSuccess(organizationsCollection).BindFunc(func(event *core.RecordEvent) error {
		offer()
		return event.Next()
	})
	offer()
}

// offerAppBuiltinsAtFirst installs each built-in app installed at first on a
// server that never had it, and grants it to everyone of each tenancy whose
// people were never set for it. Only the manifest is read where nothing is to
// install, and the files to store go through a spool on disk: they are tens of
// megabytes, which a server's memory needn't hold.
func offerAppBuiltinsAtFirst(app core.App) error {
	appBuiltinsAtFirst.Lock()
	defer appBuiltinsAtFirst.Unlock()
	source := appBuiltinSourceNow()
	listed, err := readAppBuiltinList(source)
	if err != nil {
		return err
	}
	for _, builtin := range listed {
		if !builtin.InstalledAtFirst {
			continue
		}
		raw, err := fs.ReadFile(source, builtin.Folder+"/"+appManifestFile)
		if err != nil {
			return err
		}
		manifest := struct {
			ID      string `json:"id"`
			Version string `json:"version"`
		}{}
		if err := json.Unmarshal(raw, &manifest); err != nil {
			return err
		}
		installs, err := loadAppInstalls(app, "[[app_id]] = {:appId}", dbx.Params{"appId": manifest.ID})
		if err != nil {
			return err
		}
		var install storedAppInstall
		if len(installs) == 0 {
			pkg, done, err := readAppBuiltinSpooled(app.DataDir(), source, builtin.Folder)
			if err != nil {
				return err
			}
			hash, err := keepAppBuiltinPackage(app, pkg, "")
			done()
			if errors.Is(err, errAppRevoked) {
				continue
			}
			if err != nil {
				return err
			}
			if install, err = installAppPackage(app, hash, appPermissionsHash(pkg.Manifest), "", false); err != nil {
				return err
			}
			catchUpAppDataEverywhere(app, install)
		} else if install, err = followAppBuiltinAtFirst(app, installs[0], source, builtin.Folder, manifest.Version); err != nil {
			return err
		}
		if install.Status != "active" || install.RemovedAt > 0 {
			continue
		}
		if err := grantAppBuiltinAtFirst(app, install); err != nil {
			return err
		}
	}
	return nil
}

// followAppBuiltinAtFirst moves an install Leafen made itself to the
// executable's newer version of the app, as long as it asks for nothing more
// and keeps the app's data: no one installed it, so no one would see the
// update to take it. One an administrator installed shows the update as any
// built-in app's does.
func followAppBuiltinAtFirst(app core.App, install storedAppInstall, source fs.FS, folder, version string) (storedAppInstall, error) {
	if install.InstalledBy != "" || install.RemovedAt > 0 {
		return install, nil
	}
	_, installed, err := loadAppPackage(app, install.PackageHash)
	if err != nil || appVersionChange(installed.Version, version) != "update" {
		return install, err
	}
	pkg, done, err := readAppBuiltinSpooled(app.DataDir(), source, folder)
	if err != nil {
		return install, err
	}
	defer done()
	// Both versions' approvals as this Leafen takes them, not the one kept
	// at install, which an earlier Leafen may have taken otherwise.
	approved := appPermissionsHash(pkg.Manifest)
	if appPermissionsHash(installed) != approved {
		return install, nil
	}
	hash, err := keepAppBuiltinPackage(app, pkg, "")
	if errors.Is(err, errAppRevoked) {
		return install, nil
	}
	if err != nil {
		return install, err
	}
	updated, err := installAppPackage(app, hash, approved, "", false)
	if errors.Is(err, errAppDataRemovals) {
		return install, nil
	}
	if err != nil {
		return install, err
	}
	catchUpAppDataEverywhere(app, updated)
	return updated, nil
}

// readAppBuiltinSpooled reads a built-in app's folder as a package whose
// files wait on disk in the data folder, as an uploaded package's do; done
// removes them.
func readAppBuiltinSpooled(dataDir string, source fs.FS, folder string) (pkg appPackage, done func(), err error) {
	spool, err := serverSpoolDir(dataDir, "app-builtin")
	if err != nil {
		return appPackage{}, nil, err
	}
	done = func() { _ = os.RemoveAll(spool) }
	defer func() {
		if err != nil {
			done()
		}
	}()
	archive, files := filepath.Join(spool, "package"), filepath.Join(spool, "files")
	out, err := os.Create(archive)
	if err != nil {
		return appPackage{}, nil, err
	}
	err = writeAppFolderPackageWith(out, source, folder, zip.Store)
	if closed := out.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = os.Mkdir(files, 0o700)
	}
	if err == nil {
		pkg, err = readAppPackageFile(archive, files, appPackageMaxBytes)
	}
	if err != nil {
		return appPackage{}, nil, fmt.Errorf("built-in app %s: %w", folder, err)
	}
	return pkg, done, nil
}

// grantAppBuiltinAtFirst lets everyone use an installed app in each tenancy
// whose people for it were never set — by an administrator or by this.
func grantAppBuiltinAtFirst(app core.App, install storedAppInstall) error {
	tenancies, err := appTenancies(app)
	if err != nil {
		return err
	}
	set, err := appGrantTenanciesEverSet(app, install.ID)
	if err != nil {
		return err
	}
	grants := []appGrantWire{}
	for _, tenancy := range tenancies {
		if !set[tenancy.Key] {
			grants = append(grants, appGrantWire{TenancyKey: tenancy.Key, Everyone: true, UserIDs: []string{}})
		}
	}
	if len(grants) == 0 {
		return nil
	}
	return setAppGrants(app, install.ID, grants, "")
}

// appGrantTenanciesEverSet are the tenancies an install's people were ever
// set in, by its history of grants (each kept as an audit event) and by the
// grants it has now.
func appGrantTenanciesEverSet(app core.App, installID string) (map[string]bool, error) {
	set := map[string]bool{}
	details := []string{}
	if err := app.DB().NewQuery(`SELECT [[detail_json]] FROM {{leafen_app_audit_events}}
		WHERE [[install_id]] = {:id} AND [[action]] = 'grants'`).Bind(dbx.Params{"id": installID}).Column(&details); err != nil {
		return nil, err
	}
	for _, detail := range details {
		recorded := struct {
			Grants []appGrantWire `json:"grants"`
		}{}
		// An event that can't be read names no tenancy; the grants the
		// install has now still count below.
		_ = json.Unmarshal([]byte(detail), &recorded)
		for _, grant := range recorded.Grants {
			set[grant.TenancyKey] = true
		}
	}
	grants, err := loadAppGrants(app, installID)
	if err != nil {
		return nil, err
	}
	for _, grant := range grants {
		set[grant.TenancyKey] = true
	}
	return set, nil
}
