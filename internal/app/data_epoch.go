package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The data epoch names which history the server's data is in. A restore,
// or taking one back, puts the data into another history (an earlier
// point, then edits from there), so it takes a new epoch; a device that
// knew another one holds copies from a history the server no longer has,
// and its writes, or its live edits, would carry that history back in.
// The server refuses them, and the device lets its copies go once its
// person agrees.
const (
	dataEpochStoreKey = "leafenDataEpoch"
	dataEpochHeader   = "X-Leafen-Data-Epoch"
	dataEpochQuery    = "epoch"
	// A restore made by the command line leaves this in the new data
	// folder, as the server isn't running to change the epoch itself.
	restoreEpochMarkerName = "renew-data-epoch"
)

// loadDataEpoch reads the epoch and keeps it at hand for the requests.
func loadDataEpoch(app core.App) (string, error) {
	epoch := ""
	if err := app.DB().NewQuery(`SELECT [[epoch]] FROM {{leafen_data_epoch}} WHERE [[id]] = 'current'`).Row(&epoch); err != nil {
		return "", err
	}
	app.Store().Set(dataEpochStoreKey, epoch)
	return epoch, nil
}

// newDataEpoch names a history the data hasn't been in.
func newDataEpoch() (string, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return hex.EncodeToString(random), nil
}

// renewDataEpoch gives the data the epoch named, a new one (newDataEpoch),
// after a restore or its undo, noting why (data_epoch_cause.go). A new
// server's first, given as the baseline is laid down before the migration that
// keeps causes, has none.
func renewDataEpoch(app core.App, now time.Time, epoch, cause string) error {
	noted := ""
	if cause != "" {
		noted = ", [[cause]] = {:cause}"
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_data_epoch}} SET [[epoch]] = {:epoch}, [[changed_at]] = {:now}` + noted + `
		WHERE [[id]] = 'current'`).Bind(dbx.Params{"epoch": epoch, "now": now.UnixMilli(), "cause": cause}).Execute(); err != nil {
		return err
	}
	switch cause {
	case dataEpochCauseRestore, dataEpochCauseUndo, dataEpochCauseReset:
		if err := forgetAppLocationsLet(app); err != nil {
			return err
		}
	}
	app.Store().Set(dataEpochStoreKey, epoch)
	return nil
}

// currentDataEpoch is the epoch the server is in, as read at its start.
func currentDataEpoch(app core.App) string {
	epoch, _ := app.Store().Get(dataEpochStoreKey).(string)
	return epoch
}

// restoreEpochMarker is that note: the backup the data came from, which the
// restore's line in the server audit log names, "" for a copy no backup
// made, and whether it took the replica it came from over, so it goes on as
// the server that wrote it. One a version before wrote reads as naming none.
type restoreEpochMarker struct {
	Backup    string `json:"backup"`
	TakesOver bool   `json:"takesOver,omitzero"`
	// Made is the moment the backup is of, "" where it doesn't say (data_moment.go).
	Made string `json:"made,omitempty"`
	// Epoch is the one the data takes, so that a start after one cut off in
	// taking it knows whether it did; "" in a note a version before wrote.
	Epoch string `json:"epoch,omitempty"`
}

// markRestoredDataRootForNewEpoch leaves the note that makes a restored
// data folder's first start take a new epoch.
func markRestoredDataRootForNewEpoch(dataRoot string, note restoreEpochMarker) (err error) {
	if note.Epoch, err = newDataEpoch(); err != nil {
		return err
	}
	work := restoreWorkDir(dataRoot)
	if err := os.MkdirAll(work, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(note)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(work, restoreEpochMarkerName), raw, 0o600)
}

// readRestoreEpochMarker is whether the data folder holds that note, and what
// it says. It stays until the data has its new history (takeRestoredHistory).
func readRestoreEpochMarker(dataDir string) (bool, restoreEpochMarker) {
	raw, err := os.ReadFile(filepath.Join(restoreWorkDir(dataDir), restoreEpochMarkerName))
	if err != nil {
		return false, restoreEpochMarker{}
	}
	marker := restoreEpochMarker{}
	// dropped read: an older note, or one that doesn't read, names no backup
	_ = json.Unmarshal(raw, &marker)
	return true, marker
}

// guardDataEpoch refuses a write, or a live connection, from a device that
// names another epoch than the server's: its copies are of another
// history. A read changes nothing, a POST's too (requestReads) — a sign-in
// from another history still opens an invite link, and a device that put
// off taking the new data still shows its pages to copy from, images too —
// so it goes through whatever epoch it names. A device that names none
// (older clients, other programs) is let through.
func guardDataEpoch(event *core.RequestEvent) error {
	request := event.Request
	if !strings.HasPrefix(request.URL.Path, apiRoot+"/") {
		return event.Next()
	}
	live := strings.HasPrefix(request.URL.Path, apiRoot+"/collaboration/")
	if !live && requestReads(request) {
		return event.Next()
	}
	named := request.Header.Get(dataEpochHeader)
	if live {
		named = request.URL.Query().Get(dataEpochQuery)
	}
	current := currentDataEpoch(event.App)
	if named == "" || current == "" || named == current {
		return event.Next()
	}
	return apiError(event, http.StatusConflict, errorCodeDataEpochChanged,
		"This server was restored from a backup; this device's copies are from before.")
}

func registerDataEpochGuard(event *core.ServeEvent) error {
	if _, err := loadDataEpoch(event.App); err != nil {
		return err
	}
	event.Router.BindFunc(guardDataEpoch)
	event.Router.GET(apiRoot+dataEpochChangePath, readDataEpochChange)
	return nil
}
