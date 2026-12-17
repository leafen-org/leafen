package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What going to the trash takes along with a database item, which its page
// says before it goes: every sub-item under it, however deep, not in the
// trash yet (database_row_trash.go) — for one who changes the item by its own
// share alone, those of them they may change (database_row_trash_by_share.go).
// Counting them walks all that is under the item, so the item's page says
// only that it holds some, and they are counted as they are asked of.

// databaseRowHoldsSubitems is whether an item out of the trash holds
// sub-items, those in the trash too.
func databaseRowHoldsSubitems(authority databaseRowPageAuthority) bool {
	return authority.SubitemChildCount > 0 && authority.TrashedAt == 0 && !authority.Template
}

// readDatabaseRowTrashAlong answers how many sub-items would go to the trash
// with an item were the person to move it there now.
func readDatabaseRowTrashAlong(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	rowID := strings.TrimSpace(event.Request.PathValue("rowId"))
	response := databaseRowPageTrashAlongResponse{RowID: rowID}
	err := runReadSnapshot(event.Request.Context(), event.App, func(app core.App) error {
		authority, sourceInTrash, err := authorizeDatabaseRowPageRead(app, user.Id, rowID)
		if err != nil || sourceInTrash {
			return err
		}
		response.Subitems, err = databaseRowTrashAlong(app, user.Id, authority)
		return err
	})
	if errors.Is(err, errDatabaseRowPageNotFound) {
		return apiError(event, http.StatusNotFound, errorCodeDatabaseRowPageNotFound, "Database row not found.")
	}
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeDatabaseRowPageFailed,
			"Couldn't count what goes to the trash with the database row.", "database_row_page", "trash-along",
			errorCodeDatabaseRowPageFailed, err,
		)
	}
	return event.JSON(http.StatusOK, response)
}

// databaseRowTrashAlong counts the sub-items that would go to the trash with
// the item were its reader to move it there now: none for an item in the
// trash, a template, or a reader who may not change it.
func databaseRowTrashAlong(app core.App, principalID string, authority databaseRowPageAuthority) (int, error) {
	if !databaseRowHoldsSubitems(authority) {
		return 0, nil
	}
	_, byOwnShare, err := authorizeRowChange(app, principalID, authority, permissionWorkspaceWrite)
	if isPermissionDenied(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var tree []databaseRowTreeRow
	if byOwnShare {
		tree, err = databaseRowTreeChangeableBy(app, principalID, authority)
	} else {
		tree, err = databaseRowTreeRows(app, authority, false)
	}
	if err != nil || len(tree) < 2 {
		return 0, err
	}
	ids := make([]string, 0, len(tree)-1)
	for _, row := range tree[1:] {
		ids = append(ids, row.ID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return 0, err
	}
	along := 0
	err = app.DB().NewQuery(`SELECT COUNT(*) FROM json_each({:ids}) AS [[sub]]
		WHERE ` + databaseRowNotTrashedSQL("[[sub]].[[value]]")).
		Bind(dbx.Params{"ids": string(encoded)}).Row(&along)
	return along, err
}
