package platform

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// The administrator's record of an app's calls outside: when, for whom, where
// to and what came of each. An app that looks at a hundred sites every minute
// makes 144,000 calls a day that all say the same, and a call that says
// something else is lost among them. So a read answered as the one before it
// is counted on its line, for an hour from the line's first: the line says
// when first and last, how often, all the bytes and the longest it took. What
// sends anything, what didn't get through and what is answered otherwise than
// the time before each begin a line of their own.
const (
	// relayRecordDays is how long the record of each call is kept.
	relayRecordDays = 30
	// relayLineLasts is how long after its first call a line takes more.
	relayLineLasts = time.Hour
	// relayLinesOpen is how many lines are known to take more; past it the others begin anew.
	relayLinesOpen = 10_000
)

// relayPlace is whose read went where. The name is as it was: a person renamed has a line by each.
type relayPlace struct{ app, user, name, method, host, path string }

// relayLine is the last line of a place's reads, as it was written.
type relayLine struct {
	row     int64
	began   time.Time
	status  int
	outcome string
}

// relayLines are the lines that take more. The server knows them only while it
// runs: started again, it begins each anew.
type relayLines struct {
	mu   sync.Mutex
	open map[relayPlace]relayLine
}

// last is a place's line, if this read is one more of it.
func (lines *relayLines) last(place relayPlace, record outbound.Record, now time.Time) (relayLine, bool) {
	lines.mu.Lock()
	defer lines.mu.Unlock()
	line, ok := lines.open[place]
	return line, ok && line.status == record.Status && line.outcome == record.Outcome && !now.Before(line.began) && now.Sub(line.began) < relayLineLasts
}

// begins keeps the line a place's reads are counted on from here; none, where what was written isn't one that takes more.
func (lines *relayLines) begins(place relayPlace, line *relayLine) {
	lines.mu.Lock()
	defer lines.mu.Unlock()
	if line == nil {
		delete(lines.open, place)
		return
	}
	if len(lines.open) >= relayLinesOpen {
		for each, held := range lines.open {
			if line.began.Sub(held.began) >= relayLineLasts {
				delete(lines.open, each)
			}
		}
	}
	if lines.open == nil || len(lines.open) >= relayLinesOpen {
		lines.open = map[relayPlace]relayLine{}
	}
	lines.open[place] = *line
}

// readAlone says a call only read, and got its answer: nothing of the
// organization's went with it, so one more of the same says nothing new.
func readAlone(record outbound.Record) bool {
	return record.RequestBytes == 0 && (record.Outcome == "ok" && slices.Contains([]string{http.MethodGet, http.MethodHead, http.MethodOptions}, record.Method) ||
		record.Outcome == "connected" && record.Method == "SOCKET" || outbound.LookedAtPort(record))
}

