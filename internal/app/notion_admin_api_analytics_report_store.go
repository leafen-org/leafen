package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
)

const (
	// notionAdminAnalyticsUnfinished is how many reports an organization may
	// have under way at once.
	notionAdminAnalyticsUnfinished = 20
	// A key sent again within this long answers with the report it made.
	notionAdminAnalyticsKeyKept  = 24 * time.Hour
	notionAdminAnalyticsKeyRunes = 255
	notionAdminAnalyticsRequest  = "notion-admin-analytics-report:"
	notionAdminAnalyticsCursor   = "hnaar1."
)

// createNotionAdminAnalyticsReport asks for a report: a job the runner makes
// it by, and the same one again for a key sent again with the same body.
func createNotionAdminAnalyticsReport(
	event *core.RequestEvent, jobs *durableJobRunner, secret string, expected notionAdminIdentity, reportType string,
) (map[string]any, error) {
	if len(event.Request.URL.Query()) != 0 {
		return nil, notionAdminAnalyticsInvalid("Asking for a report takes a JSON body and no query parameters.")
	}
	key := event.Request.Header.Get("Idempotency-Key")
	if utf8.RuneCountInString(key) > notionAdminAnalyticsKeyRunes {
		return nil, notionAdminAnalyticsInvalid("Idempotency-Key is at most " + strconv.Itoa(notionAdminAnalyticsKeyRunes) + " characters.")
	}
	asked, report, err := readNotionAdminAnalyticsRequest(event, reportType)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	job := storedJob{ID: uuid.NewString(), Kind: notionAdminAnalyticsReportJobKind, Status: durableJobStatusQueued, Created: now.UnixMilli()}
	job.RequestID = notionAdminAnalyticsRequest + job.ID
	if key != "" {
		job.RequestID = notionAdminAnalyticsRequest + notionAdminAnalyticsDigest(expected.OrganizationID, key)
	}
	err = event.App.RunInTransaction(func(txApp core.App) error {
		identity, err := authenticateNotionAdminToken(event.Request.Context(), txApp, secret, now)
		if err != nil {
			return err
		}
		if identity.OrganizationID != expected.OrganizationID || identity.TokenID != expected.TokenID ||
			!identity.HasCapability(notionAdminAnalyticsCapabilities[reportType]) {
			return errNotionAdminTokenUnauthorized
		}
		if job.WorkspaceID, err = notionAdminAnalyticsWorkspace(txApp, identity, asked.WorkspaceID); err != nil {
			return err
		}
		report.OrganizationID, report.ReaderID = identity.OrganizationID, identity.CreatedBy
		payload, err := json.Marshal(report)
		if err != nil {
			return err
		}
		job.PayloadJSON, job.RequestHash, job.Owner = string(payload), notionAdminAnalyticsDigest(job.WorkspaceID, string(payload)), identity.CreatedBy
		if key != "" {
			made, err := notionAdminAnalyticsReportKeyed(txApp, job.RequestID, now)
			if err != nil {
				return err
			}
			if made != nil {
				if made.RequestHash != job.RequestHash {
					return errNotionAdminAnalyticsKeyReused
				}
				job = *made
				return nil
			}
		}
		unfinished := 0
		if err := txApp.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_jobs}} WHERE [[status]] = 'queued' AND [[kind]] = {:kind}
				AND json_extract([[payload_json]], '$.organizationId') = {:organization}`).
			Bind(dbx.Params{"kind": job.Kind, "organization": identity.OrganizationID}).Row(&unfinished); err != nil {
			return err
		}
		if unfinished >= notionAdminAnalyticsUnfinished {
			return errNotionAdminAnalyticsLimit
		}
		if _, err := txApp.DB().NewQuery(`
			INSERT INTO {{leafen_jobs}} ([[id]], [[owner]], [[workspace_id]], [[request_id]], [[request_hash]], [[kind]], [[page_id]], [[status]],
				[[error_code]], [[not_before]], [[created]], [[updated]], [[payload_json]])
			VALUES ({:id}, {:owner}, {:workspace}, {:request}, {:hash}, {:kind}, '', 'queued', '', {:now}, {:now}, {:now}, {:payload})`).
			Bind(dbx.Params{"id": job.ID, "owner": job.Owner, "workspace": job.WorkspaceID, "request": job.RequestID, "hash": job.RequestHash,
				"kind": job.Kind, "now": now.UnixMilli(), "payload": job.PayloadJSON}).Execute(); err != nil {
			return err
		}
		return recordOrganizationAuditEvent(txApp, organizationAuditEvent{
			ID: core.GenerateDefaultRandomId(), OrganizationID: identity.OrganizationID, WorkspaceID: job.WorkspaceID, ActorID: identity.CreatedBy,
			Action: "notion_admin.analytics_report.create", TargetType: "analytics_report", TargetID: job.ID,
			Metadata: map[string]any{"admin_token_id": identity.TokenID, "workspace_id": job.WorkspaceID, "reportType": reportType,
				"since": report.StartDate, "until": report.EndDate},
		})
	})
	if err != nil {
		return nil, err
	}
	jobs.notify()
	return notionAdminAnalyticsReportAnswer(event, "", expected, job)
}

// notionAdminAnalyticsReportKeyed is the report a key made in its time, or
// nil; one made before that gives the key back.
func notionAdminAnalyticsReportKeyed(txApp core.App, requestID string, now time.Time) (*storedJob, error) {
	var id string
	err := txApp.DB().NewQuery(`SELECT [[id]] FROM {{leafen_jobs}} WHERE [[request_id]] = {:request} AND [[kind]] = {:kind} LIMIT 1`).
		Bind(dbx.Params{"request": requestID, "kind": notionAdminAnalyticsReportJobKind}).Row(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	job, err := loadStoredJob(txApp, id, "")
	if err != nil || now.UnixMilli()-job.Created < notionAdminAnalyticsKeyKept.Milliseconds() {
		return &job, err
	}
	_, err = txApp.DB().NewQuery(`UPDATE {{leafen_jobs}} SET [[request_id]] = {:request} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"request": notionAdminAnalyticsRequest + job.ID, "id": job.ID}).Execute()
	return nil, err
}

