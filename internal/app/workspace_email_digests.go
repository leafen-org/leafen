package app

import (
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's two digest email allowances, Settings › General › Email:
// turned off, its members get no weekly digest of the workspace, or
// no page update digest of its pages (notification_digest.go). Each member
// can still turn either digest off for themselves in Settings › Notifications;
// the allowance turns nothing of theirs on or off, and their switch shows off
// while it is. Its members read them; only its owner changes them.

const (
	workspaceEmailDigestsPath = "/workspaces/{workspaceId}/email-digests"

	errorCodeWorkspaceEmailDigestsInvalid = "LEAFEN_WORKSPACE_EMAIL_DIGESTS_INVALID"
	errorCodeWorkspaceEmailDigestsFailed  = "LEAFEN_WORKSPACE_EMAIL_DIGESTS_FAILED"
)

type workspaceEmailDigests struct {
	WorkspaceDigest bool `json:"workspaceDigest"`
	PageUpdates     bool `json:"pageUpdates"`
}

func registerWorkspaceEmailDigestRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+workspaceEmailDigestsPath, readWorkspaceEmailDigests)
	event.Router.PATCH(apiRoot+workspaceEmailDigestsPath, updateWorkspaceEmailDigests).Bind(apis.BodyLimit(4 << 10))
}

// Migration 938 keeps the two allowances on the workspace, both allowed as
// before it.

func ensureNativeWorkspaceEmailDigestsSchema(app core.App) error {
	for _, column := range []string{"workspace_digest_disabled", "page_updates_digest_disabled"} {
		if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_workspaces}} ADD COLUMN [[` + column + `]]
			INTEGER NOT NULL DEFAULT 0 CHECK ([[` + column + `]] IN (0, 1))`).Execute(); err != nil {
			return err
		}
	}
	return validateNativeWorkspaceEmailDigestsSchema(app)
}

func validateNativeWorkspaceEmailDigestsSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_workspaces')
		WHERE [[name]] IN ('workspace_digest_disabled', 'page_updates_digest_disabled') AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

func loadWorkspaceEmailDigests(app core.App, workspaceID string) (workspaceEmailDigests, error) {
	stored := struct {
		WorkspaceDigest bool `db:"workspace_digest_disabled"`
		PageUpdates     bool `db:"page_updates_digest_disabled"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[workspace_digest_disabled]], [[page_updates_digest_disabled]]
		FROM {{leafen_workspaces}} WHERE [[id]] = {:workspaceId}
	`).Bind(dbx.Params{"workspaceId": workspaceID}).One(&stored)
	return workspaceEmailDigests{WorkspaceDigest: !stored.WorkspaceDigest, PageUpdates: !stored.PageUpdates}, err
}

// workspaceEmailDigestAccess authorizes a member to read the allowances, which
// their own digest switches follow, or the owner to change them; ok false when
// it answered instead.
func workspaceEmailDigestAccess(event *core.RequestEvent, need permissionRequirement) (workspaceAuthorization, bool, error) {
	user, ok := authenticatedUser(event)
	if !ok {
		return workspaceAuthorization{}, false, apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	authorization, err := authorizeWorkspace(event.App, user.Id, workspaceID, need)
	if isPermissionDenied(err) {
		return authorization, false, apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
	}
	if err != nil {
		return authorization, false, workspaceEmailDigestsError(event, err, "authorize")
	}
	return authorization, true, nil
}

func workspaceEmailDigestsError(event *core.RequestEvent, err error, step string) error {
	return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceEmailDigestsFailed,
		"Couldn't read or save the workspace's digest emails.", "workspace_email_digests", step,
		errorCodeWorkspaceEmailDigestsFailed, err)
}

func readWorkspaceEmailDigests(event *core.RequestEvent) error {
	authorization, ok, err := workspaceEmailDigestAccess(event, permissionWorkspaceRead)
	if !ok {
		return err
	}
	digests, err := loadWorkspaceEmailDigests(event.App, authorization.WorkspaceID)
	if err != nil {
		return workspaceEmailDigestsError(event, err, "read")
	}
	return event.JSON(http.StatusOK, digests)
}

// updateWorkspaceEmailDigests changes either allowance or both.
func updateWorkspaceEmailDigests(event *core.RequestEvent) error {
	authorization, ok, err := workspaceEmailDigestAccess(event, permissionWorkspaceOwner)
	if !ok {
		return err
	}
	input := struct {
		WorkspaceDigest *bool `json:"workspaceDigest"`
		PageUpdates     *bool `json:"pageUpdates"`
	}{}
	if err := event.BindBody(&input); err != nil || input.WorkspaceDigest == nil && input.PageUpdates == nil {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceEmailDigestsInvalid,
			"Send workspaceDigest, pageUpdates or both, each true or false.")
	}
	var digests workspaceEmailDigests
	err = event.App.RunInTransaction(func(txApp core.App) error {
		current, err := loadWorkspaceEmailDigests(txApp, authorization.WorkspaceID)
		if err != nil {
			return err
		}
		if input.WorkspaceDigest != nil {
			current.WorkspaceDigest = *input.WorkspaceDigest
		}
		if input.PageUpdates != nil {
			current.PageUpdates = *input.PageUpdates
		}
		digests = current
		_, err = txApp.DB().NewQuery(`
			UPDATE {{leafen_workspaces}} SET [[workspace_digest_disabled]] = {:workspaceDigest},
				[[page_updates_digest_disabled]] = {:pageUpdates}
			WHERE [[id]] = {:workspaceId}
		`).Bind(dbx.Params{"workspaceId": authorization.WorkspaceID, "workspaceDigest": !current.WorkspaceDigest,
			"pageUpdates": !current.PageUpdates}).Execute()
		return err
	})
	if err != nil {
		return workspaceEmailDigestsError(event, err, "save")
	}
	return event.JSON(http.StatusOK, digests)
}
