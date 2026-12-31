package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Moving a row to another database of its page keeps every stored value the
// target can hold. The title always moves; any other value moves to the
// target property of its type named as its own, or so with a number after it
// (database_row_page_move_names.go). Select and multi-select values move by
// option name, adding an option the target lacks with its color; status
// values move by option name; relations move only between properties that
// relate to the same database. A value whose property the target lacks
// brings that property along, by its type and settings, added to the
// target database under its name or, where the target gives the name
// another type, the name with a number after it. A relation the target
// can't hold waits for the row's return to
// the database it left (database_row_page_move_kept.go), and so does what
// else can't come, named before it is left behind. The row leaves its parent
// item, its sub-items go with it under their own, its dependency edges end —
// both made again as it returns — and the relations naming it keep it, hidden
// while it is away
// (database_row_page_move_plan.go). A unique ID belongs to its database and
// is not carried.

var errDatabaseRowPageMoveDropsValues = errors.New(errorCodeDatabaseRowPageMoveDropsValues)

// Cells of these types are computed or numbered by their own database.
var databaseRowPageMoveUncarriedTypes = map[string]struct{}{
	graphValueTypeUniqueID: {}, graphValueTypeCreatedTime: {}, graphValueTypeLastEditedTime: {},
	graphValueTypeCreatedBy: {}, graphValueTypeLastEditedBy: {}, graphValueTypeRollup: {},
	graphValueTypeFormula: {}, graphValueTypeButton: {}, graphValueTypeLocation: {},
	graphValueTypeLastVisitedTime: {},
}

type databaseRowPageProperty struct {
	ID       string `db:"id"`
	Type     string `db:"type"`
	Name     string `db:"name"`
	Config   string `db:"config"`
	Position string `db:"position"`
}

// databaseRowPageMoveValues is what the moved rows' cells become in the
// target, row by row.
type databaseRowPageMoveValues struct {
	Values map[string]map[string]graphRowValue
	// Options holds the full option list of each target property the move
	// adds options to.
	Options map[string][]map[string]any
	// Dropped names each source property whose values some moved row loses.
	Dropped []databaseRowPageMoveDroppedProperty
	// Added are the source properties the target takes on for the moved
	// values, under IDs of their own.
	Added []graphProperty
	// AddedFrom names the source property each of them was made of, and made
	// what the move makes in the target (database_row_page_move_made.go).
	AddedFrom map[string]string
	made      databaseRowPageMoveMade
	// Sources are each row's stored cells, which leave the source with it.
	Sources map[string][]string
	// Kept are each row's cells the move keeps for its return to the source
	// (database_row_page_move_kept.go).
	Kept map[string][]storedGraphRowValue
	// The place relations of the source and the target, once read.
	place, targetPlace map[string]databaseRowPlaceRelation
	TitleID            string
}

type databaseRowPageMoveOptions struct {
	options []map[string]any
	byName  map[string]string
	added   bool
	made    []databaseRowPageMoveMadeOption
	// back are the options of a property whose values an undone move took
	// from this one, by their IDs there: each goes back to the one it was.
	back map[string]string
	// held: the database's lock keeps the move from adding options.
	held bool
}

func newDatabaseRowPageMoveOptions(configJSON string) *databaseRowPageMoveOptions {
	config := map[string]any{}
	_ = json.Unmarshal([]byte(configJSON), &config)
	result := &databaseRowPageMoveOptions{
		options: databasePropertyConversionOptions(config), byName: map[string]string{},
	}
	for _, option := range result.options {
		id, _ := option["id"].(string)
		name, _ := option["name"].(string)
		name = strings.TrimSpace(name)
		if _, exists := result.byName[name]; id != "" && name != "" && !exists {
			result.byName[name] = id
		}
	}
	return result
}

// option returns the ID of the option with this name, adding it for the
// source's option from when the property may, however many options it has; an
// empty ID means the target cannot hold the value.
func (options *databaseRowPageMoveOptions) option(from, name, color string, add bool) string {
	if id := options.back[from]; id != "" {
		return id
	}
	if id := options.byName[name]; id != "" || !add || options.held {
		return id
	}
	if name == "" {
		return ""
	}
	if _, valid := notionDatabaseRowPageOptionColors[color]; !valid {
		color = "default"
	}
	id := core.GenerateDefaultRandomId()
	options.options = append(options.options, map[string]any{"id": id, "name": name, "color": color})
	options.made = append(options.made, databaseRowPageMoveMadeOption{ID: id, From: from, Name: name, Color: color})
	options.byName[name] = id
	options.added = true
	return id
}

