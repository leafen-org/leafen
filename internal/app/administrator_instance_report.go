package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const administratorInstanceReportPath = "/admin/reports"

// administratorReportUsersSQL counts the server's users as people, a column
// of the report's counters row (leafen_instance_report_authority): an app's
// or a connection's own account never signs in and is no person, as the
// server's users list and every count of a workspace's people leave it out
// (2026-12-12: an app installed made the usage's users one more than the
// people), and an account deleted is no person here any more, though its
// record stays, emptied, for what it made to name (deletedAccountEmail); one
// turned off is. It is the users the counter keeps as each record comes and
// goes, less the apps' and connections' own accounts — one each, gone with
// it — and the deleted, read alone by their status, so reading it takes no
// longer the more accounts the server holds; counted account by account, the
// services' line and the usage report did. The other counts are of the server's
// holdings — its workspaces, an app's own among them, its sessions, files
// and sign-in log — and stay as the counters keep them.
var administratorReportUsersSQL = `MAX({{leafen_instance_report_authority}}.[[users_count]] - ` +
	`(SELECT COUNT(*) FROM {{leafen_integration_accounts}}) - ` +
	`(SELECT COUNT(*) FROM {{leafen_administrator_account_states}} AS [[state]] ` +
	`WHERE [[state]].[[status]] = '` + administratorAccountStatusDeleted + `' AND NOT EXISTS (` +
	`SELECT 1 FROM {{leafen_integration_accounts}} AS [[own]] WHERE [[own]].[[user_id]] = [[state]].[[user_id]])), 0)`

type storedAdministratorInstanceReport struct {
	Owner             string `db:"owner"`
	FormatVersion     int    `db:"format_version"`
	Revision          int    `db:"revision"`
	RequestID         string `db:"request_id"`
	RequestHash       string `db:"request_hash"`
	AuthorityRevision int64  `db:"authority_revision"`
	Users             int64  `db:"users_count"`
	Workspaces        int64  `db:"workspaces_count"`
	Sessions          int64  `db:"sessions_count"`
	Files             int64  `db:"files_count"`
	StorageBytes      int64  `db:"storage_bytes"`
	AuthActivity      int64  `db:"auth_activity_count"`
	CreatedAt         int64  `db:"created_at"`
}

// servicesKeep are the files and bytes the services other than the pages
// keep, for the report of the whole server: what their lines on the server's
// page say (administrator_services.go), each file once.
func servicesKeep(event *core.RequestEvent) (files, bytes int64) {
	reader := ""
	if user, _ := authenticatedUser(event); user != nil {
		reader = user.Id
	}
	for _, service := range mountedServices {
		for _, line := range serviceLinesNow(event.Request.Context(), service, reader) {
			if line.Within == "" {
				files, bytes = files+line.Files, bytes+line.StorageBytes
			}
		}
	}
	return files, bytes
}

func registerAdministratorInstanceReportRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+administratorInstanceReportPath, refreshAdministratorInstanceReport)
	event.Router.GET(apiRoot+administratorInstanceReportPath+"/current", currentAdministratorInstanceReport)
}

