package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

const (
	errorCodeHealthNotReady          = "LEAFEN_HEALTH_NOT_READY"
	healthDatabaseProbeFailureCode   = "LEAFEN_HEALTH_DATABASE_PROBE_FAILED"
	healthDatabaseProbeOperation     = "health.readiness"
	healthDatabaseProbeStage         = "database.probe"
	healthDatabaseProbeIdentityBytes = 24
	// healthDatabaseProbeWait is how long the probe's write waits for the
	// write lock, well within the few seconds a device gives the answer.
	healthDatabaseProbeWait = 2 * time.Second
)

var errHealthDatabaseProbeReceipt = errors.New("health database probe receipt invalid")
var errHealthDatabaseProbeAuthority = errors.New("health database probe authority unavailable")

func registerHealthRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/health", handleHealthReadiness)
}

// isHealthCheck says whether a request is the health check's.
func isHealthCheck(request *http.Request) bool {
	return (request.Method == http.MethodGet || request.Method == http.MethodHead) && request.URL.Path == apiRoot+"/health"
}

// handleHealthReadiness answers whether the server can write its data. A
// store only busy — another program, a backup or a long write holding the
// write lock past the probe's wait — can, and is said as a wait by the busy
// store's rule (runner_turn_wait.go): answered as not ready, a device asking
// took the server for away while a backup ran. A store that refuses writes
// — read-only, full, not there — is not ready.
//
// The desktop app also opens this answer in a page never shown, for a page of
// the server's address with nothing of its own in it, where a script of the
// app's ends a sign-in (desktop/window_tab_signs_out.go): a sandboxing
// Content-Security-Policy or a Content-Disposition here would stop that.
//
// In a container it says how the memory stands too (memoryState): near its
// limit the server is up and answers so, while people's requests wait a
// moment (memory_pressure.go).
func handleHealthReadiness(event *core.RequestEvent) error {
	if err := runHealthDatabaseProbe(event.Request.Context(), event.App); err != nil &&
		!logRunnerTurnWait(event.App, healthDatabaseProbeOperation, err) {
		return apiErrorWithCause(
			event,
			http.StatusServiceUnavailable,
			errorCodeHealthNotReady,
			"The Leafen server isn't ready yet.",
			healthDatabaseProbeOperation,
			healthDatabaseProbeStage,
			healthDatabaseProbeFailureCode,
			err,
		)
	}
	body := map[string]any{
		"status":        "ok",
		"generation":    2,
		"database":      "data.db",
		"collaboration": "ygo",
		// Which history the data is in, so a device can tell a restored
		// server from the one it knew (data_epoch.go).
		"dataEpoch": currentDataEpoch(event.App),
		// Which server this is (server_mark.go).
		"server": currentServerMark(event.App),
	}
	if goesOn := currentDataGoesOn(event.App); goesOn != nil {
		body["dataGoesOnFrom"] = goesOn.From
	}
	if memory := memoryState(); memory != "" {
		body["memory"] = memory
	}
	return event.JSON(http.StatusOK, body)
}

func runHealthDatabaseProbe(ctx context.Context, app core.App) error {
	database, ok := app.NonconcurrentDB().(*dbx.DB)
	if !ok {
		return errHealthDatabaseProbeAuthority
	}
	probeID := "health_" + security.RandomString(healthDatabaseProbeIdentityBytes)
	box := healthProbeTimeBox{Context: ctx, end: time.Now().Add(healthDatabaseProbeWait)}
	return database.TransactionalContext(box, nil, func(tx *dbx.Tx) error {
		var existing int
		if err := tx.NewQuery(`
			SELECT COUNT(*) FROM {{leafen_health_write_probes}} WHERE [[id]] = {:id}
		`).WithContext(ctx).Bind(dbx.Params{"id": probeID}).Row(&existing); err != nil {
			return err
		}
		if existing != 0 {
			return errHealthDatabaseProbeReceipt
		}

		inserted, err := tx.Insert(healthWriteProbesTable, dbx.Params{
			"id": probeID, "created_at": time.Now().UTC().UnixMilli(),
		}).WithContext(ctx).Execute()
		if err != nil {
			return err
		}
		insertedCount, err := inserted.RowsAffected()
		if err != nil || insertedCount != 1 {
			return errHealthDatabaseProbeReceipt
		}

		deleted, err := tx.NewQuery(`
			DELETE FROM {{leafen_health_write_probes}} WHERE [[id]] = {:id}
		`).WithContext(ctx).Bind(dbx.Params{"id": probeID}).Execute()
		if err != nil {
			return err
		}
		deletedCount, err := deleted.RowsAffected()
		if err != nil || deletedCount != 1 {
			return errHealthDatabaseProbeReceipt
		}
		return nil
	})
}

// healthProbeTimeBox gives the probe's write its own wait for the write lock:
// the write gate waits until a context's deadline (sqlite_write_gate.go), and
// this one ends the wait there without calling the write off then, so a store
// still held answers busy — a context ended mid-wait answers only that it
// ended. The request's own end still calls the probe off.
type healthProbeTimeBox struct {
	context.Context
	end time.Time
}

func (box healthProbeTimeBox) Deadline() (time.Time, bool) {
	if deadline, ok := box.Context.Deadline(); ok && deadline.Before(box.end) {
		return deadline, true
	}
	return box.end, true
}
