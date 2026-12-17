package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func registerMyTaskViewRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+databaseMyTaskViewsReadPath, readMyTaskViewsRoute)
	event.Router.PUT(apiRoot+databaseMyTaskViewsSavePath, saveMyTaskViewsRoute).Bind(requestBodyLimit(databaseMyTaskViewsMaxBytes))
}

// errMyTaskViewsChanged is a save over views read before another one changed them.
var errMyTaskViewsChanged = errors.New("my tasks' views changed since they were read")

// myTaskViewsAnswer is "내 작업"'s views as they are kept, and which save of
// them they are: 0 for none saved.
type myTaskViewsAnswer struct {
	Views    json.RawMessage `json:"views"`
	Revision int64           `json:"revision"`
}

// myTaskViewsSaved says which save the views kept now are.
type myTaskViewsSaved struct {
	Revision int64 `json:"revision"`
}

// myTaskViewsInput is the views to keep, and the revision those they were
// changed from were read at, left out by one that keeps its own whatever is there.
type myTaskViewsInput struct {
	Views    []json.RawMessage `json:"views"`
	Revision *int64            `json:"revision"`
}

// "내 작업"'s views are its person's own, as the page is theirs.
func readMyTaskViewsRoute(event *core.RequestEvent) error {
	user, workspace, ok, err := myTaskWorkspace(event)
	if !ok {
		return err
	}
	answer, err := storedMyTaskViews(event.App, user.Id, workspace.WorkspaceID)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeGraphReadFailed, "Couldn't load the views.", err)
	}
	return event.JSON(http.StatusOK, answer)
}

// storedMyTaskViews reads a person's views as they are kept. When each was
// saved is which save it is: a save's time is always past the one before it.
func storedMyTaskViews(app core.App, ownerID, workspaceID string) (myTaskViewsAnswer, error) {
	stored, revision := "[]", int64(0)
	err := app.DB().NewQuery(`SELECT [[views]], [[updated_at]] FROM {{leafen_my_task_views}} WHERE [[owner_id]] = {:owner} AND [[workspace_id]] = {:workspace}`).
		Bind(dbx.Params{"owner": ownerID, "workspace": workspaceID}).Row(&stored, &revision)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return myTaskViewsAnswer{}, err
	}
	return myTaskViewsAnswer{Views: json.RawMessage(stored), Revision: revision}, nil
}

// saveMyTaskViewsRoute keeps the views given in place of those kept, what the
// page keeps for itself going on with them (withMyTaskPageKept). Given
// the revision they were read at, it refuses them once another save came
// between: they would take away what that one made (a view made in another
// tab, every view saved where the person's were never read).
func saveMyTaskViewsRoute(event *core.RequestEvent) error {
	user, workspace, ok, err := myTaskWorkspace(event)
	if !ok {
		return err
	}
	var input myTaskViewsInput
	if err := event.BindBody(&input); err != nil || len(input.Views) == 0 || len(input.Views) > databaseMyTaskMaxViews {
		return apiError(event, http.StatusBadRequest, errorCodeDatabaseToolbarConfigInvalid, refusalMessage("Check the views.",
			firstNonempty(requestBodyProblem("list of views", err), workspaceImportListProblem("views", len(input.Views), databaseMyTaskMaxViews))))
	}
	for index, view := range input.Views {
		if !validMyTaskView(view) {
			return apiError(event, http.StatusBadRequest, errorCodeDatabaseToolbarConfigInvalid, refusalMessage("Check the views.",
				fmt.Sprintf(`views[%d] is {"id", "type", "config"}, id and type not empty, at most %s`, index, requestByteSize(databaseMyTaskViewMaxBytes))))
		}
	}
	if cover := myTaskViewsCover(input.Views); utf8.RuneCountInString(cover.Cover) > maxPageCoverRunes || cover.Position < 0 || cover.Position > 100 {
		return apiError(event, http.StatusBadRequest, errorCodeDatabaseToolbarConfigInvalid, refusalMessage("Check the cover.",
			fmt.Sprintf("the first view's config keeps a cover of up to %d characters and its place from 0 to 100", maxPageCoverRunes)))
	}
	revision := int64(0)
	err = event.App.RunInTransaction(func(txApp core.App) error {
		kept, err := storedMyTaskViews(txApp, user.Id, workspace.WorkspaceID)
		if err != nil {
			return err
		}
		if input.Revision != nil && *input.Revision != kept.Revision {
			return errMyTaskViewsChanged
		}
		revision = max(time.Now().UnixMilli(), kept.Revision+1)
		keptViews := []json.RawMessage{}
		_ = json.Unmarshal(kept.Views, &keptViews)
		views, err := withMyTaskPageKept(keptViews, input.Views)
		if err != nil {
			return err
		}
		encoded, err := json.Marshal(views)
		if err != nil {
			return err
		}
		shown, err := storedMyTaskCover(txApp, user.Id, workspace.WorkspaceID)
		if err != nil {
			return err
		}
		cover := myTaskViewsCover(views)
		if err := checkMyTaskCoverChange(txApp, user.Id, workspace.WorkspaceID, shown, cover); err != nil {
			return err
		}
		if _, err := txApp.DB().NewQuery(`INSERT INTO {{leafen_my_task_views}} ([[owner_id]], [[workspace_id]], [[views]], [[updated_at]])
			VALUES ({:owner}, {:workspace}, {:views}, {:now})
			ON CONFLICT ([[owner_id]], [[workspace_id]]) DO UPDATE SET [[views]] = excluded.[[views]], [[updated_at]] = excluded.[[updated_at]]`).
			Bind(dbx.Params{"owner": user.Id, "workspace": workspace.WorkspaceID, "views": string(encoded), "now": revision}).Execute(); err != nil {
			return err
		}
		// The file the cover shows now is kept, and the one it showed before let go.
		if shown.Cover == cover.Cover {
			return nil
		}
		return settlePersonCoverFiles(txApp, workspace.WorkspaceID, shown.Cover, cover.Cover)
	})
	if errors.Is(err, errMyTaskViewsChanged) {
		return apiError(event, http.StatusConflict, errorCodeDatabaseToolbarConfigRevisionChanged, "The views changed since they were read. Read them again.")
	}
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeGraphReadFailed, "Couldn't save the views.",
			"my_task_views", "save", errorCodeGraphReadFailed, err)
	}
	return event.JSON(http.StatusOK, myTaskViewsSaved{Revision: revision})
}

// validMyTaskView takes a view that says which view it is, its settings of a
// bounded size. Its order of tasks (rowPlaces, or rowOrder as kept before)
// is apart from them, bounded with every view's by the request: an order
// counted among the settings cut a view's order past about 900 tasks
// (2026-11-24).
func validMyTaskView(raw json.RawMessage) bool {
	view := struct {
		ID     string                     `json:"id"`
		Type   string                     `json:"type"`
		Config map[string]json.RawMessage `json:"config"`
	}{}
	if json.Unmarshal(raw, &view) != nil || view.ID == "" || view.Type == "" {
		return false
	}
	return len(raw)-len(view.Config["rowPlaces"])-len(view.Config["rowOrder"]) <= databaseMyTaskViewMaxBytes
}
