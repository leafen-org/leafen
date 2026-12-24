package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Restoring a conversion changes the property back to its original type and
// settings. That change starts a reverse conversion linked to the undone one,
// which reads each cell from the value it keeps through changes of type
// (database_property_conversion_stored.go): a cell still holding what the
// conversion produced gets its original value back, an edited cell converts
// back from its own value, and a cell the conversion cleared is filled again.

var errDatabasePropertyConversionNotRestorable = errors.New("database property conversion is not restorable")

// markDatabasePropertyConversionReturn finds the conversion that took a
// property from the type it is changed back to: walking its conversions from
// the newest, each converted to the type the one after it converted from, and
// each is finished and still kept. A conversion that restored an earlier one,
// by an undo or a change back, is passed over with all it undid, which left
// the type as it was. The newest one, though — a redo, or the type chosen
// again — and one changed back by hand are themselves returned to: their
// type's settings stay (text made a select, changed back to text by hand,
// then a multi-select, a number and a select again keeps the first select's
// options ahead of the new ones, where an undo of that first select leaves
// them in the rows' order). It
// marks the one found restored, as an undo of it would be, so it is neither
// undone nor returned to again.
func markDatabasePropertyConversionReturn(
	app core.App, propertyID, currentType, nextType string,
) (storedDatabasePropertyConversion, bool, error) {
	rows, err := app.DB().NewQuery(`
		SELECT [[conversion]].[[id]],[[conversion]].[[owner]],[[conversion]].[[workspace_id]],[[conversion]].[[page_id]],
			[[conversion]].[[data_source_id]],[[conversion]].[[property_id]],[[conversion]].[[actor_id]],
			[[conversion]].[[from_type]],[[conversion]].[[from_config]],[[conversion]].[[to_type]],[[conversion]].[[status]],
			[[conversion]].[[processed]],[[conversion]].[[restore_of]],[[conversion]].[[expires_at]],
			COALESCE([[undone]].[[undone_by_undo]], 0) AS [[undoes]]
		FROM {{leafen_database_property_conversions}} AS [[conversion]]
		LEFT JOIN {{leafen_database_property_conversions}} AS [[undone]] ON [[undone]].[[id]] = [[conversion]].[[restore_of]]
		WHERE [[conversion]].[[property_id]]={:propertyId}
		ORDER BY [[conversion]].[[created_at]] DESC,[[conversion]].[[id]] DESC`,
	).Bind(dbx.Params{"propertyId": propertyID}).Rows()
	if err != nil {
		return storedDatabasePropertyConversion{}, false, err
	}
	now, expect, passing, newest := time.Now().UTC().UnixMilli(), currentType, "", true
	found, returned := false, storedDatabasePropertyConversion{}
	for rows.Next() {
		row := struct {
			storedDatabasePropertyConversion
			ExpiresAt sql.NullInt64 `db:"expires_at"`
			Undoes    bool          `db:"undoes"`
		}{}
		if err := rows.ScanStruct(&row); err != nil {
			_ = rows.Close()
			return storedDatabasePropertyConversion{}, false, err
		}
		if passing != "" {
			if row.ID == passing {
				passing = ""
			}
			continue
		}
		if row.Status != databasePropertyConversionCompleted || !row.ExpiresAt.Valid || row.ExpiresAt.Int64 <= now || row.ToType != expect {
			break
		}
		// An undo behind later changes is passed over with what it undid.
		if row.RestoreOf.Valid && row.Undoes && !newest {
			passing = row.RestoreOf.String
			continue
		}
		newest = false
		if row.FromType == nextType {
			found, returned = true, row.storedDatabasePropertyConversion
			break
		}
		if row.RestoreOf.Valid {
			passing = row.RestoreOf.String
			continue
		}
		expect = row.FromType
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil || !found {
		return storedDatabasePropertyConversion{}, false, err
	}
	result, err := app.DB().NewQuery(`UPDATE {{leafen_database_property_conversions}} SET [[status]]='restored'
		WHERE [[id]]={:id} AND [[status]]='completed'`).Bind(dbx.Params{"id": returned.ID}).Execute()
	if err := requireDatabaseMutationJobUpdate(result, err); err != nil {
		return storedDatabasePropertyConversion{}, false, err
	}
	return returned, true, nil
}

func databasePropertyConversionSameJSON(left, right json.RawMessage) bool {
	var a, b any
	if json.Unmarshal(left, &a) != nil || json.Unmarshal(right, &b) != nil {
		return false
	}
	encodedA, errA := json.Marshal(a)
	encodedB, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(encodedA, encodedB)
}

// latestDatabasePropertyConversion is the property's most recent conversion
// that is still running or still restorable.
func latestDatabasePropertyConversion(app core.App, pageID, propertyID string) (storedDatabasePropertyConversion, int64, int64, error) {
	row := struct {
		storedDatabasePropertyConversion
		CreatedAt int64         `db:"created_at"`
		ExpiresAt sql.NullInt64 `db:"expires_at"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[owner]],[[workspace_id]],[[page_id]],[[data_source_id]],[[property_id]],[[actor_id]],
			[[from_type]],[[from_config]],[[to_type]],[[status]],[[processed]],[[restore_of]],[[created_at]],[[expires_at]]
		FROM {{leafen_database_property_conversions}}
		WHERE [[page_id]]={:pageId} AND [[property_id]]={:propertyId}
			AND ([[status]]='pending' OR ([[status]]='completed' AND [[expires_at]]>{:now}))
		ORDER BY [[created_at]] DESC,[[id]] DESC LIMIT 1`,
	).Bind(dbx.Params{"pageId": pageID, "propertyId": propertyID, "now": time.Now().UTC().UnixMilli()}).One(&row)
	return row.storedDatabasePropertyConversion, row.CreatedAt, row.ExpiresAt.Int64, err
}

// undoableDatabasePropertyConversion finds the conversion an undo asks to
// take back: the property's newest, or one before it reached by passing over
// the changes back since, each with all it undid, as each ⌘Z in turn takes
// one change of a run of them back (text made a multi-select, a number and
// a select comes back one step at a time to text, and the first undo's own
// change back is then the newest). A conversion
// still running is the one found, to be refused until it ends; one taken
// back already, or no longer kept, is none.
func undoableDatabasePropertyConversion(app core.App, pageID, propertyID, conversionID string) (storedDatabasePropertyConversion, error) {
	rows, err := app.DB().NewQuery(`
		SELECT [[id]],[[owner]],[[workspace_id]],[[page_id]],[[data_source_id]],[[property_id]],[[actor_id]],
			[[from_type]],[[from_config]],[[to_type]],[[status]],[[processed]],[[restore_of]],[[expires_at]]
		FROM {{leafen_database_property_conversions}}
		WHERE [[page_id]]={:pageId} AND [[property_id]]={:propertyId}
		ORDER BY [[created_at]] DESC,[[id]] DESC`,
	).Bind(dbx.Params{"pageId": pageID, "propertyId": propertyID}).Rows()
	if err != nil {
		return storedDatabasePropertyConversion{}, err
	}
	now, passing := time.Now().UTC().UnixMilli(), ""
	found := storedDatabasePropertyConversion{}
	for rows.Next() {
		row := struct {
			storedDatabasePropertyConversion
			ExpiresAt sql.NullInt64 `db:"expires_at"`
		}{}
		if err := rows.ScanStruct(&row); err != nil {
			_ = rows.Close()
			return storedDatabasePropertyConversion{}, err
		}
		if passing != "" {
			if row.ID == passing {
				passing = ""
			}
			continue
		}
		if row.Status == databasePropertyConversionPending {
			found = row.storedDatabasePropertyConversion
			break
		}
		if row.ID == conversionID {
			if row.Status == databasePropertyConversionCompleted && row.ExpiresAt.Valid && row.ExpiresAt.Int64 > now {
				found = row.storedDatabasePropertyConversion
			}
			break
		}
		if !row.RestoreOf.Valid {
			break
		}
		passing = row.RestoreOf.String
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return storedDatabasePropertyConversion{}, err
	}
	if found.ID == "" {
		return found, sql.ErrNoRows
	}
	return found, nil
}

func registerDatabasePropertyConversionRoutes(event *core.ServeEvent, ygo *pocketBaseYgoPersistence) {
	event.Router.GET(apiRoot+databasePropertyConversionReadPath, readDatabasePropertyConversion)
	event.Router.POST(apiRoot+databasePropertyConversionRestorePath, func(event *core.RequestEvent) error {
		return restoreDatabasePropertyConversion(event, ygo)
	}).Bind(requestBodyLimit(databasePropertyConversionMaxBodyBytes))
}

func databasePropertyConversionResponseFor(app core.App, pageID, propertyID string) (databasePropertyConversionResponse, error) {
	conversion, created, expires, err := latestDatabasePropertyConversion(app, pageID, propertyID)
	if errors.Is(err, sql.ErrNoRows) {
		return databasePropertyConversionResponse{}, nil
	}
	if err != nil {
		return databasePropertyConversionResponse{}, err
	}
	wire := &databasePropertyConversionWire{
		ID: conversion.ID, PropertyID: conversion.PropertyID, FromType: conversion.FromType, ToType: conversion.ToType,
		Status: conversion.Status, Processed: conversion.Processed, CreatedAt: created,
	}
	if conversion.Status == databasePropertyConversionCompleted {
		wire.ExpiresAt = &expires
	}
	return databasePropertyConversionResponse{Conversion: wire}, nil
}

func readDatabasePropertyConversion(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	propertyID := strings.TrimSpace(event.Request.PathValue("propertyId"))
	if _, err := authorizePage(event.App, user.Id, pageID, permissionWorkspaceRead); storageFailure(err) {
		return err
	} else if err != nil || propertyID == "" {
		return apiError(event, http.StatusNotFound, errorCodeDatabasePropertyConversionNotFound, "Property not found.")
	}
	response, err := databasePropertyConversionResponseFor(event.App, pageID, propertyID)
	if err != nil {
		return apiErrorWithCause(event, http.StatusServiceUnavailable, errorCodeDatabasePropertyConversionInvalid,
			"Couldn't read the property type conversion record.", "database_property_conversion", "read", errorCodeDatabasePropertyConversionInvalid, err)
	}
	return event.JSON(http.StatusOK, response)
}

func restoreDatabasePropertyConversion(event *core.RequestEvent, ygo *pocketBaseYgoPersistence) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	propertyID := strings.TrimSpace(event.Request.PathValue("propertyId"))
	input := struct {
		ConversionID string `json:"conversionId"`
	}{}
	if err := event.BindBody(&input); err != nil || strings.TrimSpace(input.ConversionID) == "" || propertyID == "" {
		return apiError(event, http.StatusBadRequest, errorCodeDatabasePropertyConversionInvalid, refusalMessage("Check the conversion to undo.",
			firstNonempty(requestBodyProblem("conversion to undo", err), "conversionId is empty: the ID of the property's conversion, as the conversion's record reads it")))
	}
	conversion, err := undoableDatabasePropertyConversion(event.App, pageID, propertyID, strings.TrimSpace(input.ConversionID))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return answerDatabaseChangeRefused(event, func() error {
			return apiError(event, http.StatusNotFound, errorCodeDatabasePropertyConversionNotFound, "There's no conversion to undo.")
		})
	case err != nil:
		return apiErrorWithCause(event, http.StatusServiceUnavailable, errorCodeDatabasePropertyConversionInvalid,
			"Couldn't read the property type conversion record.", "database_property_conversion", "restore", errorCodeDatabasePropertyConversionInvalid, err)
	case conversion.Status == databasePropertyConversionPending:
		return apiError(event, http.StatusConflict, errorCodeDatabasePropertyConversionPending, "You can undo the conversion after it finishes.")
	}
	current := struct {
		Type     string `db:"type"`
		Name     string `db:"name"`
		Position string `db:"position"`
	}{}
	if found, err := queryOne(event.App.DB().NewQuery(`SELECT [[type]],[[name]],[[position]] FROM {{leafen_database_properties}}
		WHERE [[id]]={:id} AND [[page_id]]={:pageId}`).Bind(dbx.Params{"id": propertyID, "pageId": pageID}), &current); err != nil {
		return err
	} else if !found ||
		current.Type != conversion.ToType {
		return apiError(event, http.StatusNotFound, errorCodeDatabasePropertyConversionNotFound, "There's no conversion to undo.")
	}
	_, err = ygo.applyContentGraphMutationContext(event.Request.Context(), user.Id, pageID, graphMutationInput{
		MutationID: "property-conversion-restore:" + conversion.ID,
		Operations: []graphOperation{{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
			ID: propertyID, DataSourceID: conversion.DataSourceID, Type: conversion.FromType,
			Name: current.Name, Position: current.Position, Config: json.RawMessage(conversion.FromConfig),
		}}},
	}, contentGraphMutationHooks{
		EnforcePageLock: true,
		BeforeApply: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) error {
			// Undone by an undo, unlike a change back by hand (markDatabasePropertyConversionReturn).
			result, err := txApp.DB().NewQuery(`UPDATE {{leafen_database_property_conversions}} SET [[status]]='restored', [[undone_by_undo]]=1
				WHERE [[id]]={:id} AND [[status]]='completed'`).Bind(dbx.Params{"id": conversion.ID}).Execute()
			if err := requireDatabaseMutationJobUpdate(result, err); err != nil {
				return errors.Join(errDatabasePropertyConversionNotRestorable, err)
			}
			return nil
		},
	})
	if errors.Is(err, errDatabasePropertyConversionNotRestorable) {
		return apiError(event, http.StatusConflict, errorCodeDatabasePropertyConversionPending, "The conversion state changed. Try again.")
	}
	if err != nil {
		return writeGraphError(event, err, "property-conversion-restore", errorCodeGraphMutationFailed, "Couldn't revert the property type.")
	}
	response, err := databasePropertyConversionResponseFor(event.App, pageID, propertyID)
	if err != nil {
		return apiErrorWithCause(event, http.StatusServiceUnavailable, errorCodeDatabasePropertyConversionInvalid,
			"Couldn't read the property type conversion record.", "database_property_conversion", "restore-read", errorCodeDatabasePropertyConversionInvalid, err)
	}
	return event.JSON(http.StatusOK, response)
}
