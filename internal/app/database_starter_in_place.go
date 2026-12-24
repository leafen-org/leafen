package app

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// applyDatabaseStarterInPlace puts the template's database where a new,
// still empty inline database stands, as the start panel does with a
// suggestion picked for a database just made: the template fills the empty
// data source — its name, title property and first view become the
// template's, its other views go — and the block keeps its ID, so one opened
// alone or in a side peek stays where it is, while the page keeps its title
// and kind. A template of several data sources adds the others after it.
// With a data source named, that new empty source of the database is the one
// filled (the panel after "데이터 소스 추가"), and the database shows its first
// view. What the request says the source was made with — a board's status, a
// timeline's sample cards — goes; a database that holds anything else is
// refused, so nothing made by hand is replaced (database_new_contents.go).
//
// A linked view that chose a template after all ("←" from its new view)
// takes back the empty source of its own it was made with
// (database_source_history.go), filled so; the source it showed is someone's
// own and stays. One that had none takes no template.
func (p *pocketBaseYgoPersistence) applyDatabaseStarterInPlace(
	ctx context.Context, userID, pageID string, starter databaseStarterTemplate,
	input databaseStarterApplyInput, hash string, labels map[string]string,
) (databaseStarterApplyResponse, string, error) {
	// Preparing it for the source it fills changes the template it is given.
	template, err := json.Marshal(starter)
	if err != nil {
		return databaseStarterApplyResponse{}, "starter-prepare", err
	}
	now := time.Now().In(personLocation(p.app, userID))
	prepared := preparedDatabaseStarter{}
	mutation := graphMutationInput{MutationID: input.MutationID, BasePageCursor: &input.BasePageCursor, BaseGraphRevision: &input.BaseGraphRevision, AsHeld: input.AsHeld}
	receipt, err := p.applyContentGraphMutationContext(ctx, userID, pageID, mutation, contentGraphMutationHooks{
		EnforcePageLock: true, PersonChange: true, SuppressNotifications: true, SuppressAutomationEvents: true,
		ResolveRequestHash: func(core.App, pageAuthorization, *crdt.Doc) (string, error) { return hash, nil },
		Prepare: func(app core.App, auth pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
			place, err := findDatabaseStarterPlace(app, auth.Workspace.WorkspaceID, pageID, input)
			if err != nil {
				return contentGraphMutationPreparation{}, err
			}
			filled := databaseStarterTemplate{}
			if err := json.Unmarshal(template, &filled); err != nil {
				return contentGraphMutationPreparation{}, err
			}
			if prepared, err = prepareDatabaseStarter(filled, pageID, input, labels, now, place.fill); err != nil {
				return contentGraphMutationPreparation{}, err
			}
			operations, err := place.operations(prepared, input)
			return contentGraphMutationPreparation{Operations: operations}, err
		},
		AfterApply: func(app core.App, auth pageAuthorization, _ *crdt.Doc) error {
			if err := finishDatabaseStarter(app, auth, userID, pageID, prepared); err != nil {
				return err
			}
			// Screens showing the source it filled hold the settings the source had, a task database's and its templates among them.
			announceDatabaseSettingsAfterCommit(app, pageID, prepared.DataSourceID, nil)
			return nil
		},
	})
	if err != nil {
		return databaseStarterApplyResponse{}, "starter-apply", err
	}
	if prepared.DataSourceID == "" {
		// Sent again, it was made: the database shows its first view.
		if prepared.DataSourceID, prepared.ViewID, err = databaseStarterMadeInPlace(p.app, pageID, input); err != nil {
			return databaseStarterApplyResponse{}, "starter-apply", err
		}
	}
	return databaseStarterApplyResponse{Receipt: receipt, DataSourceID: prepared.DataSourceID, ViewID: prepared.ViewID}, "", nil
}

