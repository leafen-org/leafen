package v3

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/servedfiles"
)

// How an organization's move from another drive (data_migration.go) stands:
// its lines, each with the import that last brought it, and the report an
// administrator takes away.

// migrationRow is a move as it is kept.
type migrationRow struct {
	id, name, source, by, created string
	people                        map[string]string
	settings                      migrationSettings
}

const migrationSelect = `SELECT id, name, source, people, settings, created_by, created_time FROM data_migrations`

func scanMigration(row scanner) (*migrationRow, error) {
	one, people, settings := migrationRow{}, "", ""
	if err := row.Scan(&one.id, &one.name, &one.source, &people, &settings, &one.by, &one.created); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(settings), &one.settings); err != nil {
		return nil, err
	}
	return &one, json.Unmarshal([]byte(people), &one.people)
}

// migrationNamed reads a move, answering for itself where there is none.
func (api *API) migrationNamed(response http.ResponseWriter, request *http.Request, id string) (*migrationRow, bool) {
	one, err := scanMigration(api.store.DB().QueryRowContext(request.Context(), migrationSelect+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "Data migration not found: "+id+".")
		return nil, false
	}
	if err != nil {
		writeBackendError(response)
		return nil, false
	}
	return one, true
}

// lastOfLine is the import that last brought a line l, in SQL: by the index over the moves' imports, which a query takes
// where it says it asks for those alone.
const lastOfLine = `(SELECT n.id FROM imports n WHERE n.migration_id = l.migration_id AND n.migration_id <> '' AND n.line = l.seq ORDER BY n.created_time DESC, n.id LIMIT 1)`