// recordRelay keeps what a call through the relay did, for the
// administrator, and lets the records past their days go.
func (service *Service) recordRelay(ctx context.Context, appID string, person account.Identity, record outbound.Record) {
	now := appNow().UTC()
	at, took := now.Format(time.RFC3339Nano), record.Took.Milliseconds()
	place := relayPlace{appID, person.UserID, person.Name, record.Method, record.Host, record.Path}
	alone := readAlone(record)
	line, more := service.relayed.last(place, record, now)
	if more = more && alone; more {
		// Written only where the line is still what it was: platform.db may have been put back from a backup since.
		counted, err := service.db.ExecContext(ctx, `UPDATE relay_calls SET times = times + 1, last_at = max(last_at, ?), response_bytes = response_bytes + ?,
			took_ms = max(took_ms, ?) WHERE rowid = ? AND app_id = ? AND user_id = ? AND user_name = ? AND method = ? AND host = ? AND path = ?
			AND status = ? AND outcome = ? AND at = ?`, at, record.ResponseBytes, took, line.row, appID, person.UserID, person.Name,
			record.Method, record.Host, record.Path, record.Status, record.Outcome, line.began.Format(time.RFC3339Nano))
		if more = err == nil; more {
			changed, _ := counted.RowsAffected()
			more = changed == 1
		}
	}
	if !more {
		written, err := service.db.ExecContext(ctx, `INSERT INTO relay_calls (app_id, user_id, user_name, method, host, path, status, outcome,
			request_bytes, response_bytes, took_ms, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, appID, person.UserID, person.Name, record.Method,
			record.Host, record.Path, record.Status, record.Outcome, record.RequestBytes, record.ResponseBytes, took, at)
		var begun *relayLine
		if err == nil && alone {
			if row, err := written.LastInsertId(); err == nil {
				begun = &relayLine{row, now, record.Status, record.Outcome}
			}
		}
		service.relayed.begins(place, begun)
	}
	_, _ = service.db.ExecContext(ctx, `DELETE FROM relay_calls WHERE rowid IN (SELECT rowid FROM relay_calls WHERE at < ? LIMIT 100)`,
		now.AddDate(0, 0, -relayRecordDays).Add(-relayLineLasts).Format(time.RFC3339Nano))
}

// relayCall is a line of an app's calls outside as the administrator sees it:
// one call, or a read gone more than once (Times), the last at LastAt. What it
// received is all of them together, and what it took the longest.
type relayCall struct {
	ID       int64  `json:"id"`
	At       string `json:"at"`
	LastAt   string `json:"lastAt,omitempty"`
	Times    int64  `json:"times"`
	Person   string `json:"userName,omitempty"`
	Method   string `json:"method"`
	Host     string `json:"host"`
	Path     string `json:"path"`
	Status   int    `json:"status,omitempty"`
	Outcome  string `json:"outcome"`
	Sent     int    `json:"sent"`
	Received int    `json:"received"`
	TookMS   int64  `json:"tookMs"`
}

// adminRelay reads an app's calls through the relay, newest first, 100 at a
// time: ?app=app:<slug>, and ?before=<id> for the ones before.
func (service *Service) adminRelay(response http.ResponseWriter, request *http.Request) {
	if _, ok := service.administrator(response, request); !ok {
		return
	}
	query := request.URL.Query()
	slug, _ := appSlug(query.Get("app"))
	appID := ""
	if held, found := service.app(slug); found {
		appID = held.manifest.ID
	} else if gone, found, err := service.removedApp(request.Context(), slug); err == nil && found {
		appID = gone.AppID
	} else {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	}
	before := int64(1) << 62
	if from := query.Get("before"); from != "" {
		if _, err := fmt.Sscan(from, &before); err != nil || before <= 0 {
			refuse(response, http.StatusBadRequest, "before_invalid", "before is the next of the window before.")
			return
		}
	}
	rows, err := service.db.QueryContext(request.Context(), `SELECT rowid, at, last_at, times, user_name, method, host, path, status, outcome,
		request_bytes, response_bytes, took_ms FROM relay_calls WHERE app_id = ? AND rowid < ? ORDER BY rowid DESC LIMIT 101`, appID, before)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "relay_unread", "The record of calls out couldn't be read.")
		return
	}
	defer rows.Close()
	calls := []relayCall{}
	for rows.Next() {
		call := relayCall{}
		if err := rows.Scan(&call.ID, &call.At, &call.LastAt, &call.Times, &call.Person, &call.Method, &call.Host, &call.Path, &call.Status, &call.Outcome,
			&call.Sent, &call.Received, &call.TookMS); err != nil {
			refuse(response, http.StatusInternalServerError, "relay_unread", "The record of calls out couldn't be read.")
			return
		}
		calls = append(calls, call)
	}
	body := map[string]any{"calls": calls, "keepsDays": relayRecordDays}
	if len(calls) > 100 {
		body["calls"], body["next"] = calls[:100], calls[99].ID
	}
	answer(response, body)
}
