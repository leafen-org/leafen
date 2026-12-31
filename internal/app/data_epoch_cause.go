package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Why the server's data took a new epoch, and when (data_epoch.go), for the
// question a device asks once its copies are from before
// (ServerRestoredDialog.tsx): a backup restored here or by the command line,
// a restore taken back, a standby or replica that took the data over,
// another server's data brought in, or the server reset to an empty one. A device that was away sees what happened
// and when, rather than that one of them did. A signed-in person reads it;
// the health answer, open to anyone, keeps the epoch alone.

const (
	dataEpochChangePath = "/data-epoch"

	errorCodeDataEpochChangeFailed = "LEAFEN_DATA_EPOCH_CHANGE_FAILED"

	dataEpochCauseRestore  = "restore"
	dataEpochCauseUndo     = "undo"
	dataEpochCauseTakeover = "takeover"
	dataEpochCauseMove     = "move"
	dataEpochCauseReset    = "reset"
)

type dataEpochChangeResponse struct {
	Epoch string `json:"epoch"`
	// ChangedAt is when it took the epoch, in Unix milliseconds.
	ChangedAt int64 `json:"changedAt"`
	// Cause is why: restore, undo, takeover, move or reset; "" for one noted
	// before causes were, or a new server's first.
	Cause string `json:"cause"`
	// Page is what the page asked about is to the person since then: open,
	// taken or closed (data_epoch_page.go).
	Page string `json:"page,omitempty"`
}

// dataEpochCauseOf is why a start renews the epoch: the restore it applied,
// as its note says, or one the command line made, as the note it left (made).
func dataEpochCauseOf(dataDir string, applied bool, waiting *pendingRestore, made restoreEpochMarker) string {
	switch {
	case !applied && made.TakesOver:
		return dataEpochCauseTakeover
	case !applied || waiting == nil:
		return dataEpochCauseRestore
	case waiting.Kind == restoreKindUndo:
		return dataEpochCauseUndo
	case waiting.Kind == restoreKindReset:
		return dataEpochCauseReset
	case waiting.TakesOver:
		return dataEpochCauseTakeover
	}
	// Data moved in leaves its note with the restore that brings it (server_move_in.go).
	if moved := readServerMovedIn(dataDir); moved != nil && moved.At == waiting.RequestedAt {
		return dataEpochCauseMove
	}
	return dataEpochCauseRestore
}

func readDataEpochChange(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	response := dataEpochChangeResponse{}
	found, err := queryRow(event.App.DB().NewQuery(`SELECT [[epoch]], [[changed_at]], [[cause]] FROM {{leafen_data_epoch}} WHERE [[id]] = 'current'`),
		&response.Epoch, &response.ChangedAt, &response.Cause)
	if err == nil && !found {
		err = errors.New("the data epoch's row is missing")
	}
	if pageID := event.Request.URL.Query().Get("page"); err == nil && pageID != "" {
		if len(pageID) > maxWorkspacePermissionIdentifierLength {
			return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "The page ID is invalid.")
		}
		// It is asked for the copies a person's device keeps. A key has none,
		// and may be limited to workspaces the page isn't in.
		if _, key := userKeyOf(event); key {
			return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "Only Leafen’s own screen asks about a page here. Read the page itself instead.")
		}
		response.Page, err = dataEpochPageFor(event.App, user.Id, pageID, response.ChangedAt)
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeDataEpochChangeFailed, "Couldn't read when the server's data changed.", err)
	}
	return event.JSON(http.StatusOK, response)
}

// ensureNativeDataEpochCauseSchema is migration 902: the epoch keeps why it
// was taken.
func ensureNativeDataEpochCauseSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_data_epoch}} ADD COLUMN [[cause]] TEXT NOT NULL DEFAULT ''
		CHECK ([[cause]] IN ('', 'restore', 'undo', 'takeover', 'move'))`).Execute(); err != nil {
		return err
	}
	return validateNativeDataEpochCauseSchema(app)
}

func validateNativeDataEpochCauseSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_data_epoch')
		WHERE [[name]] = 'cause' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
