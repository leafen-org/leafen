package v3

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A report of a file goes to the server's administrators, its one reviewer,
// where the original's goes to Google: whoever opened the file — by its link
// with no sign-in too — picks what it is reported for and may write why, and
// the administrators read it in their console's reports, each with the file,
// the reason, the words, when it came and who sent it (no one, without a
// sign-in). Those reported from the spam of someone outside the organization
// (spam.go) come there too. One sent with no sign-in passes the server's
// limits for visitors as every request of theirs does (anonymous.go
// openRoutes), and what it may keep is bounded here besides: its words, how
// many reports of one file, and how many in all.
const (
	// reportWordsMost is the most a report's words may be, in letters.
	reportWordsMost = 1000
	// reportsOfFileMost is how many reports with no sign-in of one file are
	// kept, the newest; reportsAnonymousMost how many in all.
	reportsOfFileMost    = 50
	reportsAnonymousMost = 5000
	// reportsPage is how many reports a page of the console's list has.
	reportsPage = 100
)

// ReportsRoot is where the console reads the reports and lets one go.
const ReportsRoot = "/drive/admin/leafen/v1/reports"

// reportToAdmins answers a report of a file: {"reason": one of reportReasons,
// "words": at most reportWordsMost letters}.
func (api *API) reportToAdmins(response http.ResponseWriter, request *http.Request, person member) {
	reason, words, ok := reportRead(response, request)
	if !ok {
		return
	}
	id := request.PathValue("fileId")
	ctx := request.Context()
	err := inTransaction(ctx, api.store.DB(), func(tx querier) error {
		item, _, err := api.find(ctx, tx, person, id, "reader")
		if err != nil {
			return err
		}
		reporter := person.UserID
		if person.anonymous() {
			reporter = ""
		}
		return keepReport(ctx, tx, item, reporter, reason, words)
	})
	if !api.answerRefused(response, id, err) {
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// reportRead reads a report's reason and words, refusing one that has no
// reason of reportReasons or too many words.
func reportRead(response http.ResponseWriter, request *http.Request) (reason, words string, ok bool) {
	var wanted struct {
		Reason string `json:"reason"`
		Words  string `json:"words"`
	}
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return "", "", false
	}
	if !reportReasons[wanted.Reason] {
		writeInvalid(response, "A report needs its reason: spam, intimate, offensive, harmful or illegal.")
		return "", "", false
	}
	words = strings.TrimSpace(wanted.Words)
	if !utf8.ValidString(words) || utf8.RuneCountInString(words) > reportWordsMost {
		writeInvalid(response, "A report's words are at most "+strconv.Itoa(reportWordsMost)+" letters.")
		return "", "", false
	}
	return wanted.Reason, words, true
}

// keepReport keeps a report of an item for the administrators, from whom
// sent it, "" for no one signed in.
func keepReport(ctx context.Context, q querier, item *file, reporter, reason, words string) error {
	if _, err := q.ExecContext(ctx, `INSERT INTO spam_reports (id, file_id, title, owner_id, reporter_id, reason, reported_time, words)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, NewID(), item.ID, item.Name, item.Owner, reporter, reason, Now(), words); err != nil {
		return err
	}
	if reporter != "" {
		return nil
	}
	return keepFewAnonymousReports(ctx, q, item.ID)
}

// keepFewAnonymousReports lets the oldest reports with no sign-in go past
// how many are kept of the file and in all.
func keepFewAnonymousReports(ctx context.Context, q querier, fileID string) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM spam_reports WHERE reporter_id = '' AND file_id = ? AND id NOT IN
		(SELECT id FROM spam_reports WHERE reporter_id = '' AND file_id = ? ORDER BY reported_time DESC, id DESC LIMIT ?)`,
		fileID, fileID, reportsOfFileMost); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `DELETE FROM spam_reports WHERE reporter_id = '' AND id NOT IN
		(SELECT id FROM spam_reports WHERE reporter_id = '' ORDER BY reported_time DESC, id DESC LIMIT ?)`, reportsAnonymousMost)
	return err
}

// listReports answers the console's reports, the newest first, in pages: a
// page's pageToken is the time and ID of the last report it gave.
func (api *API) listReports(response http.ResponseWriter, request *http.Request, person member) {
	ctx, db := request.Context(), api.store.DB()
	beforeTime, beforeID := "9999", ""
	if token := request.URL.Query().Get("pageToken"); token != "" {
		at, id, found := strings.Cut(token, "|")
		if !found {
			writeInvalid(response, "Invalid value for pageToken.")
			return
		}
		beforeTime, beforeID = at, id
	}
	rows, err := db.QueryContext(ctx, `SELECT id, reported_time, file_id, title, COALESCE(owner_id, ''), reporter_id, reason, words FROM spam_reports
		WHERE reported_time < ? OR (reported_time = ? AND id < ?) ORDER BY reported_time DESC, id DESC LIMIT ?`,
		beforeTime, beforeTime, beforeID, reportsPage+1)
	if err != nil {
		writeBackendError(response)
		return
	}
	type report struct {
		ID, Time, File, Title, Owner, Reporter, Reason, Words string
	}
	var found []report
	for rows.Next() {
		var one report
		if err := rows.Scan(&one.ID, &one.Time, &one.File, &one.Title, &one.Owner, &one.Reporter, &one.Reason, &one.Words); err != nil {
			rows.Close()
			writeBackendError(response)
			return
		}
		found = append(found, one)
	}
	rows.Close()
	if rows.Err() != nil {
		writeBackendError(response)
		return
	}
	answer, reports := map[string]any{}, []map[string]any{}
	for index, one := range found {
		if index == reportsPage {
			answer["nextPageToken"] = found[index-1].Time + "|" + found[index-1].ID
			break
		}
		each := map[string]any{"reportId": one.ID, "createTime": one.Time, "fileId": one.File, "title": one.Title, "reason": one.Reason, "words": one.Words}
		if one.Owner != "" {
			each["owner"] = api.userByID(ctx, db, one.Owner, person)
		}
		if one.Reporter != "" {
			each["reporter"] = api.userByID(ctx, db, one.Reporter, person)
		}
		reports = append(reports, each)
	}
	answer["reports"] = reports
	writeJSON(response, http.StatusOK, answer)
}

// deleteReport lets a report go from the console's reports, looked into.
func (api *API) deleteReport(response http.ResponseWriter, request *http.Request, _ member) {
	gone, err := api.store.DB().ExecContext(request.Context(), `DELETE FROM spam_reports WHERE id = ?`, request.PathValue("id"))
	if err != nil {
		writeBackendError(response)
		return
	}
	if count, _ := gone.RowsAffected(); count == 0 {
		writeError(response, http.StatusNotFound, "notFound", "There is no such report.")
		return
	}
	response.WriteHeader(http.StatusNoContent)
}
