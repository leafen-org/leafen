package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's item copied into a database takes along what its maker sees of
// its values: each into the property of its type named as its own, as a row
// moved there does (databaseRowPageMoveTargets), or, in its own database, into
// its own. The database takes on no property for a value it has nowhere to
// hold; an option it lacks it takes, where its lock and its rules let the
// maker add one. What stays with the item copied is named by its property, but
// for a value its maker doesn't see, which is passed by in silence: a rule may
// keep even the property's name from them.

// databaseItemCopiedAcross are the types of value another workspace can't
// read: its people, its items and its files.
var databaseItemCopiedAcross = map[string]struct{}{
	graphValueTypePerson: {}, graphValueTypeRelation: {}, graphValueTypeFiles: {},
}

// rowWithWhatItBrings is the change that puts a page in a database as its row:
// a to-do's check with it (keepToDoCheckInRow), and, a copy of a database's
// item, its values.
func rowWithWhatItBrings(
	ctx context.Context, app core.App, request pageToDatabaseRowRequest, row graphOperation,
) ([]graphOperation, error) {
	if request.CopiedBy == "" || row.Row == nil {
		return keepToDoCheckInRow(ctx, app, request, row)
	}
	job, err := loadPageDuplicationJobByID(app, request.CopiedBy, "")
	if err != nil {
		return nil, err
	}
	copied, err := databaseItemCopiedValues(app, request, job)
	if err != nil {
		return nil, err
	}
	values := map[string]graphRowValue{}
	for _, held := range []map[string]graphRowValue{copied.values, row.Row.Values} {
		for id, value := range held {
			values[id] = value
		}
	}
	row.Row.Values = values
	return append(copied.options, row), keepPageDuplicationLeftProperties(app, job.ID, copied.left)
}

type databaseItemCopied struct {
	values  map[string]graphRowValue
	options []graphOperation
	left    []pageDuplicationLeftProperty
}

func databaseItemCopiedValues(app core.App, request pageToDatabaseRowRequest, job storedPageDuplicationJob) (databaseItemCopied, error) {
	copied := databaseItemCopied{values: map[string]graphRowValue{}}
	item := struct {
		Owner  string `db:"owner"`
		Page   string `db:"page_id"`
		Source string `db:"data_source_id"`
	}{}
	err := app.DB().NewQuery(`SELECT [[owner]],[[page_id]],[[data_source_id]] FROM {{leafen_database_rows}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": job.SourceRootPageID}).One(&item)
	if errors.Is(err, sql.ErrNoRows) || job.SourcePublicLinkID != "" {
		return copied, nil // a page of its own, or a site's, has none
	}
	if err != nil {
		return copied, err
	}
	from, err := loadDatabaseRowPageProperties(app, databaseRowPageAuthority{OwnerID: item.Owner, WorkspaceID: job.sourceWorkspace()}, item.Page, item.Source)
	if err != nil {
		return copied, err
	}
	to, err := loadDatabaseRowPageProperties(app, databaseRowPageAuthority{OwnerID: job.OwnerID, WorkspaceID: job.WorkspaceID},
		request.ContainerPageID, request.DataSourceID)
	if err != nil {
		return copied, err
	}
	fromTitle, err := databaseRowPageMoveTitle(from)
	if err != nil {
		return copied, err
	}
	toTitle, err := databaseRowPageMoveTitle(to)
	if err != nil {
		return copied, err
	}
	targets := databaseRowPageMoveTargets(from, to, fromTitle.ID, toTitle.ID, nil)
	if item.Source == request.DataSourceID {
		for _, property := range from {
			targets[property.ID] = property
		}
	}
	held, err := databaseMover{principalID: job.ActorID, lock: request.Lock}.heldFrom(app, request.ContainerPageID, request.DataSourceID)
	if err != nil {
		return copied, err
	}
	stored, err := loadGraphRowValues(app, item.Owner, item.Page, []string{job.SourceRootPageID})
	if err != nil {
		return copied, err
	}
	cells := make(map[string]storedGraphRowValue, len(stored))
	for _, cell := range stored {
		cells[cell.PropertyID] = cell
	}
	sight, options := newDatabaseValueSight(app, job.ActorID), map[string]*databaseRowPageMoveOptions{}
	for _, property := range from {
		cell, raw := cells[property.ID], json.RawMessage(cells[property.ID].Value)
		if _, own := databaseRowPageMoveUncarriedTypes[property.Type]; own || property.ID == fromTitle.ID || !json.Valid(raw) ||
			databaseRowPageMoveValueEmpty(raw) || !graphValueTypesShareRepresentation(cell.Type, property.Type) {
			continue
		}
		if shown, err := sight.shows(job.SourceRootPageID, property.ID); err != nil {
			return copied, err
		} else if !shown {
			continue
		}
		value, whole, err := databaseItemCopiedValue(sight, property, targets, options, held, cell, job, request.DataSourceID)
		if err != nil {
			return copied, err
		}
		if value != nil {
			copied.values[targets[property.ID].ID] = *value
		}
		if !whole {
			copied.left = append(copied.left, pageDuplicationLeftProperty{Name: property.Name, Type: property.Type})
		}
	}
	for _, propertyID := range workspaceExportSortedKeys(options) {
		if !options[propertyID].added {
			continue
		}
		operation, err := databaseRowPageMovePropertyOperation(app, request.ContainerPageID, propertyID, options[propertyID].options)
		if err != nil {
			return copied, err
		}
		copied.options = append(copied.options, operation)
	}
	return copied, nil
}

// databaseItemCopiedValue is one value as the database the copy goes into
// holds it, nil for none, and whether all of it came.
func databaseItemCopiedValue(
	sight *databaseValueSight, property databaseRowPageProperty, targets map[string]databaseRowPageProperty,
	options map[string]*databaseRowPageMoveOptions, held bool, cell storedGraphRowValue, job storedPageDuplicationJob, dataSourceID string,
) (*graphRowValue, bool, error) {
	target, found := targets[property.ID]
	if _, stays := databaseItemCopiedAcross[property.Type]; !found || stays && job.crossWorkspace() {
		return nil, false, nil
	}
	if takes, err := sight.edits("", target.ID); err != nil || !takes {
		return nil, false, err
	}
	if options[target.ID] == nil {
		options[target.ID] = newDatabaseRowPageMoveOptions(target.Config)
		options[target.ID].held = held
	}
	raw := json.RawMessage(cell.Value)
	carried, whole, err := databaseRowPageMoveValue(property, target, raw, options[target.ID], job.SourceRootPageID, dataSourceID)
	if err != nil || carried == nil {
		return nil, whole, err
	}
	value := graphRowValue{Type: target.Type, Value: carried}
	if spans := databaseStoredSpans(cell.Spans); len(spans) > 0 && target.Type == graphValueTypeRichText && string(carried) == string(raw) {
		value.Spans = spans
	}
	return &value, whole, nil
}
