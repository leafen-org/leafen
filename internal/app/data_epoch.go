package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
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
	// Whether the data was ever put into another history than its first.
	dataEpochRenewedStoreKey = "leafenDataEpochRenewed"
	dataEpochHeader          = "X-Leafen-Data-Epoch"
	dataEpochQuery           = "epoch"
	// A restore made by the command line leaves this in the new data
	// folder, as the server isn't running to change the epoch itself.
	restoreEpochMarkerName = "renew-data-epoch"
)

// loadDataEpoch reads the epoch and keeps it at hand for the requests.
func loadDataEpoch(app core.App) (string, error) {
	epoch, cause := "", ""
	if err := app.DB().NewQuery(`SELECT [[epoch]], [[cause]] FROM {{leafen_data_epoch}} WHERE [[id]] = 'current'`).Row(&epoch, &cause); err != nil {
		return "", err
	}
	app.Store().Set(dataEpochStoreKey, epoch)
	app.Store().Set(dataEpochRenewedStoreKey, cause != "")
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
	app.Store().Set(dataEpochRenewedStoreKey, cause != "")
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
// so it goes through whatever epoch it names. Its answer then names the
// server's, and the device keeps its copies rather than show the answer in
// their place (web/src/lib/readsKeptHere.ts). Another program that names none
// is let through. One of Leafen's own screens isn't, once the data was put
// into another history: it doesn't know which its copies are of
// (screenNamesNoEpoch).
func guardDataEpoch(event *core.RequestEvent) error {
	request := event.Request
	if !strings.HasPrefix(request.URL.Path, apiRoot+"/") {
		return event.Next()
	}
	live := strings.HasPrefix(request.URL.Path, apiRoot+"/collaboration/")
	named := request.Header.Get(dataEpochHeader)
	if live {
		named = request.URL.Query().Get(dataEpochQuery)
	}
	current := currentDataEpoch(event.App)
	if !live && requestReads(request) {
		if named != "" && current != "" && named != current {
			nameDataEpoch(event, current, named)
		}
		return event.Next()
	}
	renewed, _ := event.App.Store().Get(dataEpochRenewedStoreKey).(bool)
	unnamed := named == "" && !(renewed && screenNamesNoEpoch(request, live))
	if unnamed || current == "" || named == current {
		return event.Next()
	}
	nameDataEpoch(event, current, named)
	return apiError(event, http.StatusConflict, errorCodeDataEpochChanged,
		"This server was restored from a backup; this device's copies are from before.")
}

// screenNamesNoEpoch is whether a change to a page that names no epoch comes
// from a window of Leafen's own, which sends what this device kept unsent, for
// its other windows too. One opened on the server's settings alone had never
// read which history the copies here are of, and sent, unnamed, what another
// window was asking its person about: lines without the words before them went
// into the data of a server that had taken over (2026-12-30). A window asks for
// its sign-in to be renewed with each request (shared-web signedInRequests.ts),
// and a browser names the page a live connection comes from; a program with a
// key, an agent and an app do neither at these addresses.
func screenNamesNoEpoch(request *http.Request, live bool) bool {
	if live {
		origin := request.Header.Get("Origin")
		from, err := url.Parse(origin)
		return origin != "" && (isPackagedClientOrigin(origin) || err == nil && strings.EqualFold(from.Host, request.Host))
	}
	pages := apiRoot + "/pages"
	return request.Header.Get("X-Leafen-Session-Renew") != "" && (request.URL.Path == pages || strings.HasPrefix(request.URL.Path, pages+"/"))
}

func registerDataEpochGuard(event *core.ServeEvent) error {
	epoch, err := loadDataEpoch(event.App)
	if err != nil {
		return err
	}
	loadDataGoesOn(event.App, epoch)
	event.Router.BindFunc(guardDataEpoch)
	event.Router.GET(apiRoot+dataEpochChangePath, readDataEpochChange)
	return nil
}