func notionAdminAnalyticsDigest(parts ...string) string {
	digest := sha256.Sum256([]byte("leafen:notion-admin-analytics-report:v1\x00" + strings.Join(parts, "\x00")))
	return hex.EncodeToString(digest[:])
}

// loadNotionAdminAnalyticsReport is a report of a workspace, of its type, that
// the token's account asked for.
func loadNotionAdminAnalyticsReport(app core.App, identity notionAdminIdentity, workspaceID, reportType, reportID string) (storedJob, notionAdminAnalyticsReport, error) {
	job, err := loadStoredJob(app, reportID, "")
	if storageFailure(err) {
		return storedJob{}, notionAdminAnalyticsReport{}, err
	}
	report, broken := readNotionAdminAnalyticsReport(job)
	if err != nil || broken != nil || job.Kind != notionAdminAnalyticsReportJobKind || job.WorkspaceID != workspaceID ||
		report.OrganizationID != identity.OrganizationID || report.ReaderID != identity.CreatedBy || report.Type != reportType {
		return storedJob{}, notionAdminAnalyticsReport{}, errNotionAdminAnalyticsNotFound
	}
	return job, report, nil
}

func readNotionAdminAnalyticsReportOf(event *core.RequestEvent, secret string, identity notionAdminIdentity, reportType, reportID string) (map[string]any, error) {
	query := event.Request.URL.Query()
	if len(query) != 1 || len(query["workspace_id"]) != 1 || uuid.Validate(reportID) != nil {
		return nil, notionAdminAnalyticsInvalid("Looking at a report takes its UUID and the query parameter workspace_id, once, and nothing else.")
	}
	workspaceID, err := notionAdminAnalyticsWorkspace(event.App, identity, query.Get("workspace_id"))
	if err != nil {
		return nil, err
	}
	job, _, err := loadNotionAdminAnalyticsReport(event.App, identity, workspaceID, reportType, strings.ToLower(reportID))
	if err != nil {
		return nil, err
	}
	return notionAdminAnalyticsReportAnswer(event, secret, identity, job)
}