// migrationTotals is what a move comes to, by its lines' last imports.
func (api *API) migrationTotals(ctx context.Context, one *migrationRow) (map[string]any, error) {
	var lines, waiting, going, stopped, done, files, filesDone, bytes, bytesDone, imported, updated, unchanged, failed int64
	var sharedAtSource bool
	err := api.store.DB().QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(i.id IS NULL), 0), COALESCE(SUM(i.state IN ('receiving', 'waiting', 'running')), 0),
		COALESCE(SUM(i.state = 'stopped'), 0), COALESCE(SUM(i.state = 'done'), 0), COALESCE(SUM(i.files), 0), COALESCE(SUM(i.files_done), 0),
		COALESCE(SUM(i.bytes), 0), COALESCE(SUM(i.bytes_done), 0), COALESCE(SUM(i.imported), 0), COALESCE(SUM(i.updated), 0),
		COALESCE(SUM(i.unchanged), 0), COALESCE(SUM(i.failed), 0), COALESCE(MAX(i.had_shares), 0)
		FROM data_migration_lines l LEFT JOIN imports i ON i.id = `+lastOfLine+` WHERE l.migration_id = ?`, one.id).Scan(&lines, &waiting, &going, &stopped,
		&done, &files, &filesDone, &bytes, &bytesDone, &imported, &updated, &unchanged, &failed, &sharedAtSource)
	if err != nil {
		return nil, err
	}
	state := "notStarted"
	switch {
	case going > 0:
		state = "running"
	case lines > 0 && done == lines:
		state = "done"
	case waiting < lines:
		state = "partly"
	}
	return map[string]any{"kind": "drive#dataMigration", "id": one.id, "name": one.name, "source": one.source, "state": state, "createdTime": one.created,
		"createdBy": api.addressOf(ctx, one.by), "peopleKnown": len(one.people), "sharedAtSource": sharedAtSource,
		"lineCount": map[string]any{"all": lines, "notStarted": waiting, "running": going, "stopped": stopped, "done": done},
		"files":     files, "filesDone": filesDone, "bytes": bytes, "bytesDone": bytesDone,
		"imported": imported, "updated": updated, "unchanged": unchanged, "failed": failed}, nil
}

func (api *API) listMigrations(response http.ResponseWriter, request *http.Request, _ member) {
	ctx := request.Context()
	size, after, afterArgs, ok := newestPage(response, request, migrationsListed, "created_time", "id")
	if !ok {
		return
	}
	where := ""
	if after != "" {
		where = ` WHERE 1` + after
	}
	rows, err := api.store.DB().QueryContext(ctx, migrationSelect+where+` ORDER BY created_time DESC, id LIMIT ?`, append(afterArgs, size+1)...)
	if err != nil {
		writeBackendError(response)
		return
	}
	var all []*migrationRow
	for rows.Next() {
		one, err := scanMigration(rows)
		if err != nil {
			rows.Close()
			writeBackendError(response)
			return
		}
		all = append(all, one)
	}
	rows.Close()
	answer := map[string]any{"kind": "drive#dataMigrationList"}
	if len(all) > size {
		all = all[:size]
		answer["nextPageToken"] = newestToken(all[size-1].created, all[size-1].id)
	}
	list := []any{}
	for _, one := range all {
		totals, err := api.migrationTotals(ctx, one)
		if err != nil {
			writeBackendError(response)
			return
		}
		list = append(list, totals)
	}
	answer["migrations"] = list
	writeJSON(response, http.StatusOK, answer)
}

func (api *API) getMigration(response http.ResponseWriter, request *http.Request, _ member) {
	api.answerMigration(response, request, request.PathValue("migrationId"))
}

// answerMigration answers a move with its people and its lines.
func (api *API) answerMigration(response http.ResponseWriter, request *http.Request, id string) {
	one, ok := api.migrationNamed(response, request, id)
	if !ok {
		return
	}
	ctx := request.Context()
	resource, err := api.migrationTotals(ctx, one)
	var lines []any
	if err == nil {
		err = api.eachMigrationLine(ctx, id, func(line migrationLine, target string, last *importRow) error {
			said := map[string]any{"line": line.seq, "source": line.source, "target": target, "targetType": "user", "state": "notStarted"}
			if line.driveID != "" {
				said["targetType"] = "sharedDrive"
			}
			if last != nil {
				brought, err := api.importResource(ctx, last)
				if err != nil {
					return err
				}
				said["state"], said["import"] = last.state, brought
			}
			lines = append(lines, said)
			return nil
		})
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	resource["people"], resource["lines"], resource["settings"] = one.people, lines, one.settings
	if lines == nil {
		resource["lines"] = []any{}
	}
	writeJSON(response, http.StatusOK, resource)
}

// eachMigrationLine reads a move's lines in order, each with whom or what it
// goes to, as they are called now, and the import that last brought it.
func (api *API) eachMigrationLine(ctx context.Context, id string, each func(migrationLine, string, *importRow) error) error {
	db := api.store.DB()
	type held struct {
		line   migrationLine
		target string
		last   sql.NullString
	}
	rows, err := db.QueryContext(ctx, `SELECT l.seq, l.source, l.user_id, l.drive_id, COALESCE((SELECT d.name FROM drives d WHERE d.id = l.drive_id), ''), `+lastOfLine+`
		FROM data_migration_lines l WHERE l.migration_id = ? ORDER BY l.seq`, id)
	if err != nil {
		return err
	}
	var all []held
	for rows.Next() {
		var one held
		if err := rows.Scan(&one.line.seq, &one.line.source, &one.line.userID, &one.line.driveID, &one.target, &one.last); err != nil {
			rows.Close()
			return err
		}
		all = append(all, one)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, one := range all {
		if one.line.userID != "" {
			// One who hasn't opened the drive is known to the server alone.
			person, err := api.migrationPerson(ctx, one.line.userID)
			if notRefused(err) != nil {
				return err
			}
			if one.target = person.Email; one.target == "" {
				one.target = api.addressOf(ctx, one.line.userID)
			}
		}
		var last *importRow
		if one.last.Valid {
			if last, err = scanImport(db.QueryRowContext(ctx, importSelect+` WHERE i.id = ?`, one.last.String)); err != nil {
				return err
			}
		}
		if err := each(one.line, one.target, last); err != nil {
			return err
		}
	}
	return nil
}

// migrationReport answers how each line stands as a CSV file, then every
// file left out with why, for the administrator to keep.
func (api *API) migrationReport(response http.ResponseWriter, request *http.Request, _ member) {
	one, ok := api.migrationNamed(response, request, request.PathValue("migrationId"))
	if !ok {
		return
	}
	ctx := request.Context()
	response.Header().Set("Content-Type", "text/csv; charset=utf-8")
	response.Header().Set("Content-Disposition", servedfiles.Disposition("attachment", one.name+" "+Now()[:10]+".csv"))
	_, _ = response.Write([]byte{0xEF, 0xBB, 0xBF})
	sheet := csv.NewWriter(response)
	_ = sheet.Write([]string{"line", "source", "target", "state", "files", "bytes", "imported", "updated", "unchanged", "leftOut", "path", "reason", "detail", "count"})
	number := func(value int64) string { return strconv.FormatInt(value, 10) }
	_ = api.eachMigrationLine(ctx, one.id, func(line migrationLine, target string, last *importRow) error {
		head := []string{strconv.Itoa(line.seq), sheetText(line.source), sheetText(target)}
		if last == nil {
			return sheet.Write(append(head, "notStarted", "", "", "", "", "", "", "", "", "", ""))
		}
		if err := sheet.Write(append(head, last.state, number(last.files), number(last.bytes), number(last.imported), number(last.updated), number(last.unchanged),
			number(last.failed), "", last.reason, importReason(last.reason), "")); err != nil {
			return err
		}
		for after := int64(0); ; {
			left, err := api.failuresAfter(ctx, last.id, after, 1000)
			if err != nil || len(left) == 0 {
				return err
			}
			for _, each := range left {
				if err := sheet.Write(append(head, "", "", "", "", "", "", "", sheetText(each.Path), each.Reason, each.Message, number(each.Count))); err != nil {
					return err
				}
				after = each.Seq
			}
		}
	})
	sheet.Flush()
}

// sheetText is a text a spreadsheet opens as one, though it begins as a
// formula does.
func sheetText(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}
