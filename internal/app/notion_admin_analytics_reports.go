package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The Admin API's analytics reports: a workspace's people and what each did
// (user_activity), and its pages and how each was seen (content_pages), over
// a range of days, as a file. A report is asked for, made behind the answer
// by the job runner, looked at until it is done and then downloaded
// (notion_admin_api_analytics_reports.go), as Notion's Admin API gives them
// (its published reference, read 2026-12-30, version 2026-06-01).
//
// A report says what Settings › Analytics says for the same days, to the same
// people: it is read as the account its token was made by, which has to see
// the workspace's analytics there (workspaceAnalyticsWhole), and it names the
// pages that account may read alone.

const (
	notionAdminAnalyticsReportJobKind = "notion-admin-analytics-report"

	notionAdminAnalyticsUserActivity = "user_activity"
	notionAdminAnalyticsContentPages = "content_pages"

	// A report's file is kept this long after it was made.
	notionAdminAnalyticsReportKept = 30 * 24 * time.Hour
	// notionAdminAnalyticsReportPrefix begins the file's name in the folder
	// the workspaces' exports are in, which no backup copies.
	notionAdminAnalyticsReportPrefix = "analytics-report-"
	notionAdminAnalyticsFailed       = "report_generation_failed"
)

// notionAdminAnalyticsReport is a report's job: what was asked, and once made
// what its file holds.
type notionAdminAnalyticsReport struct {
	OrganizationID string `json:"organizationId"`
	// ReaderID is the account it is read as.
	ReaderID     string   `json:"readerId"`
	Type         string   `json:"type"`
	StartDate    string   `json:"startDate"`
	EndDate      string   `json:"endDate"`
	TimeZone     string   `json:"timeZone"`
	FileFormat   string   `json:"fileFormat"`
	TeamspaceIDs []string `json:"teamspaceIds,omitempty"`
	PageIDs      []string `json:"pageIds,omitempty"`

	Started   int64 `json:"started,omitzero"`
	Completed int64 `json:"completed,omitzero"`
	DataAsOf  int64 `json:"dataAsOf,omitzero"`
	Rows      int   `json:"rows,omitzero"`
	FileBytes int64 `json:"fileBytes,omitzero"`
}

func readNotionAdminAnalyticsReport(job storedJob) (notionAdminAnalyticsReport, error) {
	report := notionAdminAnalyticsReport{}
	return report, json.Unmarshal([]byte(job.PayloadJSON), &report)
}

// notionAdminAnalyticsReportPath is where a report's file is.
func notionAdminAnalyticsReportPath(app core.App, reportID, format string) string {
	return filepath.Join(app.DataDir(), workspaceExportDirectory, notionAdminAnalyticsReportPrefix+reportID+"."+format)
}

// expiry is when a made report's file goes, 0 before it is made.
func (report notionAdminAnalyticsReport) expiry() int64 {
	if report.Completed == 0 {
		return 0
	}
	return report.Completed + notionAdminAnalyticsReportKept.Milliseconds()
}

// notionAdminAnalyticsReportStatus is a report's status as the Admin API names
// it. One whose file is past its time or gone, as after a restore, is expired.
func notionAdminAnalyticsReportStatus(app core.App, job storedJob, report notionAdminAnalyticsReport, now time.Time) string {
	switch {
	case job.Status == durableJobStatusQueued && report.Started == 0:
		return "queued"
	case job.Status == durableJobStatusQueued:
		return "running"
	case job.Status != durableJobStatusCompleted:
		return "failed"
	case now.UnixMilli() >= report.expiry():
		return "expired"
	}
	if _, err := os.Stat(notionAdminAnalyticsReportPath(app, job.ID, report.FileFormat)); err != nil {
		return "expired"
	}
	return "completed"
}

// workspaceAnalyticsWhole is whether someone sees every tab of a workspace's
// analytics: its owner, and a member the organization made an analytics admin.
func workspaceAnalyticsWhole(authorization workspaceAuthorization) bool {
	return authorization.Role == workspaceRoleOwner || authorization.Organization.allows(permissionOrganizationAnalytics)
}

// notionAdminAnalyticsWindow is a report's days on its time zone's clock. A
// range that ends today has no end: a viewer ahead of that clock can be on a
// day after it, which the analytics screen counts too.
type notionAdminAnalyticsWindow struct {
	workspaceAnalyticsWindow
	EndDay  string
	EndTime int64
}

const (
	notionAdminAnalyticsNoEndDay  = "9999-12-31"
	notionAdminAnalyticsNoEndTime = int64(1) << 62
)

func (report notionAdminAnalyticsReport) window(now time.Time) (notionAdminAnalyticsWindow, error) {
	location, err := time.LoadLocation(report.TimeZone)
	if err != nil {
		return notionAdminAnalyticsWindow{}, err
	}
	from, err := time.ParseInLocation(time.DateOnly, report.StartDate, location)
	if err != nil {
		return notionAdminAnalyticsWindow{}, err
	}
	last, err := time.ParseInLocation(time.DateOnly, report.EndDate, location)
	if err != nil {
		return notionAdminAnalyticsWindow{}, err
	}
	window := notionAdminAnalyticsWindow{
		workspaceAnalyticsWindow: workspaceAnalyticsWindow{
			FromDay: report.StartDate, ToDay: report.EndDate, FromTime: from, Offsets: workspaceAnalyticsOffsets(from, now.In(location)),
		},
		EndDay: notionAdminAnalyticsNoEndDay, EndTime: notionAdminAnalyticsNoEndTime,
	}
	if report.EndDate < now.In(location).Format(time.DateOnly) {
		window.EndDay, window.EndTime = report.EndDate, last.AddDate(0, 0, 1).UnixMilli()
	}
	return window, nil
}

// params are what the report's queries are bound to.
func (window notionAdminAnalyticsWindow) params(workspaceID string) dbx.Params {
	return dbx.Params{
		"workspaceId": workspaceID, "fromDay": window.FromDay, "endDay": window.EndDay,
		"fromTime": window.FromTime.UnixMilli(), "endTime": window.EndTime,
	}
}

// notionAdminAnalyticsDaysSQL holds a table of days to the window, and
// notionAdminAnalyticsEditsSQL the page versions that are someone's edit
// (workspaceAnalyticsEditSQL).
const notionAdminAnalyticsDaysSQL = `[[day]] >= {:fromDay} AND [[day]] <= {:endDay}`

func notionAdminAnalyticsEditsSQL() string {
	return workspaceAnalyticsEditSQL("fromTime") + ` AND [[created_at]] < {:endTime}`
}
