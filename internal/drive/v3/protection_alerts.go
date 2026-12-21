package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The alert center's list: what the data protection rules raised alerts of
// (raise), and how far each is looked into. One deleted is marked so and out
// of the list, and can be brought back for thirty days, as Google's
// (alerts.undelete); then it is let go of.

// alertsKeptDeleted is how many days a deleted alert can be brought back.
const alertsKeptDeleted = 30

// deletedAlertsFrom is when the oldest alert that can still be brought back
// was deleted.
func deletedAlertsFrom(now time.Time) string {
	return now.AddDate(0, 0, -alertsKeptDeleted).UTC().Format(timeLayout)
}

// An alert is as the list answers it (contracts/drive-protection-wire.json).

const alertColumns = `id, time, rule_id, rule, severity, event, file_id, title, owner, actor, status, COALESCE(deleted_time, '')`

func (one *alert) scan(from interface{ Scan(...any) error }) error {
	err := from.Scan(&one.ID, &one.Time, &one.RuleID, &one.Rule, &one.Severity, &one.Event, &one.File, &one.Title, &one.Owner, &one.Actor, &one.Status, &one.DeletedTime)
	one.Deleted = one.DeletedTime != ""
	return err
}

// listAlerts answers the alert center's list, the newest first: every one,
// or those of one status; or, with deleted, those deleted that can still be
// brought back.
func (api *API) listAlerts(response http.ResponseWriter, request *http.Request, _ member) {
	ctx, query := request.Context(), request.URL.Query()
	before, size := int64(1)<<62, 100
	if token := query.Get("pageToken"); token != "" {
		at, err := strconv.ParseInt(token, 10, 64)
		if err != nil {
			writeInvalid(response, "Invalid value for pageToken.")
			return
		}
		before = at
	}
	held, values := `deleted_time IS NULL`, []any{before}
	if query.Get("deleted") == "true" {
		held, values = `deleted_time >= ?`, append(values, deletedAlertsFrom(time.Now()))
	}
	values = append(values, query.Get("status"), query.Get("status"), size+1)
	rows, err := api.store.DB().QueryContext(ctx, `SELECT `+alertColumns+` FROM protection_alerts
		WHERE id < ? AND `+held+` AND (? = '' OR status = ?) ORDER BY id DESC LIMIT ?`, values...)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer rows.Close()
	answer, alerts := alertListWire{}, []alert{}
	for rows.Next() {
		var one alert
		if err := one.scan(rows); err != nil {
			writeBackendError(response)
			return
		}
		if len(alerts) == size {
			answer.NextPageToken = alerts[size-1].ID
			break
		}
		alerts = append(alerts, one)
	}
	if rows.Err() != nil {
		writeBackendError(response)
		return
	}
	answer.Alerts = alerts
	writeJSON(response, http.StatusOK, answer)
}

// updateAlert says how far an alert is looked into.
func (api *API) updateAlert(response http.ResponseWriter, request *http.Request, _ member) {
	var wanted alertChangeWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if !slices.Contains([]string{"NOT_STARTED", "IN_PROGRESS", "CLOSED"}, wanted.Status) {
		writeInvalid(response, "status is one of NOT_STARTED, IN_PROGRESS, CLOSED.")
		return
	}
	api.changeAlert(response, request, `UPDATE protection_alerts SET status = ? WHERE id = ? AND deleted_time IS NULL`, wanted.Status, request.PathValue("id"))
}

// deleteAlert marks an alert for deletion.
func (api *API) deleteAlert(response http.ResponseWriter, request *http.Request, _ member) {
	api.changeAlert(response, request, `UPDATE protection_alerts SET deleted_time = ? WHERE id = ? AND deleted_time IS NULL`, Now(), request.PathValue("id"))
}

// undeleteAlert brings back an alert deleted within the last thirty days, as
// it was, and answers it.
func (api *API) undeleteAlert(response http.ResponseWriter, request *http.Request, _ member) {
	id, undelete := strings.CutSuffix(request.PathValue("id"), ":undelete")
	if !undelete {
		writeError(response, http.StatusNotFound, "notFound", "Not Found")
		return
	}
	var one alert
	err := one.scan(api.store.DB().ChangeRowContext(request.Context(), `UPDATE protection_alerts SET deleted_time = NULL
		WHERE id = ? AND deleted_time >= ? RETURNING `+alertColumns, id, deletedAlertsFrom(time.Now())))
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "There is no such alert.")
		return
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, one)
}

func (api *API) changeAlert(response http.ResponseWriter, request *http.Request, statement string, arguments ...any) {
	changed, err := api.store.DB().ExecContext(request.Context(), statement, arguments...)
	if err != nil {
		writeBackendError(response)
		return
	}
	if count, _ := changed.RowsAffected(); count == 0 {
		writeError(response, http.StatusNotFound, "notFound", "There is no such alert.")
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// forgetAlerts lets go of the alerts as old as the log's lines that go, and
// of those deleted that can't be brought back any more.
func (api *API) forgetAlerts(ctx context.Context, now time.Time) error {
	before := now.AddDate(0, -6, 0).UTC().Format(timeLayout)
	return api.inWrites(ctx, func(size int) ([]string, error) {
		return idsOf(ctx, api.store.DB(), `SELECT id FROM protection_alerts WHERE time < ? OR deleted_time < ? ORDER BY time LIMIT ?`, before, deletedAlertsFrom(now), size)
	}, func(tx *sql.Tx, ids string) error {
		return runOn(ctx, tx, ids, `DELETE FROM protection_alerts WHERE id IN (SELECT CAST(value AS INTEGER) FROM json_each(?))`)
	})
}
