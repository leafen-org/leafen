package app

import (
	"context"
	"os"
	"path/filepath"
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
// the server's next start still needs its own.
func dropPassedServiceRestores(ctx context.Context, app core.App, before time.Time) {
	dataDir := app.DataDir()
	if serviceSwitchWaits(dataDir) {
		return
	}
	passed := []string{}
	for _, place := range []string{core.LocalBackupsDirName, dataDiskWorkName} {
		passed = append(passed, datafiles.AsideBefore(filepath.Join(dataDir, place, serviceRestoresFolderName), before)...)
	}
	for _, area := range storedfiles.Areas() {
		passed = append(passed, area.KeptBefore(dataDir, before)...)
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