func refreshAdministratorInstanceReport(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	user, _ := authenticatedUser(event)
	input := administratorInstanceReportInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the report request details.", bodyRefusalReason("report request", err)))
	}
	input.RequestID = strings.TrimSpace(input.RequestID)
	if input.RequestID == "" || len([]rune(input.RequestID)) > administratorBackupRequestIDRunes || input.ExpectedRevision < 0 {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the report request details.",
			firstNonempty(newIDProblem("requestId", input.RequestID, administratorBackupRequestIDRunes), revisionReadAdminReport)))
	}
	requestHash := administratorInstanceReportRequestHash(input)
	files, bytes := servicesKeep(event)
	replayed, conflict, identityReused := false, false, false
	stored := storedAdministratorInstanceReport{}
	err := event.App.RunInTransaction(func(txApp core.App) error {
		if err := requireAdministrator(txApp, user.Id); err != nil {
			return err
		}
		current, loadErr := loadStoredAdministratorInstanceReport(txApp, user.Id)
		if loadErr == nil {
			if current.RequestID == input.RequestID {
				if current.RequestHash != requestHash {
					identityReused = true
					return nil
				}
				stored, replayed = current, true
				return nil
			}
			if current.Revision != input.ExpectedRevision {
				conflict = true
				return nil
			}
		} else if !errors.Is(loadErr, sql.ErrNoRows) {
			return loadErr
		} else if input.ExpectedRevision != 0 {
			conflict = true
			return nil
		}

		now := time.Now().UTC().UnixMilli()
		nextRevision := input.ExpectedRevision + 1
		var result sql.Result
		var err error
		if errors.Is(loadErr, sql.ErrNoRows) {
			result, err = txApp.DB().NewQuery(`
				INSERT INTO {{leafen_instance_administration_reports}} (
					[[owner]], [[format_version]], [[revision]], [[request_id]], [[request_hash]],
					[[authority_revision]], [[users_count]], [[workspaces_count]], [[sessions_count]],
					[[files_count]], [[storage_bytes]], [[auth_activity_count]], [[created_at]]
				)
				SELECT {:owner}, 1, {:revision}, {:requestId}, {:requestHash},
					[[revision]], ` + administratorReportUsersSQL + `, [[workspaces_count]], [[sessions_count]],
					[[files_count]] + {:servicesFiles}, [[storage_bytes]] + {:servicesBytes}, [[auth_activity_count]], {:createdAt}
				FROM {{leafen_instance_report_authority}} WHERE [[id]] = 'current'
			`).Bind(dbx.Params{
				"owner": user.Id, "revision": nextRevision, "requestId": input.RequestID,
				"requestHash": requestHash, "createdAt": now, "servicesFiles": files, "servicesBytes": bytes,
			}).Execute()
		} else {
			result, err = txApp.DB().NewQuery(`
				UPDATE {{leafen_instance_administration_reports}}
				SET ([[format_version]], [[revision]], [[request_id]], [[request_hash]],
					[[authority_revision]], [[users_count]], [[workspaces_count]], [[sessions_count]],
					[[files_count]], [[storage_bytes]], [[auth_activity_count]], [[created_at]]) =
					(SELECT 1, {:revision}, {:requestId}, {:requestHash},
						[[revision]], ` + administratorReportUsersSQL + `, [[workspaces_count]], [[sessions_count]],
						[[files_count]] + {:servicesFiles}, [[storage_bytes]] + {:servicesBytes}, [[auth_activity_count]], {:createdAt}
					 FROM {{leafen_instance_report_authority}} WHERE [[id]] = 'current')
				WHERE [[owner]] = {:owner} AND [[revision]] = {:expectedRevision}
			`).Bind(dbx.Params{
				"owner": user.Id, "revision": nextRevision, "expectedRevision": input.ExpectedRevision,
				"requestId": input.RequestID, "requestHash": requestHash, "createdAt": now, "servicesFiles": files, "servicesBytes": bytes,
			}).Execute()
		}
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed != 1 {
			conflict = true
			return nil
		}
		stored, err = loadStoredAdministratorInstanceReport(txApp, user.Id)
		return err
	})
	if identityReused {
		return apiError(event, http.StatusConflict, errorCodeAdministratorReportIdentityReused, "The report request ID was used for a different request.")
	}
	if conflict {
		return apiError(event, http.StatusConflict, errorCodeAdministratorReportConflict, revisionMovedMessage("The report changed since it was read", revisionReadAdminReport))
	}
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeAdministratorReportReadFailed, "Couldn't create the report.", "administrator-report.refresh", "snapshot", errorCodeAdministratorReportReadFailed, err)
	}
	// Counting the server's use again changes nothing on it: the audit log
	// keeps no line of it (2026-12-09: each count read "서버 변경 · POST
	// /admin/reports" beside the change an administrator had just made).
	administratorRequestChangedNothing(event)
	report, err := administratorInstanceReportResponse(event.App, stored)
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeAdministratorReportReadFailed, "Couldn't read the report.", "administrator-report.refresh", "take-links", errorCodeAdministratorReportReadFailed, err)
	}
	return event.JSON(http.StatusOK, administratorInstanceReportResult{Replayed: replayed, Report: report})
}

func currentAdministratorInstanceReport(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	user, _ := authenticatedUser(event)
	stored, err := loadStoredAdministratorInstanceReport(event.App, user.Id)
	if errors.Is(err, sql.ErrNoRows) {
		return event.JSON(http.StatusOK, administratorInstanceReportCurrentResult{})
	}
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeAdministratorReportReadFailed, "Couldn't read the report.", "administrator-report.current", "read", errorCodeAdministratorReportReadFailed, err)
	}
	report, err := administratorInstanceReportResponse(event.App, stored)
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeAdministratorReportReadFailed, "Couldn't read the report.", "administrator-report.current", "take-links", errorCodeAdministratorReportReadFailed, err)
	}
	return event.JSON(http.StatusOK, administratorInstanceReportCurrentResult{Report: &report})
}

func loadStoredAdministratorInstanceReport(app core.App, owner string) (storedAdministratorInstanceReport, error) {
	stored := storedAdministratorInstanceReport{}
	err := app.DB().NewQuery(`
		SELECT [[owner]], [[format_version]], [[revision]], [[request_id]], [[request_hash]],
			[[authority_revision]], [[users_count]], [[workspaces_count]], [[sessions_count]],
			[[files_count]], [[storage_bytes]], [[auth_activity_count]], [[created_at]]
		FROM {{leafen_instance_administration_reports}} WHERE [[owner]] = {:owner}
	`).Bind(dbx.Params{"owner": owner}).One(&stored)
	return stored, err
}

// administratorInstanceReportResponse is a report as it was counted, with
// what the take links' files hold as it is read: they come and go with their
// links, and aren't among the files people keep (take_links_sweep.go).
func administratorInstanceReportResponse(app core.App, stored storedAdministratorInstanceReport) (administratorInstanceReport, error) {
	links, err := takeLinksKeep(app)
	return administratorInstanceReport{
		TakeLinks: links,
		RequestID: stored.RequestID, Revision: stored.Revision,
		AuthorityRevision: stored.AuthorityRevision,
		Counts: administratorInstanceReportCounts{
			Users: stored.Users, Workspaces: stored.Workspaces, Sessions: stored.Sessions,
			Files: stored.Files, StorageBytes: stored.StorageBytes, AuthActivity: stored.AuthActivity,
		},
		CreatedAt: time.UnixMilli(stored.CreatedAt).UTC().Format(time.RFC3339Nano),
	}, err
}

func administratorInstanceReportRequestHash(input administratorInstanceReportInput) string {
	digest := sha256.Sum256([]byte("administrator-instance-report\x00" + input.RequestID + "\x00" + strconv.Itoa(input.ExpectedRevision)))
	return hex.EncodeToString(digest[:])
}