// listNotionAdminAnalyticsReports lists the reports of a workspace the
// token's account asked for, of the types the token has the scopes of, the
// newest first.
func listNotionAdminAnalyticsReports(event *core.RequestEvent, identity notionAdminIdentity) (map[string]any, error) {
	query := event.Request.URL.Query()
	for name, values := range query {
		if name != "workspace_id" && name != "page_size" && name != "start_cursor" || len(values) != 1 {
			return nil, notionAdminAnalyticsInvalid("The query takes workspace_id, page_size and start_cursor, once each.")
		}
	}
	size := notionAdminSpaceUsersDefaultPageSize
	if raw := query.Get("page_size"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > notionAdminSpaceUsersMaximumPageSize {
			return nil, notionAdminAnalyticsInvalid("page_size is a whole number from 1 to " + strconv.Itoa(notionAdminSpaceUsersMaximumPageSize) + ".")
		}
		size = parsed
	}
	params := dbx.Params{"kind": notionAdminAnalyticsReportJobKind, "organization": identity.OrganizationID, "reader": identity.CreatedBy, "limit": size + 1}
	after := ""
	if raw := query.Get("start_cursor"); raw != "" {
		encoded, given := strings.CutPrefix(raw, notionAdminAnalyticsCursor)
		decoded, err := base64.RawURLEncoding.DecodeString(encoded)
		created, id, cut := strings.Cut(string(decoded), "/")
		at, timed := strconv.ParseInt(created, 10, 64)
		if !given || err != nil || !cut || timed != nil {
			return nil, notionAdminAnalyticsInvalid("start_cursor isn't one this list gave.")
		}
		params["at"], params["after"] = at, id
		after = ` AND ([[created]] < {:at} OR [[created]] = {:at} AND [[id]] < {:after})`
	}
	types := []string{}
	for reportType, capability := range notionAdminAnalyticsCapabilities {
		if identity.HasCapability(capability) {
			types = append(types, reportType)
		}
	}
	workspaceID, err := notionAdminAnalyticsWorkspace(event.App, identity, query.Get("workspace_id"))
	if err != nil {
		return nil, err
	}
	encoded, _ := json.Marshal(types)
	params["workspace"], params["types"] = workspaceID, string(encoded)
	ids := []string{}
	if err := event.App.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_jobs}} WHERE [[workspace_id]] = {:workspace} AND [[kind]] = {:kind}
			AND json_extract([[payload_json]], '$.organizationId') = {:organization}
			AND json_extract([[payload_json]], '$.readerId') = {:reader}
			AND json_extract([[payload_json]], '$.type') IN (SELECT [[value]] FROM json_each({:types}))` + after + `
		ORDER BY [[created]] DESC, [[id]] DESC LIMIT {:limit}`).
		WithContext(event.Request.Context()).Bind(params).Column(&ids); err != nil {
		return nil, err
	}
	more, next := len(ids) > size, any(nil)
	if more {
		ids = ids[:size]
	}
	results := make([]map[string]any, 0, len(ids))
	for index, id := range ids {
		job, err := loadStoredJob(event.App, id, "")
		if err != nil {
			return nil, err
		}
		answer, err := notionAdminAnalyticsReportAnswer(event, "", identity, job)
		if err != nil {
			return nil, err
		}
		results = append(results, answer)
		if more && index == len(ids)-1 {
			next = notionAdminAnalyticsCursor + base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(job.Created, 10)+"/"+job.ID))
		}
	}
	return map[string]any{"object": "list", "type": notionAdminAnalyticsReportObject, "results": results, "has_more": more, "next_cursor": next}, nil
}

// serveNotionAdminAnalyticsDownload gives a report's file to whoever has its
// address, which carries its own credential: its token has to be good still,
// with the report's scope, and its account to see the analytics still.
func serveNotionAdminAnalyticsDownload(event *core.RequestEvent, reportType, reportID string) error {
	query := event.Request.URL.Query()
	if len(query) != 1 || len(query[notionAdminSpaceExportDownloadParameter]) != 1 || uuid.Validate(reportID) != nil {
		return notionAdminAnalyticsError(event, notionAdminAnalyticsInvalid("A report downloads by the download_url it gives, as it is."))
	}
	now := time.Now().UTC()
	claim, secret, err := notionAdminAnalyticsDownloadKind.claim(event.App, query.Get(notionAdminSpaceExportDownloadParameter), reportID, now)
	if err != nil {
		return notionAdminAnalyticsError(event, err)
	}
	release := acquireNotionAdminTokenLifecycleLock(notionAdminTokenHash(secret))
	defer release()
	identity, err := authenticateNotionAdminToken(event.Request.Context(), event.App, secret, now)
	if err == nil && (identity.OrganizationID != claim.OrganizationID || identity.TokenID != claim.TokenID ||
		!identity.HasCapability(notionAdminAnalyticsCapabilities[reportType]) || !identity.CanAccessWorkspace(claim.WorkspaceID)) {
		err = errNotionAdminTokenUnauthorized
	}
	if err == nil {
		_, err = notionAdminAnalyticsReader(event.App, identity.OrganizationID, identity.CreatedBy, claim.WorkspaceID)
	}
	if err != nil {
		return notionAdminAnalyticsError(event, err)
	}
	job, report, err := loadNotionAdminAnalyticsReport(event.App, identity, claim.WorkspaceID, reportType, reportID)
	if err == nil && notionAdminAnalyticsReportStatus(event.App, job, report, now) != "completed" {
		err = errNotionAdminAnalyticsNotFound
	}
	if err != nil {
		return notionAdminAnalyticsError(event, err)
	}
	file, err := os.Open(notionAdminAnalyticsReportPath(event.App, job.ID, report.FileFormat))
	if err != nil {
		return notionAdminAnalyticsError(event, errNotionAdminAnalyticsNotFound)
	}
	defer file.Close()
	header := event.Response.Header()
	header.Set("Content-Type", map[string]string{"csv": "text/csv; charset=utf-8", "jsonl": "application/x-ndjson; charset=utf-8"}[report.FileFormat])
	header.Set("Content-Disposition", `attachment; filename="`+report.Type+"_"+report.StartDate+"_"+report.EndDate+"."+report.FileFormat+`"`)
	header.Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(event.Response, event.Request, "", time.UnixMilli(report.Completed), file)
	return nil
}
