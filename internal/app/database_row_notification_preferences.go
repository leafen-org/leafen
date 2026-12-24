package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database row page is followed for all
// updates (new comments and property changes), all comments, or replies and
// @mentions, which is everyone's default and keeps no row; a task database's
// rows offer important updates in place of all comments
// (database_row_task_follow.go). The level is the row's page record's
// notification preference.

const (
	databaseRowNotificationAllUpdates         = "all_updates"
	databaseRowNotificationRepliesAndMentions = "replies_and_mentions"
)

// databaseRowNotificationPreferenceInput is the level chosen for a row.
type databaseRowNotificationPreferenceInput struct {
	Level string `json:"level"`
}

type databaseRowNotificationPreferenceResponse struct {
	RowID string `json:"rowId"`
	Level string `json:"level"`
	// Levels are those the row offers, in its menu's order.
	Levels []string `json:"levels,omitempty"`
}

// followCreatedRowComments has the person who made a database's row or
// template follow every comment on it, as a page's maker does (a
// row made in its table shows "알림 받기 › 댓글"; one made by
// an integration, or only edited by the person, "멘션"); a task's maker
// follows it for important updates (databaseRowCreatorLevel).
func followCreatedRowComments(app core.App, workspaceID, rowID, creatorID string, now time.Time) error {
	level, err := databaseRowCreatorLevel(app, rowID)
	if err != nil {
		return err
	}
	return saveDatabaseRowNotificationLevel(app, workspaceID, rowID, creatorID, level, now)
}

// followNewRowsComments has a person follow the rows a change of theirs made:
// the ones the change names that weren't there before it (newRowIDs).
func followNewRowsComments(app core.App, userID string, rowIDs []string) error {
	for _, rowID := range rowIDs {
		workspaceID := ""
		err := app.DB().NewQuery(`SELECT [[workspace_id]] FROM {{leafen_database_rows}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": rowID}).Row(&workspaceID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if err := followCreatedRowComments(app, workspaceID, rowID, userID, time.Now().UTC()); err != nil {
			return err
		}
	}
	return nil
}

// newRowIDs lists the rows a change upserts that don't exist yet, in its
// order, asked of all its rows at once.
func newRowIDs(app core.App, operations []graphOperation) ([]string, error) {
	upserted := []string{}
	for _, operation := range operations {
		if operation.Kind == graphOperationKindUpsertRow && operation.Row != nil {
			upserted = append(upserted, operation.Row.ID)
		}
	}
	fresh := []string{}
	if len(upserted) == 0 {
		return fresh, nil
	}
	encoded, err := json.Marshal(upserted)
	if err != nil {
		return nil, err
	}
	err = app.DB().NewQuery(`
		SELECT [[asked]].[[value]] FROM json_each({:ids}) AS [[asked]]
		WHERE NOT EXISTS (SELECT 1 FROM {{leafen_database_rows}} WHERE [[id]] = [[asked]].[[value]])
		ORDER BY [[asked]].[[key]]
	`).Bind(dbx.Params{"ids": string(encoded)}).Column(&fresh)
	return fresh, err
}

func registerDatabaseRowNotificationRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/database-rows/{rowId}/notification-preference", readDatabaseRowNotificationPreference)
	event.Router.PUT(apiRoot+"/database-rows/{rowId}/notification-preference", saveDatabaseRowNotificationPreference)
}

func loadDatabaseRowNotificationLevel(app core.App, rowID, userID string) (string, error) {
	level := ""
	err := app.DB().NewQuery(`
		SELECT [[level]] FROM {{leafen_page_notification_preferences}}
		WHERE [[page_id]] = {:rowId} AND [[user_id]] = {:userId}
	`).Bind(dbx.Params{"rowId": rowID, "userId": userID}).Row(&level)
	if errors.Is(err, sql.ErrNoRows) {
		return databaseRowNotificationRepliesAndMentions, nil
	}
	return level, err
}

// saveDatabaseRowNotificationLevel records how a person follows a row page.
// Replies and @mentions removes the row; a row kept keeps the time it began
// following (everyCommentFollowedSince).
func saveDatabaseRowNotificationLevel(app core.App, workspaceID, rowID, userID, level string, now time.Time) error {
	if level == databaseRowNotificationRepliesAndMentions {
		_, err := app.DB().NewQuery(`
			DELETE FROM {{leafen_page_notification_preferences}}
			WHERE [[page_id]] = {:rowId} AND [[user_id]] = {:userId}
		`).Bind(dbx.Params{"rowId": rowID, "userId": userID}).Execute()
		return err
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_page_notification_preferences}}
			([[page_id]], [[user_id]], [[workspace_id]], [[level]], [[updated_at]])
		VALUES ({:rowId}, {:userId}, {:workspaceId}, {:level}, {:now})
		ON CONFLICT ([[page_id]], [[user_id]]) DO UPDATE SET [[level]] = excluded.[[level]]
	`).Bind(dbx.Params{
		"rowId": rowID, "userId": userID, "workspaceId": workspaceID, "level": level, "now": now.UnixMilli(),
	}).Execute()
	return err
}

func databaseRowNotificationPreferenceTarget(event *core.RequestEvent) (*core.Record, databaseRowPageAuthority, bool, error) {
	user, ok := authenticatedUser(event)
	if !ok {
		return nil, databaseRowPageAuthority{}, false, apiError(
			event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.",
		)
	}
	rowID := strings.TrimSpace(event.Request.PathValue("rowId"))
	// A template's page takes them as a database page's (database_template_row_page.go).
	authority, err := authorizeDatabaseRowOrTemplatePage(event.App, user.Id, rowID, permissionWorkspaceRead)
	if errors.Is(err, errDatabaseRowPageNotFound) {
		return nil, databaseRowPageAuthority{}, false, apiError(
			event, http.StatusNotFound, errorCodeDatabaseRowPageNotFound, "Database row not found.",
		)
	}
	if err != nil {
		return nil, databaseRowPageAuthority{}, false, apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeNotificationSettingsFailed,
			"Couldn't load the notification settings.", "database_row_notification_preference.authorize", "authorize",
			errorCodeNotificationSettingsFailed, err,
		)
	}
	return user, authority, true, nil
}

