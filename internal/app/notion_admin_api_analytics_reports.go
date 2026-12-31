package app

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// GET /admin/v1/analytics/reports lists a workspace's analytics reports,
// POST …/analytics/{user_activity,content_pages}/reports asks for one and GET
// …/reports/{id} looks at it (notion_admin_analytics_reports.go). A report is
// read as the account its token was made by and names what that account may
// read, its own private pages too: tokens of that account alone, with the
// report's scope, see it, not those of whoever the organization passed to
// since. Notion's reports of AI usage and skills have nothing here to count.

const (
	notionAdminAPIAnalyticsPath = notionAdminAPIRoot + "/analytics"

	notionAdminAnalyticsReportObject   = "analytics_report"
	notionAdminAnalyticsReportVersion  = 1
	notionAdminAnalyticsReportMaxBody  = 64 << 10
	notionAdminAnalyticsReportMaxDays  = 365
	notionAdminAnalyticsReportMaxIDs   = 100
	notionAdminAnalyticsReportMaxZone  = 100
	notionAdminAnalyticsLinkLifetime   = time.Hour
	notionAdminAnalyticsReportTimeForm = "2006-01-02T15:04:05.000Z"
)

// notionAdminAnalyticsCapabilities are the reports there are and the scope
// each takes.
var notionAdminAnalyticsCapabilities = map[string]string{
	notionAdminAnalyticsUserActivity: notionAdminCapabilityUserAnalyticsRead,
	notionAdminAnalyticsContentPages: notionAdminCapabilityContentAnalyticsRead,
}

var notionAdminAnalyticsDownloadKind = notionAdminDownloadKind{
	prefix: "hnaard1", domain: "leafen:notion-admin-analytics-report-download:v1",
}

// notionAdminToolError is an analytics request's refusal: beside the Admin
// API's code it says which of the reports' own it is, in additional_data.
type notionAdminToolError struct {
	status       int
	code         string
	tool, reason string
}

func (refused *notionAdminToolError) Error() string { return refused.tool + ": " + refused.reason }

func (refused *notionAdminToolError) additionalData() map[string]any {
	return map[string]any{"tool_error_code": refused.tool, "tool_error_retryable": refused.status == http.StatusTooManyRequests}
}

var (
	errNotionAdminAnalyticsDenied = &notionAdminToolError{http.StatusForbidden, notionAdminErrorForbidden, "analytics_report_access_denied",
		"The account this token was made by can't see this workspace's analytics: only its owners and the organization's analytics viewers can."}
	errNotionAdminAnalyticsNotFound = &notionAdminToolError{http.StatusNotFound, notionAdminErrorNotFound, "analytics_report_not_found",
		"The workspace has no analytics report with this ID."}
	errNotionAdminAnalyticsNoWorkspace = &notionAdminToolError{http.StatusNotFound, notionAdminErrorNotFound, "object_not_found",
		"The organization has no workspace with this ID that the token reaches."}
	errNotionAdminAnalyticsKeyReused = &notionAdminToolError{http.StatusConflict, notionAdminErrorConflict, "analytics_report_idempotency_key_reused",
		"This Idempotency-Key was sent with another body in the last 24 hours: send that body again for its report, or a new key for another."}
	errNotionAdminAnalyticsLimit = &notionAdminToolError{http.StatusTooManyRequests, notionAdminErrorRateLimited, "analytics_report_limit_reached",
		"The organization has as many unfinished reports as it takes: ask again once one is done."}
)

func notionAdminAnalyticsInvalid(reason string) error {
	return &notionAdminToolError{http.StatusBadRequest, notionAdminErrorValidation, "invalid_input", reason}
}

// notionAdminAnalyticsRoute reads …/analytics/reports (no type),
// …/analytics/{type}/reports, …/reports/{id} and …/reports/{id}/download.
func notionAdminAnalyticsRoute(path string) (reportType, reportID string, download, ok bool) {
	value, found := strings.CutPrefix(path, notionAdminAPIAnalyticsPath+"/")
	parts := strings.Split(value, "/")
	switch {
	case !found:
	case value == "reports":
		return "", "", false, true
	case notionAdminAnalyticsCapabilities[parts[0]] == "" || len(parts) < 2 || parts[1] != "reports":
	case len(parts) == 2:
		return parts[0], "", false, true
	case parts[2] != "" && (len(parts) == 3 || len(parts) == 4 && parts[3] == "download"):
		return parts[0], parts[2], len(parts) == 4, true
	}
	return "", "", false, false
}

