package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
	"github.com/reearth/ygo/crdt"
)

const (
	databasePropertyConversionRunnerStoreKey = "leafenDatabasePropertyConversionRunner"
	databasePropertyConversionCellsPerTurn   = 64
	databasePropertyConversionFailureDelay   = 200 * time.Millisecond
)

var errDatabasePropertyConversionSettled = errors.New("database property conversion already settled")

type storedDatabasePropertyConversion struct {
	ID           string         `db:"id"`
	Owner        string         `db:"owner"`
	WorkspaceID  string         `db:"workspace_id"`
	PageID       string         `db:"page_id"`
	DataSourceID string         `db:"data_source_id"`
	PropertyID   string         `db:"property_id"`
	ActorID      string         `db:"actor_id"`
	FromType     string         `db:"from_type"`
	FromConfig   string         `db:"from_config"`
	ToType       string         `db:"to_type"`
	Status       string         `db:"status"`
	Processed    int            `db:"processed"`
	RestoreOf    sql.NullString `db:"restore_of"`
	// ListedOptions marks a conversion to a select or multi-select whose
	// options are those its request listed (database_property_conversion_listed.go).
	ListedOptions bool  `db:"listed_options"`
	CreatedAt     int64 `db:"created_at"`
	// Buttons is how far its buttons are (database_property_conversion_buttons.go).
	Buttons int `db:"buttons"`
	// NumberMarks is how a conversion to a number reads its cells' words
	// (database_property_conversion_numbers.go).
	NumberMarks string `db:"number_marks"`
}

const databasePropertyConversionSelect = `
	SELECT [[id]],[[owner]],[[workspace_id]],[[page_id]],[[data_source_id]],[[property_id]],[[actor_id]],
		[[from_type]],[[from_config]],[[to_type]],[[status]],[[processed]],[[restore_of]],[[listed_options]],[[number_marks]],[[created_at]],[[buttons]]
	FROM {{leafen_database_property_conversions}}`

