package app

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A form the reader opens — its view's builder in its database, or its
// answer page as a page of the app or beside one — is a visit of theirs,
// kept apart from their page visits (form_visits_schema.go): an open step's
// list, with nothing typed, offers the forms they opened lately under "폼",
// the latest first (readFormViewPicker's opened list). The visit goes by the
// page visit's route, as a database opened alone does (database_visits.go).
// Kept the newest pageVisitsKept per person, for one who may read the form's
// page. A form whose answers go in without names keeps no moment of a visit,
// which would stand beside the moment an answer came: its place among the
// person's visits alone, right after the one before it, and the day
// (formVisitedAt).

// formVisitView is the workspace and page of the form view an ID names; none
// for any other ID.
func formVisitView(app core.App, id string) (workspaceID, pageID string, ok bool, err error) {
	stored := struct {
		WorkspaceID string `db:"workspace_id"`
		PageID      string `db:"page_id"`
	}{}
	err = app.DB().NewQuery(`
		SELECT [[workspace_id]], ` + databaseViewReadPageSQL("{{leafen_database_views}}") + ` AS [[page_id]]
		FROM {{leafen_database_views}} WHERE [[id]] = {:id} AND [[type]] = 'form'
	`).Bind(dbx.Params{"id": id}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	return stored.WorkspaceID, stored.PageID, err == nil, err
}

// recordFormVisit keeps the reader's visit to a form, for one who may read
// the page its database is on.
func recordFormVisit(event *core.RequestEvent, userID, viewID, workspaceID, pageID string) error {
	auth, err := authorizePage(event.App, userID, pageID, permissionWorkspaceRead)
	if err == nil && auth.Workspace.WorkspaceID != workspaceID {
		err = permissionDenied()
	}
	if isPermissionDenied(err) {
		return apiError(event, http.StatusNotFound, errorCodePageVisitNotFound, "Page not found.")
	}
	if err != nil {
		return pageVisitFailure(event, err)
	}
	now := time.Now()
	err = event.App.RunInTransaction(func(txApp core.App) error {
		visitedAt, err := formVisitedAt(txApp, userID, viewID, now)
		if err != nil {
			return err
		}
		params := dbx.Params{"ownerId": userID, "viewId": viewID, "now": visitedAt, "kept": pageVisitsKept}
		if _, err := txApp.DB().NewQuery(`
			INSERT INTO {{leafen_form_visits}} ([[owner_id]], [[view_id]], [[visited_at]])
			VALUES ({:ownerId}, {:viewId}, {:now})
			ON CONFLICT ([[owner_id]], [[view_id]]) DO UPDATE SET [[visited_at]] = excluded.[[visited_at]]
		`).Bind(params).Execute(); err != nil {
			return err
		}
		_, err = txApp.DB().NewQuery(`
			DELETE FROM {{leafen_form_visits}}
			WHERE [[owner_id]] = {:ownerId} AND [[view_id]] NOT IN (
				SELECT [[view_id]] FROM {{leafen_form_visits}}
				WHERE [[owner_id]] = {:ownerId} ORDER BY [[visited_at]] DESC, [[view_id]] ASC LIMIT {:kept}
			)
		`).Bind(params).Execute()
		return err
	})
	if err != nil {
		return pageVisitFailure(event, err)
	}
	return event.JSON(http.StatusOK, pageVisitWire{PageID: viewID, VisitedAt: now.UTC().Format(time.RFC3339Nano)})
}

// formVisitedAt is when a form's visit is kept as made: now, or for a form
// whose answers go in without names the start of the day, or just past the
// person's last visit to another form when that is later, so that their list
// still has the one opened last first.
func formVisitedAt(app core.App, userID, viewID string, now time.Time) (int64, error) {
	stored := struct {
		Unnamed   bool  `db:"unnamed"`
		LastOther int64 `db:"last_other"`
	}{}
	err := app.DB().NewQuery(`
		SELECT COALESCE(json_extract([[config]], '$.leafenFormAudience') = {:web}, 0)
				OR COALESCE(json_extract([[config]], '$.leafenForm.anonymous'), 0) AS [[unnamed]],
			COALESCE((SELECT MAX([[visited_at]]) FROM {{leafen_form_visits}}
				WHERE [[owner_id]] = {:ownerId} AND [[view_id]] <> {:viewId}), 0) AS [[last_other]]
		FROM {{leafen_database_views}} WHERE [[id]] = {:viewId}
	`).Bind(dbx.Params{"web": formAudienceWeb, "ownerId": userID, "viewId": viewID}).One(&stored)
	if err != nil || !stored.Unnamed {
		return now.UnixMilli(), err
	}
	return max(now.UTC().Truncate(24*time.Hour).UnixMilli(), stored.LastOther+1), nil
}

// readOpenedFormViews lists the forms of the workspace the reader opened, the
// latest first, as many as limit of those keep admits: a form view whose
// database is out of the trash, read where it is now.
func readOpenedFormViews(
	app core.App, userID, ownerID, workspaceID string, limit int, keep func(*formViewPickerCandidate) (bool, error),
) ([]formViewPickerCandidate, error) {
	candidates := []formViewPickerCandidate{}
	if err := app.DB().NewQuery(`
		SELECT [[view]].[[id]], ` + formViewPickerNameSQL + ` AS [[name]], [[view]].[[data_source_id]], [[view]].[[page_id]], [[view]].[[updated]]
		FROM {{leafen_form_visits}} AS [[visit]]
		CROSS JOIN {{leafen_database_views}} AS [[view]] ON [[view]].[[id]] = [[visit]].[[view_id]]
		WHERE [[visit]].[[owner_id]] = {:userId} AND [[view]].[[owner]] = {:owner} AND [[view]].[[workspace_id]] = {:workspaceId}
			AND [[view]].[[type]] = 'form' AND ` + databaseSourceNotTrashedSQL("[[view]].[[data_source_id]]") + `
		ORDER BY [[visit]].[[visited_at]] DESC, [[visit]].[[view_id]] ASC
		LIMIT {:kept}
	`).Bind(dbx.Params{"userId": userID, "owner": ownerID, "workspaceId": workspaceID, "kept": pageVisitsKept}).All(&candidates); err != nil {
		return nil, err
	}
	found := []formViewPickerCandidate{}
	for index := range candidates {
		if len(found) == limit {
			break
		}
		kept, err := keep(&candidates[index])
		if err != nil {
			return nil, err
		}
		if kept {
			found = append(found, candidates[index])
		}
	}
	return found, nil
}