// serveNotionAdminAnalytics answers an analytics request; false for a method
// the address doesn't take.
func serveNotionAdminAnalytics(event *core.RequestEvent, jobs *durableJobRunner, reportType, reportID string, download bool) (bool, error) {
	create := reportType != "" && reportID == ""
	if event.Request.Method != http.MethodGet && !(create && event.Request.Method == http.MethodPost) || create && event.Request.Method == http.MethodGet {
		return false, nil
	}
	event.Response.Header().Set("Cache-Control", "private, no-store")
	if download {
		return true, serveNotionAdminAnalyticsDownload(event, reportType, reportID)
	}
	secret := bearerToken(event.Request)
	release := acquireNotionAdminTokenLifecycleLock(notionAdminTokenHash(secret))
	defer release()
	identity, authorized := authorizeNotionAdminAnalytics(event, secret, reportType)
	if !authorized {
		return true, nil
	}
	var answer any
	var err error
	status := http.StatusOK
	switch {
	case create:
		answer, err = createNotionAdminAnalyticsReport(event, jobs, secret, identity, reportType)
		status = http.StatusAccepted
	case reportID != "":
		answer, err = readNotionAdminAnalyticsReportOf(event, secret, identity, reportType, reportID)
	default:
		answer, err = listNotionAdminAnalyticsReports(event, identity)
	}
	if err != nil {
		return true, notionAdminAnalyticsError(event, err)
	}
	return true, event.JSON(status, answer)
}

// authorizeNotionAdminAnalytics authenticates a token for a report's scope,
// or for the list ("") any one of the reports'.
func authorizeNotionAdminAnalytics(event *core.RequestEvent, secret, reportType string) (notionAdminIdentity, bool) {
	if reportType != "" {
		return authorizeNotionAdminPublicAPI(event, secret, notionAdminAnalyticsCapabilities[reportType])
	}
	if identity, failure := resolveNotionAdminAPIAuthorization(event, secret, notionAdminCapabilityContentAnalyticsRead); failure == nil {
		return identity, true
	}
	return authorizeNotionAdminPublicAPI(event, secret, notionAdminCapabilityUserAnalyticsRead)
}

func notionAdminAnalyticsError(event *core.RequestEvent, err error) error {
	refused := &notionAdminToolError{}
	switch {
	case errors.As(err, &refused):
		return notionAdminPublicAPIError(event, refused.status, refused.code, refused.reason, err)
	case errors.Is(err, errNotionAdminTokenUnauthorized) && !storageFailure(err):
		return notionAdminPublicAPIError(event, http.StatusUnauthorized, notionAdminErrorUnauthorized, notionAdminUnauthorizedMessage, err)
	}
	return notionAdminPublicAPIError(event, http.StatusInternalServerError, notionAdminErrorInternal, notionAdminInternalErrorMessage, err)
}

// notionAdminAnalyticsReader authorizes the account a report is read as: it
// has to see the workspace's analytics whole on their screen.
func notionAdminAnalyticsReader(app core.App, organizationID, readerID, workspaceID string) (workspaceAuthorization, error) {
	authorization, err := authorizeWorkspace(app, readerID, workspaceID, permissionWorkspaceRead)
	switch {
	case isPermissionDenied(err):
		return workspaceAuthorization{}, errNotionAdminAnalyticsDenied
	case err != nil:
		return workspaceAuthorization{}, err
	case authorization.Organization.OrganizationID != organizationID:
		return workspaceAuthorization{}, errNotionAdminAnalyticsNoWorkspace
	case !workspaceAnalyticsWhole(authorization):
		return workspaceAuthorization{}, errNotionAdminAnalyticsDenied
	}
	return authorization, nil
}