// databaseStarterPlace is the database block a template goes in, the empty
// source it fills and the views that go.
type databaseStarterPlace struct {
	content  map[string]any
	parentID *string
	position string
	fill     databaseStarterFill
	// leaving are the views that go, and the rows and properties the source
	// was made with (database_new_contents.go).
	leaving, leavingRows, leavingProperties []string
}

// findDatabaseStarterPlace reads the block the template is asked for as it
// stands, refusing one that doesn't hold an empty source to fill.
func findDatabaseStarterPlace(
	app core.App, workspaceID, pageID string, input databaseStarterApplyInput,
) (databaseStarterPlace, error) {
	place := databaseStarterPlace{content: map[string]any{}}
	target := struct {
		Type     string `db:"type"`
		ParentID string `db:"parent_id"`
		Position string `db:"position"`
		Content  string `db:"content"`
	}{}
	if app.DB().NewQuery(`SELECT [[type]],[[parent_id]],[[position]],[[content]] FROM {{leafen_blocks}} WHERE [[id]]={:id} AND [[page_id]]={:pageId}`).
		Bind(dbx.Params{"id": input.ReplaceBlockID, "pageId": pageID}).One(&target) != nil {
		return place, databaseStarterRefused("replaceBlockId names no block of this page")
	}
	if target.Type != graphBlockTypeInlineDatabase {
		return place, databaseStarterRefused("replaceBlockId names a %s block, not an inline database", target.Type)
	}
	if json.Unmarshal([]byte(target.Content), &place.content) != nil {
		return place, databaseStarterInvalid()
	}
	place.position = target.Position
	if target.ParentID != "" {
		place.parentID = &target.ParentID
	}
	block, err := parseDatabaseContainerBlockContent(json.RawMessage(target.Content))
	if err != nil {
		return place, databaseStarterInvalid()
	}
	views, err := loadDatabaseViewRecords(app, pageID)
	if err != nil {
		return place, err
	}
	if block.LinkedDatabaseSource {
		if input.ReplaceDataSourceID != "" {
			return place, databaseStarterRefused("replaceDataSourceId goes with a database of its own, not a linked view, whose source is someone's own and stays")
		}
		if place.fill.DataSourceID, err = databaseSourceLeftEmpty(app, workspaceID, pageID, input.ReplaceBlockID); err != nil {
			return place, err
		}
		if place.fill.DataSourceID == "" {
			return place, errDatabaseNoMoreOwnSources()
		}
		// Its view of the source it linked goes with it.
		for id, view := range views {
			if view.ContainerID == input.ReplaceBlockID {
				place.leaving = append(place.leaving, id)
			}
		}
		slices.Sort(place.leaving)
		if databaseViewsAdded(place.leaving, input.MadeWith) {
			return place, errDatabaseFilled()
		}
		return place, nil
	}
	emptyID := block.DataSourceID
	if input.ReplaceDataSourceID != "" {
		if !slices.Contains(block.dataSourceIDs(), input.ReplaceDataSourceID) {
			return place, databaseStarterRefused("replaceDataSourceId names no data source of the database replaceBlockId names")
		}
		emptyID = input.ReplaceDataSourceID
	}
	if emptyID == "" {
		return place, databaseStarterRefused("the database replaceBlockId names shows no data source to replace")
	}
	// The whole database is replaced where no source of it is named: another source in it, its own or linked, was added since.
	if input.ReplaceDataSourceID == "" && (len(block.dataSourceIDs()) > 1 || len(block.LinkedMembers) > 0) {
		return place, errDatabaseFilled()
	}
	held, err := loadNewDatabaseSource(app, emptyID, input.MadeWith)
	if err != nil {
		return place, err
	}
	place.fill.DataSourceID, place.fill.TitleID = emptyID, held.titleID
	place.leavingRows, place.leavingProperties = held.rows, held.properties
	// Its open view, or its first, becomes the template's first; its others go.
	first := ""
	for id, view := range views {
		if view.DataSourceID != emptyID || view.ContainerID != "" {
			continue
		}
		place.leaving = append(place.leaving, id)
		if id == block.ViewID || first != block.ViewID && (first == "" || view.Position+"\x00"+id < views[first].Position+"\x00"+first) {
			first = id
		}
	}
	place.fill.ViewID = first
	place.leaving = slices.DeleteFunc(place.leaving, func(id string) bool { return id == first })
	slices.Sort(place.leaving)
	return place, nil
}