// recordDatabasePropertyConversion starts a conversion when a property upsert
// changes the stored type to one that reads cells differently. It runs inside
// the graph mutation that changes the type. A change back to a type the
// property had returns that type's settings, which the property takes in
// place of those asked for, unless asAsked: then it keeps those asked for,
// as the API asks (a number made text and a number again with format
// percent, or none, is a percent, or a plain number; a formula takes its
// new expression, a status with none named the three default options), its
// cells still coming back. Made a select or multi-select
// asAsked, it keeps the options asked for and its cells read by them
// (database_property_conversion_listed.go).
func recordDatabasePropertyConversion(
	app core.App, owner, workspaceID, pageID, actorID string, property graphProperty, asAsked bool,
) (json.RawMessage, error) {
	stored, exists, err := loadDatabasePropertyRecord(app, pageID, property.ID)
	if err != nil || !exists {
		return nil, err
	}
	fromType, source := stored.Type, stored.DataSourceID
	// A sprint's own properties keep their type, and its relations stay two-way
	// to the same database.
	if source == property.DataSourceID {
		if kind, err := databaseSprintManagedProperty(app, source, property.ID); err != nil {
			return nil, err
		} else if kind != "" && fromType != "" && fromType != property.Type {
			return nil, graphInputError(errorCodeGraphInvalid, "This property belongs to the database's type, so its type can't change.")
		} else if (kind == databaseSprintManagedTaskSprint || kind == databaseSprintManagedSprintTasks) && len(property.Config) > 0 {
			next := map[string]any{}
			if json.Unmarshal(property.Config, &next) == nil &&
				(next["relatedPropertyId"] != stored.Config["relatedPropertyId"] || next["relationDatabaseId"] != stored.Config["relationDatabaseId"]) {
				return nil, errDatabaseSprintRelationPair
			}
		}
	}
	if fromType == "" || fromType == property.Type || source != property.DataSourceID {
		return nil, nil
	}
	if err := refuseKeptPropertyType(app, source, property.ID, fromType, property.Type); err != nil {
		return nil, err
	}
	if err := announceTemplateValuesTurned(app, pageID, source, property.ID); err != nil {
		return nil, err
	}
	if graphValueTypesShareRepresentation(fromType, property.Type) {
		if fromType == graphValueTypeStatus || property.Type == graphValueTypeStatus {
			return recordDatabaseOptionTypeChange(app, owner, workspaceID, pageID, actorID, stored, property, asAsked)
		}
		// Cells that mention something, or did, convert (database_property_text_mentions_change.go).
		if converts, err := databasePropertyTextMentionsConverted(app, owner, pageID, property.ID, fromType, property.Type); err != nil {
			return nil, err
		} else if !converts {
			// A URL, email or phone made text shows its value linked where it leads.
			if property.Type == graphValueTypeRichText {
				if err := linkDatabaseTemplateTexts(app, source, property.ID); err != nil {
					return nil, err
				}
				return nil, linkDatabaseTextCells(app, owner, pageID, property.ID)
			}
			return nil, nil
		}
	}
	if _, err := newDatabasePropertyConversion(fromType, property.Type, nil, nil, databasePropertyConversionNames{}); err != nil {
		// Title and place keep their own lifecycles.
		return nil, nil
	}
	var pending int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_property_conversions}}
		WHERE [[property_id]]={:propertyId} AND [[status]]='pending'`,
	).Bind(dbx.Params{"propertyId": property.ID}).Row(&pending); err != nil {
		return nil, err
	}
	if pending > 0 {
		return nil, graphConflictError(errorCodeGraphRevisionConflict, "The property type is being changed. Try again shortly.")
	}
	// A restore marks the conversion it undoes as restored first; link the
	// new conversion so its cells can take their original values back.
	restoreOf := sql.NullString{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_database_property_conversions}} AS [[restored]]
		WHERE [[property_id]]={:propertyId} AND [[status]]='restored' AND [[from_type]]={:toType} AND [[to_type]]={:fromType}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_property_conversions}} AS [[restoring]]
				WHERE [[restoring]].[[restore_of]]=[[restored]].[[id]])
		ORDER BY [[created_at]] DESC LIMIT 1`,
	).Bind(dbx.Params{"propertyId": property.ID, "fromType": fromType, "toType": property.Type}).Row(&restoreOf.String); err == nil {
		restoreOf.Valid = true
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	// A relation changes to another type, and comes back with its cells when
	// that is undone. Made a relation by hand, it points where it was just
	// chosen to point, never taken back with settings it had: its cells have
	// the links they had where that is the same database
	// (relationElsewhere), else those to what they name now
	// (databasePropertyConversion.RelationFrom).
	toRelation := property.Type == graphValueTypeRelation && !restoreOf.Valid
	listed := asAsked && databasePropertyConversionListsOptions(property.Type)
	// Changed back by hand to a type it had, the property takes back that
	// type's settings and the cells kept from then, a value kept through
	// changes of type (text to number to select and back gives the text back,
	// but where a cell was edited meanwhile; select to text and back its
	// options and their colors).
	var kept json.RawMessage
	if !restoreOf.Valid && !toRelation {
		returned, found, err := markDatabasePropertyConversionReturn(app, property.ID, fromType, property.Type)
		if err != nil {
			return nil, err
		}
		if found {
			restoreOf = sql.NullString{String: returned.ID, Valid: true}
			if !asAsked {
				kept = json.RawMessage(returned.FromConfig)
			}
		}
	}
	fromConfig, err := json.Marshal(stored.Config)
	if err != nil || string(fromConfig) == "null" {
		fromConfig = []byte("{}")
	}
	id := uuid.NewString()
	if _, err := app.DB().NewQuery(`INSERT INTO {{leafen_database_property_conversions}}
		([[id]],[[owner]],[[workspace_id]],[[page_id]],[[data_source_id]],[[property_id]],[[actor_id]],
		 [[from_type]],[[from_config]],[[to_type]],[[status]],[[created_at]],[[restore_of]],[[buttons]])
		VALUES ({:id},{:owner},{:workspaceId},{:pageId},{:dataSourceId},{:propertyId},{:actorId},
		 {:fromType},{:fromConfig},{:toType},'pending',{:now},{:restoreOf},{:buttons})`,
	).Bind(dbx.Params{
		"id": id, "owner": owner, "workspaceId": workspaceID, "pageId": pageID,
		"dataSourceId": property.DataSourceID, "propertyId": property.ID, "actorId": actorID,
		"fromType": fromType, "fromConfig": string(fromConfig), "toType": property.Type,
		"now": time.Now().UTC().UnixMilli(), "restoreOf": restoreOf, "buttons": conversionButtonsWait,
	}).Execute(); err != nil {
		return nil, err
	}
	if listed {
		if err := markDatabasePropertyConversionListed(app, id); err != nil {
			return nil, err
		}
	}
	notifyDatabasePropertyConversionAfterCommit(app)
	if err := settleDatabasePropertyConversionNumbers(app, id); err != nil {
		return nil, err
	}
	if kept == nil && property.Type == graphValueTypeStatus {
		// Made a status, it takes a status's groups and options, which its
		// cells are then read by (databaseStatusConfigMadeFrom).
		if kept, err = databaseStatusConfigMadeFrom(fromType, property.Config, newStatusWords(app, actorID)); err != nil {
			return nil, err
		}
	}
	settings := kept
	if settings == nil {
		settings = property.Config
	}
	made, err := readDatabasePropertyConversionColumn(app, id, settings)
	if err != nil || made != nil {
		return made, err
	}
	return kept, nil
}

