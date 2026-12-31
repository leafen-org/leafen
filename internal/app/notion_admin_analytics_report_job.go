package app

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
)

// applyNotionAdminAnalyticsReport makes a report's file and ends its job. It
// is written beside its name and takes it whole, so one a stop cut is made
// again from its start.
func (r *durableJobRunner) applyNotionAdminAnalyticsReport(ctx context.Context, job storedJob) error {
	report, err := readNotionAdminAnalyticsReport(job)
	if err != nil {
		return err
	}
	// The account has to see the workspace's analytics as the report is made.
	if _, err := notionAdminAnalyticsReader(r.app, report.OrganizationID, report.ReaderID, job.WorkspaceID); err != nil {
		if storageFailure(err) {
			return err
		}
		return r.fail(job.ID, newDiagnosticReference(), notionAdminAnalyticsFailed)
	}
	now := r.clock.now()
	if report.Started == 0 {
		report.Started = now.UnixMilli()
		if err := saveNotionAdminAnalyticsReport(r.app, job.ID, report, durableJobStatusQueued, now); err != nil {
			return err
		}
	}
	report.DataAsOf = now.UnixMilli()
	if report.Rows, report.FileBytes, err = writeNotionAdminAnalyticsReportFile(ctx, r.app, job, report, now); err != nil {
		return err
	}
	done := r.clock.now()
	report.Completed = done.UnixMilli()
	return saveNotionAdminAnalyticsReport(r.app, job.ID, report, durableJobStatusCompleted, done)
}

func saveNotionAdminAnalyticsReport(app core.App, jobID string, report notionAdminAnalyticsReport, status string, now time.Time) error {
	encoded, err := json.Marshal(report)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_jobs}} SET [[payload_json]] = {:payload}, [[status]] = {:status}, [[updated]] = {:now},
			[[processed_items]] = {:rows}, [[total_items]] = {:rows} WHERE [[id]] = {:id} AND [[status]] = 'queued'`).
		Bind(dbx.Params{"payload": string(encoded), "status": status, "now": now.UnixMilli(), "rows": report.Rows, "id": jobID}).Execute()
	return err
}

func writeNotionAdminAnalyticsReportFile(
	ctx context.Context, app core.App, job storedJob, report notionAdminAnalyticsReport, now time.Time,
) (rows int, size int64, err error) {
	window, err := report.window(now)
	if err != nil {
		return 0, 0, err
	}
	path := notionAdminAnalyticsReportPath(app, job.ID, report.FileFormat)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return 0, 0, err
	}
	partial := path + ".part"
	file, err := os.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, 0, err
	}
	defer os.Remove(partial)
	defer file.Close()
	output := bufio.NewWriter(file)
	columns, read := notionAdminAnalyticsUserColumns, writeNotionAdminUserActivity
	if report.Type == notionAdminAnalyticsContentPages {
		columns, read = notionAdminAnalyticsPageColumns, writeNotionAdminContentPages
	}
	write, flush := notionAdminAnalyticsJSONLines(output, columns), func() error { return nil }
	if report.FileFormat == "csv" {
		write, flush, err = notionAdminAnalyticsCSV(output, columns)
	}
	if err == nil {
		err = read(ctx, app, job.WorkspaceID, report, window, func(row []any) error {
			rows++
			return write(row)
		})
	}
	if err = errors.Join(err, flush(), output.Flush()); err != nil {
		return 0, 0, err
	}
	stat, err := file.Stat()
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		return 0, 0, err
	}
	return rows, stat.Size(), os.Rename(partial, path)
}

// notionAdminAnalyticsCSV writes rows as CSV under their columns' names: a
// list as a JSON array, an empty value an empty cell, and a text a
// spreadsheet would run as a formula kept a text (csvText).
func notionAdminAnalyticsCSV(output *bufio.Writer, columns []string) (func([]any) error, func() error, error) {
	table := csv.NewWriter(output)
	write := func(row []any) error {
		cells := make([]string, len(row))
		for index, value := range row {
			switch value := value.(type) {
			case string:
				cells[index] = csvText(value)
			case int:
				cells[index] = strconv.Itoa(value)
			default:
				encoded, err := json.Marshal(value)
				if err != nil {
					return err
				}
				cells[index] = string(encoded)
			}
		}
		return table.Write(cells)
	}
	return write, func() error { table.Flush(); return table.Error() }, table.Write(columns)
}

// notionAdminAnalyticsJSONLines writes each row as a JSON object on a line of
// its own, its columns in order and an empty text null.
func notionAdminAnalyticsJSONLines(output *bufio.Writer, columns []string) func([]any) error {
	return func(row []any) error {
		fields := make([]string, len(row))
		for index, value := range row {
			if value == "" {
				value = nil
			}
			encoded, err := mcpFetchJSON(value)
			if err != nil {
				return err
			}
			fields[index] = strconv.Quote(columns[index]) + ":" + strings.TrimSpace(encoded)
		}
		_, err := fmt.Fprintf(output, "{%s}\n", strings.Join(fields, ","))
		return err
	}
}

// notionAdminAnalyticsReportScan is when the reports' files are next looked at.
type notionAdminAnalyticsReportScan struct{ nextAt time.Time }

// scanNotionAdminAnalyticsReports removes, once an hour, the files of reports
// past their time or gone with their workspace.
func (r *durableJobRunner) scanNotionAdminAnalyticsReports(now time.Time, scan *notionAdminAnalyticsReportScan) {
	if now.Before(scan.nextAt) {
		return
	}
	scan.nextAt = now.Add(time.Hour)
	files, err := filepath.Glob(filepath.Join(r.app.DataDir(), workspaceExportDirectory, notionAdminAnalyticsReportPrefix+"*"))
	if err != nil {
		return
	}
	for _, path := range files {
		id, _, _ := strings.Cut(strings.TrimPrefix(filepath.Base(path), notionAdminAnalyticsReportPrefix), ".")
		if uuid.Validate(id) != nil {
			continue
		}
		job, err := loadStoredJob(r.app, id, "")
		if storageFailure(err) {
			return
		}
		report, broken := readNotionAdminAnalyticsReport(job)
		if err == nil && broken == nil && (job.Status == durableJobStatusQueued || job.Status == durableJobStatusCompleted && now.UnixMilli() < report.expiry()) {
			continue
		}
		if err := os.Remove(path); err != nil {
			r.app.Logger().Warn("an analytics report's file wasn't removed", "report", id, "error", err)
		}
	}
}
