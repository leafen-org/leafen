package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/storedfiles"
)

// A service's restore whose switch could neither finish nor be taken back, as
// where the files' disk went meanwhile, leaves the service's file of one state
// and its files of the other until a start can do either
// (backup_restore_service_switch.go). The service is closed until then, while
// the rest of the server serves — and its backups and its replica go on: a
// copy of the two as they lie would bring back a service whose files don't
// open, and count as a good one. So no backup is made meanwhile, whoever asks
// for it, and a schedule's run fails and says so, as one whose files are away
// does. The replica goes on with everything else and keeps the service as it
// was before the restore: a server that stopped sending would stop a pair.

// serviceRestoredHalfway is the service whose switch waits for the next start,
// "" for one whose note can't be read, and false for none.
func serviceRestoredHalfway(dataDir string) (string, bool) {
	if !serviceSwitchWaits(dataDir) {
		return "", false
	}
	change := serviceSwitch{}
	// dropped read: a note that can't be read is a switch of any of them
	_ = readRestoreFile(filepath.Join(dataDir, serviceSwitchName), &change)
	return change.Service, true
}

// requireServicesWhole is an error while a service is halfway through its
// restore: a backup of it isn't made.
func requireServicesWhole(app core.App) error {
	service, halfway := serviceRestoredHalfway(app.DataDir())
	if !halfway {
		return nil
	}
	if !processServes(app) {
		return fmt.Errorf("the restore of a service's data stopped halfway, which the server finishes as it starts: %s, "+
			"and run this again", serverStartWords())
	}
	if service == "" {
		service = "a service"
	}
	return fmt.Errorf("the restore of %s's data stopped halfway, and a backup would hold it so: start the server again, which finishes "+
		"or undoes the restore; until then no backup is made", service)
}

// serviceWaitsWhole says whether the replica keeps a service as it was, for a
// restore of it that is halfway.
func serviceWaitsWhole(dataDir, service string) bool {
	halfway, waits := serviceRestoredHalfway(dataDir)
	return waits && (halfway == "" || halfway == service)
}

// servicePathsWaiting says which paths of the data folder are files of a
// service the replica keeps as it was.
func servicePathsWaiting(dataDir string) func(path string) bool {
	places := []string{}
	if _, waits := serviceRestoredHalfway(dataDir); waits {
		for _, area := range storedfiles.Areas() {
			if serviceWaitsWhole(dataDir, area.Service()) {
				places = append(places, area.Place()+"/")
			}
		}
	}
	return func(path string) bool {
		for _, place := range places {
			if strings.HasPrefix(path, place) {
				return true
			}
		}
		return false
	}
}