// pendingDatabasePropertyConversions lists the properties this mutation
// upserted that still convert cells, so the editor can wait and reread them,
// and keeps in relations the conversions it just recorded of relations among
// them made another type, whose cells losing their links are counted once
// the change is made (databaseRelationsEmptied).
func pendingDatabasePropertyConversions(app core.App, pageID string, operations []graphOperation, relations *[]string) ([]string, error) {
	*relations = nil
	ids := []string{}
	for _, operation := range operations {
		if operation.Kind == graphOperationKindUpsertProperty && operation.Property != nil {
			ids = append(ids, operation.Property.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	pending := []string{}
	err = app.DB().NewQuery(`SELECT DISTINCT [[property_id]] FROM {{leafen_database_property_conversions}}
		WHERE [[page_id]]={:pageId} AND [[status]]='pending'
			AND [[property_id]] IN (SELECT [[value]] FROM json_each({:ids}))
		ORDER BY [[property_id]]`).Bind(dbx.Params{"pageId": pageID, "ids": string(encoded)}).Column(&pending)
	if err != nil || len(pending) == 0 {
		return nil, err
	}
	*relations, err = databaseRelationConversionsRecorded(app, pageID, string(encoded))
	return pending, err
}

type databasePropertyConversionCell struct {
	RowID string `db:"row_id"`
	Type  string `db:"type"`
	Value string `db:"value"`
	// Spans are what a text cell is made of: its marks, links and mentions.
	Spans string `db:"spans"`
}

type databasePropertyConversionTurn struct {
	conversion storedDatabasePropertyConversion
	// after is the last row the turns before read (databasePropertyConversionReadTo).
	after     string
	originals []databasePropertyConversionCell
	cleared   []databaseMutationCell
	complete  bool
	// refilled are rows with no value now that a conversion before kept a
	// value of; stored is the value each cell reads from, by the conversions
	// before this one (database_property_conversion_stored.go).
	refilled []databasePropertyConversionCell
	stored   map[string]databasePropertyConversionStored
	history  databasePropertyConversionHistory
	// linked are the links each cell of a property made a relation last had
	// (settleDatabasePropertyConversionLinks).
	linked map[string]databasePropertyConversionStored
	// produced is what this turn leaves in each cell, kept for the
	// conversions after it, and producedSpans what its text is made of
	// (databasePropertyConversionReader.read).
	produced      map[string]json.RawMessage
	producedSpans map[string][]graphTextSpan
}

// advanceDatabasePropertyConversion converts one bounded batch of cells in a
// graph mutation, clearing cells the target type cannot read and keeping each
// original cell for recovery.
func (p *pocketBaseYgoPersistence) advanceDatabasePropertyConversion(ctx context.Context, id string) error {
	conversion, err := loadDatabasePropertyConversion(p.app, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && conversion.Status != databasePropertyConversionPending {
		return nil
	}
	if err != nil {
		return err
	}
	turn := databasePropertyConversionTurn{}
	_, err = p.applyContentGraphMutationContext(ctx, conversion.ActorID, conversion.PageID, graphMutationInput{
		MutationID: fmt.Sprintf("property-conversion:%s:%d", conversion.ID, conversion.Processed),
	}, contentGraphMutationHooks{
		SuppressAutomationEvents: true, PreserveRowEditStamps: true, KeepTrashedRowsInStep: true,
		Authorize: func(txApp core.App) (pageAuthorization, error) {
			workspace, err := txApp.FindRecordById(workspacesCollection, conversion.WorkspaceID)
			if err != nil {
				return pageAuthorization{}, err
			}
			if err := openBesideHeldDatabaseOf(txApp, conversion.PageID, conversion.DataSourceID); err != nil {
				return pageAuthorization{}, err
			}
			return systemJobSubjectFor(workspace).authorizePageBody(txApp, conversion.PageID, permissionWorkspaceWrite)
		},
		PrepareInput: func(txApp core.App, _ pageAuthorization, doc *crdt.Doc, input graphMutationInput) (graphMutationInput, error) {
			var err error
			turn, err = planDatabasePropertyConversionTurn(txApp, conversion.ID)
			if err != nil {
				return input, err
			}
			input.Operations, err = databasePropertyConversionOperations(txApp, &turn)
			return input, err
		},
		AfterApply: func(txApp core.App, _ pageAuthorization, doc *crdt.Doc) error {
			return settleDatabasePropertyConversionTurn(txApp, turn)
		},
		// The turn's record of what it read changes nothing of the page's
		// graph its rows don't, so its change names them: a page reading the
		// database, its own or one with a view linked to it, reads those rows
		// again, not its whole graph each turn (a view linked to 20,000 rows
		// saw the end some 5–25 seconds late on a NAS-class server). A cell
		// it converts to nothing is let go of beside its rows, and has it
		// read whole.
		StepsChangeGraph: func() bool { return len(turn.cleared) > 0 },
	})
	if errors.Is(err, errDatabasePropertyConversionSettled) {
		// The property changed under the conversion; stop converting and keep
		// what was recorded for recovery.
		now := time.Now().UTC()
		_, err = p.app.DB().NewQuery(`UPDATE {{leafen_database_property_conversions}}
			SET [[status]]='completed',[[completed_at]]={:now},[[expires_at]]={:expires}
			WHERE [[id]]={:id} AND [[status]]='pending'`).Bind(dbx.Params{
			"id": conversion.ID, "now": now.UnixMilli(), "expires": now.Add(recoverableBlockTrashRetention).UnixMilli(),
		}).Execute()
		notifyDatabaseUniqueIDRunnerAfterCommit(p.app)
	}
	return err
}

func loadDatabasePropertyConversion(app core.App, id string) (storedDatabasePropertyConversion, error) {
	conversion := storedDatabasePropertyConversion{}
	err := app.DB().NewQuery(databasePropertyConversionSelect + ` WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": id}).One(&conversion)
	return conversion, err
}

func planDatabasePropertyConversionTurn(app core.App, id string) (databasePropertyConversionTurn, error) {
	conversion, err := loadDatabasePropertyConversion(app, id)
	if err != nil || conversion.Status != databasePropertyConversionPending {
		return databasePropertyConversionTurn{}, errors.Join(errDatabasePropertyConversionSettled, err)
	}
	current, exists, err := loadDatabasePropertyRecord(app, conversion.PageID, conversion.PropertyID)
	if err != nil {
		return databasePropertyConversionTurn{}, err
	}
	if !exists || current.Type != conversion.ToType {
		return databasePropertyConversionTurn{}, errDatabasePropertyConversionSettled
	}
	// A turn goes on after the last row the turns before it read: read from
	// the first row, each turn of a big database went again through every
	// cell converted so far.
	after, err := databasePropertyConversionReadTo(app, conversion.ID)
	if err != nil {
		return databasePropertyConversionTurn{}, err
	}
	history, err := loadDatabasePropertyConversionHistory(app, conversion)
	if err != nil {
		return databasePropertyConversionTurn{}, err
	}
	return planDatabasePropertyConversionCells(app, history, after, databasePropertyConversionCellsPerTurn)
}

// planDatabasePropertyConversionCells is a turn over a conversion's first
// cells after a row, limit of them at most, with the value each reads from.
func planDatabasePropertyConversionCells(
	app core.App, history databasePropertyConversionHistory, after string, limit int,
) (databasePropertyConversionTurn, error) {
	conversion := history.conversion
	turn := databasePropertyConversionTurn{conversion: conversion, history: history, after: after}
	// A change in place left each cell the type it was written as: a text
	// cell under a URL converts as the URL's (databasePropertyTypesStoredAlike).
	// Cells are read by their rows' ids
	// (databasePropertyConversionTurn.cells).
	types, narrowed, err := databasePropertyConversionCellsSQL(conversion)
	if err != nil {
		return turn, err
	}
	if err := app.DB().NewQuery(`SELECT [[cell]].[[row_id]],[[cell]].[[type]],[[cell]].[[value]],[[cell]].[[spans]]
		FROM {{leafen_database_row_values}} AS [[cell]]
		WHERE [[cell]].[[owner]]={:owner} AND [[cell]].[[page_id]]={:pageId} AND [[cell]].[[property_id]]={:propertyId}
			AND [[cell]].[[row_id]]>{:after}
			AND [[cell]].[[type]] IN (SELECT [[value]] FROM json_each({:fromTypes}))` + narrowed + `
		ORDER BY [[cell]].[[row_id]] LIMIT {:limit}`,
	).Bind(dbx.Params{
		"owner": conversion.Owner, "pageId": conversion.PageID, "propertyId": conversion.PropertyID,
		"after": turn.after, "fromTypes": types, "limit": limit,
	}).All(&turn.originals); err != nil {
		return turn, err
	}
	return planDatabasePropertyConversionStored(app, turn, limit)
}

// databasePropertyConversionReadTo is the last row, in their order, whose
// cell a conversion's turns read, "" before its first: each turn keeps every
// cell it read (settleDatabasePropertyConversionTurn), and a cell it
// converted is no longer of the type converted from, nor is one written
// since, which takes the property's type.
func databasePropertyConversionReadTo(app core.App, id string) (string, error) {
	last := ""
	err := app.DB().NewQuery(`SELECT COALESCE(MAX([[row_id]]), '') FROM {{leafen_database_property_conversion_cells}}
		WHERE [[conversion_id]]={:id}`).Bind(dbx.Params{"id": id}).Row(&last)
	return last, err
}

// databasePropertyConversionTurnCell is a cell a turn reads; original when
// it holds a value now, not when a conversion before kept the value it
// reads from.
type databasePropertyConversionTurnCell struct {
	databasePropertyConversionCell
	original bool
}

// cells are the turn's cells in the order it reads them: by their rows' ids,
// whether a cell holds a value now or only one a conversion before kept:
// rows made in one order make their options in their ids' order, after one
// change of type or two.
func (turn databasePropertyConversionTurn) cells() []databasePropertyConversionTurnCell {
	cells := make([]databasePropertyConversionTurnCell, 0, len(turn.originals)+len(turn.refilled))
	originals, refilled := turn.originals, turn.refilled
	for len(originals) > 0 || len(refilled) > 0 {
		if len(refilled) == 0 || (len(originals) > 0 && originals[0].RowID <= refilled[0].RowID) {
			cells = append(cells, databasePropertyConversionTurnCell{originals[0], true})
			originals = originals[1:]
			continue
		}
		cells = append(cells, databasePropertyConversionTurnCell{refilled[0], false})
		refilled = refilled[1:]
	}
	return cells
}

func settleDatabasePropertyConversionTurn(app core.App, turn databasePropertyConversionTurn) error {
	conversion := turn.conversion
	if len(turn.cleared) > 0 {
		if err := deleteDatabaseMutationCellProjections(app, storedDatabaseMutationDeletion{
			OwnerID: conversion.Owner, PageID: conversion.PageID,
		}, turn.cleared); err != nil {
			return err
		}
		if err := markDatabaseCellRowsSearchDirty(app, conversion.PropertyID, turn.cleared); err != nil {
			return err
		}
	}
	if err := settleDatabasePropertyConversionLinks(app, turn); err != nil {
		return err
	}
	if err := gatherDatabasePropertyConversionLinks(app, turn); err != nil {
		return err
	}
	if err := keepDatabasePropertyConversionCells(app, turn); err != nil {
		return err
	}
	now := time.Now().UTC()
	query := `UPDATE {{leafen_database_property_conversions}} SET [[processed]]=[[processed]]+{:count}
		WHERE [[id]]={:id} AND [[status]]='pending'`
	if turn.complete {
		query = `UPDATE {{leafen_database_property_conversions}} SET [[processed]]=[[processed]]+{:count},
			[[status]]='completed',[[completed_at]]={:now},[[expires_at]]={:expires}
			WHERE [[id]]={:id} AND [[status]]='pending'`
	}
	result, err := app.DB().NewQuery(query).Bind(dbx.Params{
		"id": conversion.ID, "count": len(turn.originals) + len(turn.refilled), "now": now.UnixMilli(),
		"expires": now.Add(recoverableBlockTrashRetention).UnixMilli(),
	}).Execute()
	if turn.complete {
		// An ID property waits for its cells to convert before numbering.
		notifyDatabaseUniqueIDRunnerAfterCommit(app)
	}
	return requireDatabaseMutationJobUpdate(result, err)
}