func normalizedDatabaseRowPagePropertyName(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func loadDatabaseRowPageProperties(
	app core.App,
	authority databaseRowPageAuthority,
	pageID, dataSourceID string,
) ([]databaseRowPageProperty, error) {
	params := dbx.Params{
		"ownerId": authority.OwnerID, "workspaceId": authority.WorkspaceID,
		"pageId": pageID, "dataSourceId": dataSourceID,
	}
	pages, err := databasePartPagesSQL(app, params, "pageId")
	if err != nil {
		return nil, err
	}
	properties := []databaseRowPageProperty{}
	err = app.DB().NewQuery(`
		SELECT [[id]], [[type]], [[name]], [[config]], [[position]]
		FROM {{leafen_database_properties}}
		WHERE [[owner]]={:ownerId} AND [[workspace_id]]={:workspaceId}
			AND [[page_id]] IN (` + pages + `) AND [[data_source_id]]={:dataSourceId}
			AND ` + databasePropertyNotTrashedSQL("[[id]]") + `
		ORDER BY [[position]], [[id]]
	`).Bind(params).All(&properties)
	return properties, err
}

func databaseRowPageMoveTitle(properties []databaseRowPageProperty) (databaseRowPageProperty, error) {
	var title *databaseRowPageProperty
	for index := range properties {
		if properties[index].Type != graphValueTypeTitle {
			continue
		}
		if title != nil {
			return databaseRowPageProperty{}, errDatabaseRowPageConflict
		}
		title = &properties[index]
	}
	if title == nil {
		return databaseRowPageProperty{}, errDatabaseRowPageConflict
	}
	return *title, nil
}

// databaseRowPageMoveValueEmpty reports a cell that holds nothing to lose.
func databaseRowPageMoveValueEmpty(raw json.RawMessage) bool {
	switch strings.TrimSpace(string(raw)) {
	case "", "null", `""`, "[]", "{}", "false":
		return true
	}
	return false
}

// planDatabaseRowPageMoveValues maps the cells of the moved rows onto the
// target data source, on the rows' container page or another page of their
// workspace. Options added for one row serve the rows after it. A target
// locked for the rows' mover takes no new property or option
// (database_move_lock.go). A row holding a value of a property the mover may
// not edit goes nowhere (database_row_move_uneditable.go).
func planDatabaseRowPageMoveValues(
	app core.App,
	authority databaseRowPageAuthority,
	targetPageID, targetDataSourceID string,
	rowIDs []string,
) (databaseRowPageMoveValues, error) {
	result := databaseRowPageMoveValues{
		Values: map[string]map[string]graphRowValue{}, Options: map[string][]map[string]any{},
		Sources: map[string][]string{}, AddedFrom: map[string]string{}, made: databaseRowPageMoveMade{DataSourceID: targetDataSourceID},
	}
	// The target takes added rows (database_added_rows.go): People's are its
	// people. One it is in, or one that takes none, is refused as such
	// (rowIntoDatabaseRefused); one moved meanwhile is the conflict.
	if targetDataSourceID == authority.DataSourceID {
		return result, rowIntoDatabaseRefused(true)
	}
	var targetCount, takes int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*), COALESCE(MAX(`+databaseSourceTakesAddedRowsSQL("{:targetId}")+`), 0) FROM {{leafen_data_sources}}
		WHERE [[id]]={:targetId} AND [[owner]]={:ownerId}
			AND [[workspace_id]]={:workspaceId} AND [[page_id]]={:pageId}
	`).Bind(dbx.Params{
		"targetId": targetDataSourceID, "ownerId": authority.OwnerID,
		"workspaceId": authority.WorkspaceID, "pageId": targetPageID,
	}).Row(&targetCount, &takes); err != nil {
		return result, err
	}
	if targetCount != 1 {
		return result, errDatabaseRowPageConflict
	} else if takes == 0 {
		return result, rowIntoDatabaseRefused(false)
	}
	sourceProperties, err := loadDatabaseRowPageProperties(app, authority, authority.ContainerPageID, authority.DataSourceID)
	if err != nil {
		return result, err
	}
	targetProperties, err := loadDatabaseRowPageProperties(app, authority, targetPageID, targetDataSourceID)
	if err != nil {
		return result, err
	}
	sourceTitle, err := databaseRowPageMoveTitle(sourceProperties)
	if err != nil {
		return result, err
	}
	targetTitle, err := databaseRowPageMoveTitle(targetProperties)
	if err != nil {
		return result, err
	}
	result.TitleID = targetTitle.ID
	held, err := authority.mover.heldFrom(app, targetPageID, targetDataSourceID)
	if err != nil {
		return result, err
	}
	stored, err := loadGraphRowValuesAhead(app, authority.OwnerID, authority.ContainerPageID, rowIDs)
	if err != nil {
		return result, err
	}
	cellsByRow := map[string]map[string]storedGraphRowValue{}
	for _, cell := range stored {
		if cellsByRow[cell.RowID] == nil {
			cellsByRow[cell.RowID] = map[string]storedGraphRowValue{}
		}
		cellsByRow[cell.RowID][cell.PropertyID] = cell
		result.Sources[cell.RowID] = append(result.Sources[cell.RowID], cell.PropertyID)
	}
	targetOptions := map[string]*databaseRowPageMoveOptions{}
	dropped := map[string]struct{}{}
	undone, _, err := authority.moveUndone(app)
	if err != nil {
		return result, err
	}
	chosen := databaseRowPageMoveTargets(sourceProperties, targetProperties, sourceTitle.ID, targetTitle.ID, undone)
	sight := newDatabaseValueSight(app, authority.mover.principalID)
	for _, rowID := range rowIDs {
		values := map[string]graphRowValue{}
		cells := cellsByRow[rowID]
		for _, source := range sourceProperties {
			cell, exists := cells[source.ID]
			if !exists {
				continue
			}
			raw := json.RawMessage(cell.Value)
			if !json.Valid(raw) || !graphValueTypesShareRepresentation(cell.Type, source.Type) {
				return result, errDatabaseRowPageConflict
			}
			if _, uncarried := databaseRowPageMoveUncarriedTypes[source.Type]; uncarried ||
				databaseRowPageMoveValueEmpty(raw) {
				continue
			}
			if err := refuseUneditableValueMoved(sight, rowID, source.ID); err != nil {
				return result, err
			}
			target, found := targetTitle, source.ID == sourceTitle.ID
			if !found {
				target, found = chosen[source.ID]
			}
			// A property of the target's whose values the mover may not change
			// takes none but the one the row left there.
			shut := false
			if found {
				takes, err := sight.edits("", target.ID)
				if err != nil {
					return result, err
				}
				if shut = !takes; shut {
					if waits, err := databaseRowPageKeeps(app, rowID, target.ID); err != nil {
						return result, err
					} else if waits {
						continue
					}
				}
				found = !shut
			}
			if !found && !shut && !held && !authority.mover.addsNone {
				var added *graphProperty
				if added, err = databaseRowPageMoveAddedProperty(app, source, targetProperties, targetDataSourceID); err != nil {
					return result, err
				}
				if added != nil {
					result.Added, result.AddedFrom[added.ID] = append(result.Added, *added), source.ID
					result.made.Properties = append(result.made.Properties, databaseRowPageMoveMadeProperty{ID: added.ID, From: source.ID})
					target = databaseRowPageProperty{
						ID: added.ID, Type: added.Type, Name: added.Name, Config: string(added.Config), Position: added.Position,
					}
					targetProperties, found = append(targetProperties, target), true
					chosen[source.ID] = target
				}
			}
			if along, err := result.goesWithTree(app, authority.DataSourceID, source, rowID == authority.RowID); err != nil {
				return result, err
			} else if along {
				continue
			}
			if !found && (result.keepsMovedRelation(rowID, source, authority.DataSourceID, cell) ||
				result.keepsForLock(held, false, rowID, source, cell)) {
				continue
			}
			complete := false
			if found {
				options := targetOptions[target.ID]
				if options == nil {
					options = newDatabaseRowPageMoveOptions(target.Config)
					options.held, options.back, targetOptions[target.ID] = held, undone.optionsBack(source.ID, options), options
				}
				var carried json.RawMessage
				carried, complete, err = databaseRowPageMoveValue(
					source, target, raw, options, rowID, targetDataSourceID,
				)
				if err != nil {
					return result, err
				}
				// A multi-select the lock lets only partly in waits whole for the row's return.
				if held && !complete && source.Type == graphValueTypeMultiSelect {
					carried = nil
				}
				if carried != nil {
					value := graphRowValue{Type: target.Type, Value: carried}
					// Text that arrives unchanged keeps its formatting.
					if spans := databaseStoredSpans(cell.Spans); len(spans) > 0 && string(carried) == string(raw) &&
						(target.Type == graphValueTypeTitle || target.Type == graphValueTypeRichText) {
						value.Spans = spans
					}
					values[target.ID] = value
				}
			}
			if _, carried := values[target.ID]; found && !carried && (result.keepsMovedRelation(rowID, source, authority.DataSourceID, cell) ||
				result.keepsForLock(held, true, rowID, source, cell)) {
				continue
			}
			if complete {
				continue
			}
			// What only the database it leaves can hold waits there too, though the
			// move leaves it behind: undone, the move gives it back.
			result.keepForReturn(rowID, cell)
			if _, named := dropped[source.ID]; !named {
				dropped[source.ID] = struct{}{}
				result.Dropped = append(result.Dropped, databaseRowPageMoveDroppedProperty{
					PropertyID: source.ID, Name: source.Name, Type: source.Type, ComesBack: true,
				})
			}
		}
		if err := result.takeBack(app, rowID, authority.RowID, targetDataSourceID, targetPageID, rowIDs, values); err != nil {
			return result, err
		}
		if len(values) == 0 {
			// A row write names at least one cell; an untitled row keeps no title.
			values[targetTitle.ID] = graphRowValue{Type: graphValueTypeTitle, Value: graphRowValueCleared}
		}
		result.Values[rowID] = values
	}
	for id, options := range targetOptions {
		if options.added {
			result.Options[id] = options.options
		}
		for _, option := range options.made {
			option.PropertyID = id
			result.made.Options = append(result.made.Options, option)
		}
	}
	return result, nil
}

// databaseRowPageMoveValue returns the target cell for one source cell and
// whether all of the value survives.
func databaseRowPageMoveValue(
	source, target databaseRowPageProperty,
	raw json.RawMessage,
	options *databaseRowPageMoveOptions,
	rowID, targetDataSourceID string,
) (json.RawMessage, bool, error) {
	switch source.Type {
	case graphValueTypeSelect, graphValueTypeStatus, graphValueTypeMultiSelect:
		ids := []string{}
		if source.Type == graphValueTypeMultiSelect {
			if json.Unmarshal(raw, &ids) != nil {
				return nil, false, errDatabaseRowPageConflict
			}
		} else {
			var id string
			if json.Unmarshal(raw, &id) != nil {
				return nil, false, errDatabaseRowPageConflict
			}
			ids = append(ids, id)
		}
		sourceOptions := map[string]map[string]any{}
		sourceConfig := map[string]any{}
		_ = json.Unmarshal([]byte(source.Config), &sourceConfig)
		for _, option := range databasePropertyConversionOptions(sourceConfig) {
			if id, _ := option["id"].(string); id != "" {
				sourceOptions[id] = option
			}
		}
		// An option the property no longer has shows nothing: nothing of it is lost.
		ids = slices.DeleteFunc(ids, func(id string) bool { return sourceOptions[id] == nil })
		if len(ids) == 0 {
			return nil, true, nil
		}
		moved := []string{}
		for _, id := range ids {
			option := sourceOptions[id]
			name, _ := option["name"].(string)
			color, _ := option["color"].(string)
			if targetID := options.option(
				id, strings.TrimSpace(name), color, source.Type != graphValueTypeStatus,
			); targetID != "" {
				moved = append(moved, targetID)
			}
		}
		complete := len(moved) == len(ids)
		if len(moved) == 0 {
			return nil, false, nil
		}
		if source.Type != graphValueTypeMultiSelect {
			encoded, err := json.Marshal(moved[0])
			return encoded, complete, err
		}
		encoded, err := json.Marshal(moved)
		return encoded, complete, err
	case graphValueTypeRelation:
		related := graphRelationTarget(source.Type, json.RawMessage(source.Config))
		if related == "" || related != graphRelationTarget(target.Type, json.RawMessage(target.Config)) {
			return nil, false, nil
		}
		ids := []string{}
		if json.Unmarshal(raw, &ids) != nil {
			return nil, false, errDatabaseRowPageConflict
		}
		kept := make([]string, 0, len(ids))
		for _, id := range ids {
			// The row no longer belongs to the database it named itself in.
			if id != rowID || related == targetDataSourceID {
				kept = append(kept, id)
			}
		}
		if len(kept) == 0 {
			return nil, false, nil
		}
		encoded, err := json.Marshal(kept)
		return encoded, len(kept) == len(ids), err
	default:
		return raw, true, nil
	}
}