// notionAdminAnalyticsWorkspace is the workspace a request names, one of the
// organization's the token reaches, seen by the token's account.
func notionAdminAnalyticsWorkspace(app core.App, identity notionAdminIdentity, named string) (string, error) {
	workspaceID, err := resolveNotionCompatibleWorkspaceID(strings.TrimSpace(named))
	if err != nil {
		return "", notionAdminAnalyticsInvalid("workspace_id should be a workspace's UUID.")
	}
	var organizationID string
	err = app.DB().NewQuery(`SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = {:id} AND COALESCE([[deletion_job_id]], '') = ''`).
		Bind(dbx.Params{"id": workspaceID}).Row(&organizationID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (organizationID != identity.OrganizationID || !identity.CanAccessWorkspace(workspaceID)) {
		return "", errNotionAdminAnalyticsNoWorkspace
	}
	if err != nil {
		return "", err
	}
	_, err = notionAdminAnalyticsReader(app, identity.OrganizationID, identity.CreatedBy, workspaceID)
	return workspaceID, err
}

type notionAdminAnalyticsReportRequest struct {
	WorkspaceID  string   `json:"workspace_id"`
	StartDate    string   `json:"start_date"`
	EndDate      string   `json:"end_date"`
	FileFormat   string   `json:"file_format"`
	TimeZone     string   `json:"time_zone"`
	TeamspaceIDs []string `json:"teamspace_ids,omitempty"`
	PageIDs      []string `json:"page_ids,omitempty"`
}

type notionAdminUserActivityRequest struct {
	WorkspaceID string `json:"workspace_id"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
	FileFormat  string `json:"file_format"`
	TimeZone    string `json:"time_zone"`
}

// readNotionAdminAnalyticsRequest reads what report is asked for, telling
// everything wrong in it at once.
func readNotionAdminAnalyticsRequest(event *core.RequestEvent, reportType string) (notionAdminAnalyticsReportRequest, notionAdminAnalyticsReport, error) {
	asked := notionAdminAnalyticsReportRequest{}
	raw, err := io.ReadAll(http.MaxBytesReader(event.Response, event.Request.Body, notionAdminAnalyticsReportMaxBody))
	if err != nil {
		return asked, notionAdminAnalyticsReport{}, notionAdminAnalyticsInvalid(notionAdminValidationReason(err))
	}
	var body *notionAdminBody
	sentinel := errors.New("invalid analytics report request")
	if reportType == notionAdminAnalyticsUserActivity {
		activity := notionAdminUserActivityRequest{}
		body, err = readNotionAdminBody(raw, &activity, sentinel, true)
		asked = notionAdminAnalyticsReportRequest{WorkspaceID: activity.WorkspaceID, StartDate: activity.StartDate, EndDate: activity.EndDate,
			FileFormat: activity.FileFormat, TimeZone: activity.TimeZone}
	} else {
		body, err = readNotionAdminBody(raw, &asked, sentinel, true)
	}
	if err != nil {
		return asked, notionAdminAnalyticsReport{}, notionAdminAnalyticsInvalid(notionAdminValidationReason(err))
	}
	for _, field := range []struct{ key, value string }{
		{"workspace_id", asked.WorkspaceID}, {"start_date", asked.StartDate}, {"end_date", asked.EndDate}, {"time_zone", asked.TimeZone},
	} {
		if field.value == "" {
			body.RefuseField(field.key, "body."+field.key+" is required.")
		}
	}
	if asked.FileFormat != "csv" && asked.FileFormat != "jsonl" {
		body.RefuseField("file_format", "body.file_format takes csv or jsonl, not `"+asked.FileFormat+"`.")
	}
	refuseNotionAdminAnalyticsDays(body, asked, time.Now())
	report := notionAdminAnalyticsReport{Type: reportType, StartDate: asked.StartDate, EndDate: asked.EndDate, TimeZone: asked.TimeZone, FileFormat: asked.FileFormat}
	for _, list := range []struct {
		key  string
		ids  []string
		read func(string) (string, error)
		into *[]string
	}{
		{"teamspace_ids", asked.TeamspaceIDs, func(id string) (string, error) {
			if id == "" || len(id) > maxWorkspacePermissionIdentifierLength {
				return "", errors.New("no teamspace ID")
			}
			return id, nil
		}, &report.TeamspaceIDs},
		{"page_ids", asked.PageIDs, func(id string) (string, error) { return resolveNotionPageRecordID(event.App, id) }, &report.PageIDs},
	} {
		if list.ids != nil && (len(list.ids) == 0 || len(list.ids) > notionAdminAnalyticsReportMaxIDs) {
			body.RefuseField(list.key, "body."+list.key+" takes from 1 to "+strconv.Itoa(notionAdminAnalyticsReportMaxIDs)+" IDs; leave it out for all.")
			continue
		}
		for index, id := range list.ids {
			read, err := list.read(strings.TrimSpace(id))
			if storageFailure(err) {
				return asked, report, err
			}
			if err != nil {
				body.Refuse("body." + list.key + "[" + strconv.Itoa(index) + "] isn't an ID: `" + id + "`.")
				continue
			}
			*list.into = append(*list.into, read)
		}
		slices.Sort(*list.into)
		*list.into = slices.Compact(*list.into)
	}
	if err := body.Refusal(sentinel); err != nil {
		return asked, report, notionAdminAnalyticsInvalid(notionAdminValidationReason(err))
	}
	return asked, report, nil
}

// refuseNotionAdminAnalyticsDays checks the range on its own time zone's
// clock: both days are in it, the last no later than today there and the
// first no more than a year ago.
func refuseNotionAdminAnalyticsDays(body *notionAdminBody, asked notionAdminAnalyticsReportRequest, now time.Time) {
	location, err := time.LoadLocation(asked.TimeZone)
	if asked.TimeZone != "" && (err != nil || asked.TimeZone == "Local" || len(asked.TimeZone) > notionAdminAnalyticsReportMaxZone) {
		body.RefuseField("time_zone", "body.time_zone takes an IANA time zone, such as America/New_York, not `"+asked.TimeZone+"`.")
		location = time.UTC
	}
	if location == nil {
		location = time.UTC
	}
	today, days := now.In(location), map[string]string{}
	for key, value := range map[string]string{"start_date": asked.StartDate, "end_date": asked.EndDate} {
		if _, err := time.Parse(time.DateOnly, value); err == nil {
			days[key] = value
		} else if value != "" {
			body.RefuseField(key, "body."+key+" takes a day as YYYY-MM-DD, not `"+value+"`.")
		}
	}
	start, end := days["start_date"], days["end_date"]
	if first := today.AddDate(0, 0, -notionAdminAnalyticsReportMaxDays).Format(time.DateOnly); start != "" && start < first {
		body.Refuse("body.start_date is at most " + strconv.Itoa(notionAdminAnalyticsReportMaxDays) + " days ago, " + first + " in this time zone, not " + start + ".")
	}
	if last := today.Format(time.DateOnly); end != "" && end > last {
		body.Refuse("body.end_date is today at the latest, " + last + " in this time zone, not " + end + ".")
	}
	if start != "" && end != "" && start > end {
		body.Refuse("body.start_date is no later than body.end_date.")
	}
}

// notionAdminAnalyticsReportAnswer is a report as the Admin API gives it; the
// secret signs a made one's download address, which the list leaves out.
func notionAdminAnalyticsReportAnswer(event *core.RequestEvent, secret string, identity notionAdminIdentity, job storedJob) (map[string]any, error) {
	report, err := readNotionAdminAnalyticsReport(job)
	if err != nil {
		return nil, err
	}
	workspaceID, err := notionCompatibleWorkspaceID(job.WorkspaceID)
	if err != nil {
		return nil, err
	}
	told := func(milliseconds int64) string {
		return time.UnixMilli(milliseconds).UTC().Format(notionAdminAnalyticsReportTimeForm)
	}
	now := time.Now().UTC()
	status := notionAdminAnalyticsReportStatus(event.App, job, report, now)
	answer := map[string]any{
		"object": notionAdminAnalyticsReportObject, "id": job.ID, "report_type": report.Type, "report_version": notionAdminAnalyticsReportVersion,
		"workspace_id": workspaceID, "file_format": report.FileFormat, "status": status, "created_time": told(job.Created),
		"start_date": report.StartDate, "end_date": report.EndDate, "time_zone": report.TimeZone,
	}
	switch status {
	case "failed":
		answer["failed_time"], answer["error_code"] = told(job.Updated), notionAdminAnalyticsFailed
		answer["error_message"] = "The report couldn't be made. Ask for a new one."
	case "completed", "expired":
		answer["completed_time"], answer["file_expires_at"] = told(report.Completed), told(report.expiry())
	}
	if status != "completed" || secret == "" {
		return answer, nil
	}
	claim := notionAdminSpaceExportDownloadClaim{
		OrganizationID: identity.OrganizationID, TokenID: identity.TokenID, WorkspaceID: job.WorkspaceID, ExportJobID: job.ID,
		ExpiresAt: min(now.Add(notionAdminAnalyticsLinkLifetime).UnixMilli(), report.expiry()),
	}
	token, err := notionAdminAnalyticsDownloadKind.token(secret, claim)
	if err != nil {
		return nil, err
	}
	location := url.URL{
		Scheme: requestScheme(event.Request), Host: event.Request.Host,
		Path:     notionAdminAPIAnalyticsPath + "/" + report.Type + "/reports/" + job.ID + "/download",
		RawQuery: url.Values{notionAdminSpaceExportDownloadParameter: []string{token}}.Encode(),
	}
	answer["row_count"], answer["file_size_bytes"], answer["data_as_of"] = report.Rows, report.FileBytes, told(report.DataAsOf)
	answer["download_url"], answer["link_expires_at"] = location.String(), told(claim.ExpiresAt)
	return answer, nil
}