func readDatabaseRowNotificationPreference(event *core.RequestEvent) error {
	user, authority, ok, err := databaseRowNotificationPreferenceTarget(event)
	if !ok {
		return err
	}
	level, err := loadDatabaseRowNotificationLevel(event.App, authority.RowID, user.Id)
	var levels []string
	if err == nil {
		level, levels, err = databaseRowNotificationState(event.App, authority.RowID, level)
	}
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeNotificationSettingsFailed,
			"Couldn't load the notification settings.", "database_row_notification_preference.read", "storage-read",
			errorCodeNotificationSettingsFailed, err,
		)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, databaseRowNotificationPreferenceResponse{
		RowID: authority.RowID, Level: level, Levels: levels,
	})
}

func saveDatabaseRowNotificationPreference(event *core.RequestEvent) error {
	user, authority, ok, err := databaseRowNotificationPreferenceTarget(event)
	if !ok {
		return err
	}
	if held, answer := answerChangeUnderHold(event, user.Id, authority.RowID); held {
		return answer
	}
	input := databaseRowNotificationPreferenceInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeNotificationSettingsInvalid, refusalMessage("Check the notification settings.", bodyRefusalReason("notification setting", err)))
	}
	switch input.Level {
	case databaseRowNotificationAllUpdates, databaseRowNotificationImportantUpdates, pageNotificationAllComments,
		databaseRowNotificationRepliesAndMentions:
	default:
		return refusePageNotificationLevel(event, true)
	}
	// A task's row takes important updates where another takes all comments:
	// either is kept as the row's kind reads it, one the row offers.
	var levels []string
	input.Level, levels, err = databaseRowNotificationState(event.App, authority.RowID, input.Level)
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeNotificationSettingsFailed,
			"Couldn't load the notification settings.", "database_row_notification_preference.read", "storage-read",
			errorCodeNotificationSettingsFailed, err,
		)
	}
	if err := saveDatabaseRowNotificationLevel(
		event.App, authority.WorkspaceID, authority.RowID, user.Id, input.Level, time.Now().UTC(),
	); err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeNotificationSettingsFailed,
			"Couldn't save the notification settings.", "database_row_notification_preference.save", "storage-write",
			errorCodeNotificationSettingsFailed, err,
		)
	}
	return event.JSON(http.StatusOK, databaseRowNotificationPreferenceResponse{
		RowID: authority.RowID, Level: input.Level, Levels: levels,
	})
}
