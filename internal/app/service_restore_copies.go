package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/storedfiles"
)

// dropPassedServiceRestores lets go of what a service's restore put aside
// before before — its database in service-restores, its files there or in the
// service's area (backup_restore_service_switch.go) —, kept as long as the
// data from before a restore of the whole server is: each restore left
// another copy of all the service's files, for good. A switch that waits for
// the server's next start still needs its own, and what was put aside with a
// legal hold of the service's in force in it stays, as a whole restore's does
// (restore_kept_aside.go).
func dropPassedServiceRestores(ctx context.Context, app core.App, before time.Time) {
	dataDir := app.DataDir()
	if serviceSwitchWaits(dataDir) {
		return
	}
	held := heldServiceAsides(ctx, dataDir)
	passed := []string{}
	for _, folder := range serviceAsides(dataDir, before) {
		if !slices.ContainsFunc(held, func(one heldServiceAside) bool { return one.folder == folder }) {
			passed = append(passed, folder)
		}
	}
	for _, area := range storedfiles.Areas() {
		// Its files are in a folder of their own, named apart from its database's.
		if !slices.ContainsFunc(held, func(one heldServiceAside) bool { return one.service == area.Service() }) {
			passed = append(passed, area.KeptBefore(dataDir, before)...)
		}
	}
	for _, folder := range passed {
		if ctx.Err() != nil {
			return
		}
		if err := os.RemoveAll(folder); err != nil {
			app.Logger().Warn("what a service's restore replaced couldn't be let go of; it is tried again next hour", "folder", folder, "error", err)
		}
	}
}

// serviceAsides are the folders services' restores put their databases aside
// in before a time.
func serviceAsides(dataDir string, before time.Time) []string {
	folders := []string{}
	for _, place := range []string{core.LocalBackupsDirName, dataDiskWorkName} {
		folders = append(folders, datafiles.AsideBefore(filepath.Join(dataDir, place, serviceRestoresFolderName), before)...)
	}
	return folders
}

// heldServiceAside is what a service's restore put aside with a legal hold of
// the service's in force in it.
type heldServiceAside struct {
	service, folder string
	at              time.Time
}

// heldServiceAsides are those there are. Where the database put aside can't
// say — a damaged one, restored for it —, the one that came in its place does.
func heldServiceAsides(ctx context.Context, dataDir string) []heldServiceAside {
	asides := []heldServiceAside{}
	for _, folder := range serviceAsides(dataDir, time.Now().Add(time.Hour)) {
		service, at, _ := datafiles.AsideOf(filepath.Base(folder))
		held, err := serviceHeldIn(ctx, folder, service)
		if err != nil {
			held, _ = serviceHeldIn(ctx, dataDir, service) // dropped read: neither can say, and it goes at its time
		}
		if held {
			asides = append(asides, heldServiceAside{service: service, folder: folder, at: at})
		}
	}
	return asides
}

// projectHeldServiceAsides is those as the screen lists them, beside what whole
// restores put aside.
func projectHeldServiceAsides(app core.App) []administratorRestoreAside {
	projected := []administratorRestoreAside{}
	for _, aside := range slices.Backward(heldServiceAsides(context.Background(), app.DataDir())) {
		projected = append(projected, administratorRestoreAside{Folder: filepath.Base(aside.folder), Service: aside.service,
			At: aside.at.Format(time.RFC3339), Until: aside.at.Add(restoreKeepFor).Format(time.RFC3339), LegalHold: true})
	}
	return projected
}

// deleteHeldServiceAside deletes one by its folder's name, and says whether
// there was one. Its files kept in the service's area go with the hour's look,
// once their time is over.
func deleteHeldServiceAside(ctx context.Context, dataDir, name string) (found bool, err error) {
	for _, aside := range heldServiceAsides(ctx, dataDir) {
		if filepath.Base(aside.folder) == name {
			found, err = true, errors.Join(err, os.RemoveAll(aside.folder))
		}
	}
	return found, err
}
