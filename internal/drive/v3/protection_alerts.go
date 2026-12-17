package v3

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strconv"
	"time"
)

// The alert center's list: what the data protection rules raised alerts of
// (raise), and how far each is looked into.

// listAlerts answers the alert center's list, the newest first: those not
// closed, or of one status.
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
	rows, err := api.store.DB().QueryContext(ctx, `SELECT id, time, rule_id, rule, severity, event, file_id, title, owner, actor, status FROM protection_alerts
		WHERE id < ? AND (? = '' OR status = ?) ORDER BY id DESC LIMIT ?`, before, query.Get("status"), query.Get("status"), size+1)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer rows.Close()
	type alert struct {
		ID       int64  `json:"alertId,string"`
		Time     string `json:"createTime"`
		RuleID   string `json:"ruleId"`
		Rule     string `json:"ruleName"`
		Severity string `json:"severity"`
		Event    string `json:"event"`
		File     string `json:"fileId"`
		Title    string `json:"title"`
		Owner    string `json:"owner"`
		Actor    string `json:"actor"`
		Status   string `json:"status"`
	}
	answer, alerts := map[string]any{}, []alert{}
	for rows.Next() {
		var one alert
		if err := rows.Scan(&one.ID, &one.Time, &one.RuleID, &one.Rule, &one.Severity, &one.Event, &one.File, &one.Title, &one.Owner, &one.Actor, &one.Status); err != nil {
			writeBackendError(response)
			return
		}
		if len(alerts) == size {
			answer["nextPageToken"] = strconv.FormatInt(alerts[size-1].ID, 10)
			break
		}
		alerts = append(alerts, one)
	}
	if rows.Err() != nil {
		writeBackendError(response)
		return
	}
	answer["alerts"] = alerts
	writeJSON(response, http.StatusOK, answer)
}

// updateAlert says how far an alert is looked into.
func (api *API) updateAlert(response http.ResponseWriter, request *http.Request, _ member) {
	var wanted struct {
		Status string `json:"status"`
	}
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if !slices.Contains([]string{"NOT_STARTED", "IN_PROGRESS", "CLOSED"}, wanted.Status) {
		writeInvalid(response, "status is one of NOT_STARTED, IN_PROGRESS, CLOSED.")
		return
	}
	api.changeAlert(response, request, `UPDATE protection_alerts SET status = ? WHERE id = ?`, wanted.Status, request.PathValue("id"))
}

func (api *API) deleteAlert(response http.ResponseWriter, request *http.Request, _ member) {
	api.changeAlert(response, request, `DELETE FROM protection_alerts WHERE id = ?`, request.PathValue("id"))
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

// forgetAlerts lets go of the alerts as old as the log's lines that go.
func (api *API) forgetAlerts(ctx context.Context, now time.Time) error {
	before := now.AddDate(0, -6, 0).UTC().Format(timeLayout)
	return api.inWrites(ctx, func(size int) ([]string, error) {
		return idsOf(ctx, api.store.DB(), `SELECT id FROM protection_alerts WHERE time < ? ORDER BY time LIMIT ?`, before, size)
	}, func(tx *sql.Tx, ids string) error {
		return runOn(ctx, tx, ids, `DELETE FROM protection_alerts WHERE id IN (SELECT CAST(value AS INTEGER) FROM json_each(?))`)
	})
}