// operations put the prepared template in the place: its block keeps its ID
// and place, and shows the template's sources, with one named after the
// sources it already holds.
func (place databaseStarterPlace) operations(prepared preparedDatabaseStarter, input databaseStarterApplyInput) ([]graphOperation, error) {
	operations := make([]graphOperation, 0, len(prepared.Operations)+len(place.leaving)+1)
	for _, operation := range prepared.Operations {
		if operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil {
			if input.ReplaceDataSourceID != "" {
				// The database stays; only its new source is the template's.
				continue
			}
			// The same block in its place (prepareDatabaseStarter gave it the block's ID).
			block := *operation.Block
			block.ParentID, block.AfterID, block.Position = place.parentID, nil, place.position
			operation.Block = &block
		}
		operations = append(operations, operation)
	}
	if input.ReplaceDataSourceID != "" {
		additional, _ := place.content["additionalDataSourceIds"].([]any)
		for _, operation := range prepared.Operations {
			if operation.Kind == graphOperationKindUpsertDataSource && operation.DataSource.ID != prepared.DataSourceID {
				additional = append(additional, operation.DataSource.ID)
			}
		}
		if len(additional) > 0 {
			place.content["additionalDataSourceIds"] = additional
		}
		place.content["viewId"] = prepared.ViewID
		encoded, err := json.Marshal(place.content)
		if err != nil {
			return nil, err
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: &graphBlock{
			ID: input.ReplaceBlockID, ParentID: place.parentID, Position: place.position, Type: graphBlockTypeInlineDatabase, Content: encoded,
		}})
	}
	for _, id := range place.leaving {
		operations = append(operations, graphOperation{Kind: graphOperationKindDeleteView, ViewDeletion: &graphDatabaseDelete{ID: id}})
	}
	for _, id := range place.leavingRows {
		operations = append(operations, graphOperation{Kind: graphOperationKindDeleteRow, RowDeletion: &graphDatabaseDelete{ID: id}})
	}
	for _, id := range place.leavingProperties {
		operations = append(operations, graphOperation{Kind: graphOperationKindDeleteProperty, PropertyDeletion: &graphDatabaseDelete{ID: id}})
	}
	return operations, nil
}

// databaseSourceLeftEmpty is the source of its own a linked view was made
// with, which went as it linked another database's: the last of those it
// held that is there no more, "" for none.
func databaseSourceLeftEmpty(app core.App, workspaceID, pageID, blockID string) (string, error) {
	standing, err := loadDatabaseSourceStanding(app, workspaceID, pageID, blockID, nil)
	if err != nil {
		return "", err
	}
	for _, id := range slices.Backward(standing.history.Own) {
		var there int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": id}).Row(&there); err != nil {
			return "", err
		}
		if there == 0 {
			return id, nil
		}
	}
	return "", nil
}

// databaseStarterMadeInPlace is the source and the view a template already
// put in place shows, for the same request sent again.
func databaseStarterMadeInPlace(app core.App, pageID string, input databaseStarterApplyInput) (string, string, error) {
	content := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[content]] FROM {{leafen_blocks}} WHERE [[id]]={:id} AND [[page_id]]={:pageId}`).
		Bind(dbx.Params{"id": input.ReplaceBlockID, "pageId": pageID}), &content); err != nil || content == "" {
		return input.ReplaceDataSourceID, "", err
	}
	block, err := parseDatabaseContainerBlockContent(json.RawMessage(content))
	if err != nil {
		return "", "", err
	}
	if input.ReplaceDataSourceID != "" {
		return input.ReplaceDataSourceID, block.ViewID, nil
	}
	return block.DataSourceID, block.ViewID, nil
}
