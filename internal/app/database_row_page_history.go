package app

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A database page's history is a page's: its body's changes, and its
// property values with its page state, each change of them a version.

// beginDatabaseRowValueHistory reports whether an upsert changes an existing
// database page's values, first keeping the page's history from before it;
// from what the change read of the row ahead, when it did
// (database_rows_ahead.go).
func beginDatabaseRowValueHistory(app core.App, row *graphDatabaseRow, knownNew bool, fact *databaseRowWriteFact) (bool, error) {
	if knownNew || len(row.Values) == 0 {
		return false, nil
	}
	if fact != nil {
		if !fact.PageFound || fact.PageSource == "" {
			return false, nil
		}
		changed, err := graphRowValuesChangeFrom(row, fact.Values)
		if err != nil || !changed || fact.Begun {
			return changed, err
		}
		return true, startPageHistoryBaseline(app, row.ID, pageHistoryConnection{})
	}
	var pages int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_pages}} WHERE [[id]]={:rowId} AND [[data_source_id]]!=''
	`).Bind(dbx.Params{"rowId": row.ID}).Row(&pages); err != nil || pages == 0 {
		return false, err
	}
	changed, err := graphRowValuesChange(app, row)
	if err != nil || !changed {
		return false, err
	}
	return true, ensurePageHistoryBaseline(app, row.ID)
}

// pageHistoryVersionRowMade is the version where a page became a database's
// page — made in one, as a wiki's sidebar "+" makes its pages, or turned into
// one, as a wiki takes in the pages under it — with the values it got then
// (a wiki's owner among them): its making, which the updates list as no
// change of its values (a wiki's new page lists its title alone, a page the
// wiki took in no line of the conversion).
// Its event is the page's state, replayed as any other; it makes no line in
// the workspace's updates, and a person's edit of the page's values is read
// from it on (workspace_activity_properties.go, the web's pageUpdates.ts).
const pageHistoryVersionRowMade = "row_made"

// finishDatabaseRowValueHistory records a database page's changed values as
// a version of it, by versionsBy when one is named (Leafen's own upkeep,
// content_graph_mutation_leafen_own.go) and else its writer; values whose
// words a discussion only marked, as no edit; a page's first values, as its
// making (pageHistoryVersionRowMade). A change that read the row ahead
// records it with the others it read so, once they are all written (later).
func finishDatabaseRowValueHistory(app core.App, rowID, actorID, versionsBy string, changed, commentMarks, made bool, later *databaseRowsAhead) error {
	if !changed {
		return nil
	}
	if versionsBy != "" {
		actorID = versionsBy
	}
	if later != nil {
		later.recordLater(rowID, actorID, databaseRowVersionSource(commentMarks, made))
		return nil
	}
	if made {
		return recordPageHistoryRowMadeState(app, rowID, actorID)
	}
	if commentMarks {
		return recordPageHistoryCommentMarksState(app, rowID, actorID)
	}
	return recordPageHistoryMetadataMutation(app, rowID, actorID)
}

// recordPageHistoryRowMadeState records the page that just became a
// database's page, with its values, as its making (pageHistoryVersionRowMade).
func recordPageHistoryRowMadeState(app core.App, rowID, actorID string) error {
	page, err := app.FindRecordById(pagesCollection, rowID)
	if err != nil {
		return err
	}
	state, err := pageHistoryPageStateFor(app, page)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(state)
	if err != nil {
		return err
	}
	_, _, err = recordPageHistoryEventKind(app, rowID, page, actorID, pageHistoryVersionRowMade, pageHistoryEventMetadata, payload, true)
	return err
}

// restoreDatabaseRowPageHistoryState restores a database page's icon and
// cover to a version's; its title is one of its property values.
func restoreDatabaseRowPageHistoryState(app core.App, rowID, actorID string, state pageHistoryPageState) error {
	authority, err := loadDatabaseRowPageAuthority(app, rowID)
	if err != nil {
		return err
	}
	// Its pictures gone since are left out, as an ordinary page's are.
	if err := leavePageHistoryGoneLook(app, authority.WorkspaceID, &state.Icon, &state.IconType, &state.Cover); err != nil {
		return err
	}
	iconType := state.IconType
	if iconType == "" {
		iconType = "none"
	}
	if state.Icon != authority.Icon || iconType != authority.IconType {
		if err := updateDatabaseRowPagePresentation(
			app, rowID, authority.WorkspaceID, authority.ContainerPageID, actorID, state.Icon, iconType,
		); err != nil {
			return err
		}
	}
	if state.Cover != authority.Cover || state.CoverPosition != authority.CoverPosition {
		position := state.CoverPosition
		if _, err := setRowPageRecordCover(app, rowID, authority.WorkspaceID, actorID, state.Cover, &position); err != nil {
			return err
		}
		if err := replaceProductFilePageReferences(app, authority.WorkspaceID, rowID, "", "none", state.Cover); err != nil {
			return err
		}
	}
	if err := touchDatabaseRowPageAuthority(app, rowID, time.Now().UTC().UnixMilli()); err != nil {
		return err
	}
	if err := announceDatabaseRowPageChange(app, rowID); err != nil {
		return err
	}
	return markDatabaseRowSearchDirty(app, rowID)
}

// restoreDatabaseRowPageHistoryValues sets a database page's property values
// to a version's, as its values route writes them: the version's value for
// each property it has now, and none where the version had none, its
// relations among them (page_history_revert_relations.go). A value they may
// not edit under its property's access rule stays as it is, as a database's
// restore leaves it (page_history_database_content_restore.go). A version from
// before database pages kept their values leaves them as they are.
func (p *pocketBaseYgoPersistence) restoreDatabaseRowPageHistoryValues(
	ctx context.Context, actorID, rowID, versionID, requestID string,
) ([]pageHistoryRevertKept, error) {
	if rowPage, err := isDatabaseRowPageRoom(p.app, rowID); err != nil || !rowPage {
		return nil, err
	}
	version, err := loadPageHistoryVersion(p.app, rowID, versionID)
	if err != nil {
		return nil, err
	}
	state, err := readPageHistorySnapshotPageState(p.app, rowID, version.VersionCursor)
	if err != nil || state.Values == nil {
		return nil, err
	}
	authority, _, err := databaseRowPageMutationAuthorization(p.app, actorID, rowID, permissionWorkspaceWrite)
	if err != nil {
		return nil, err
	}
	// A repeated request is known by the version it restores, wherever the
	// row sits by then (database_row_values_request_hash.go).
	requestHash, err := databaseRowValuesRequestHash("restore", struct {
		RowID     string `json:"rowId"`
		VersionID string `json:"versionId"`
	}{rowID, versionID})
	if err != nil {
		return nil, err
	}
	changeID := "page-history-restore-values:" + rowID + ":" + requestID
	// The change it becomes, the row where it sits now.
	prepare := func(txApp core.App) (contentGraphMutationPreparation, error) {
		current, values, _, err := databaseRowPageValuesRestored(txApp, actorID, rowID, state.Values)
		if err != nil || len(values) == 0 {
			return contentGraphMutationPreparation{Deferred: err == nil}, err
		}
		if err := leavePageHistoryGoneFiles(txApp, current.WorkspaceID, values); err != nil {
			return contentGraphMutationPreparation{}, err
		}
		return contentGraphMutationPreparation{Operations: []graphOperation{{
			Kind: graphOperationKindUpsertRow,
			Row: &graphDatabaseRow{
				ID: current.RowID, DataSourceID: current.DataSourceID,
				SubitemParentID: optionalDatabaseRowParent(current.SubitemParentID),
				Position:        current.Position, Values: values,
			},
		}}}, nil
	}
	_, err = p.applyContentGraphMutationContext(ctx, actorID, authority.ContainerPageID,
		graphMutationInput{MutationID: changeID},
		contentGraphMutationHooks{
			EnforcePageLock: true,
			StoredFiles:     true,
			Authorize: func(txApp core.App) (pageAuthorization, error) {
				current, page, err := databaseRowPageMutationAuthorization(txApp, actorID, rowID, permissionWorkspaceWrite)
				if err == nil && current.ContainerPageID != authority.ContainerPageID {
					err = errDatabaseRowPageConflict
				}
				return page, err
			},
			ResolveRequestHash: func(txApp core.App, page pageAuthorization, _ *crdt.Doc) (string, error) {
				return databaseRowValuesKnownHash(txApp, page, changeID, requestHash, func() (contentGraphMutationPreparation, error) {
					return prepare(txApp)
				})
			},
			Prepare: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				return prepare(txApp)
			},
		},
	)
	if err != nil {
		return nil, err
	}
	// What stayed, as the page is now: asked again, it says the same.
	_, _, kept, err := databaseRowPageValuesRestored(p.app, actorID, rowID, state.Values)
	return kept, err
}

// databaseRowPageValuesRestored are a version's values for a database page as
// a restore writes them now, and those that stay
// (leavePageHistoryRestoredValues).
func databaseRowPageValuesRestored(
	app core.App, actorID, rowID string, stored map[string]pageHistoryRowValue,
) (databaseRowPageAuthority, map[string]graphRowValue, []pageHistoryRevertKept, error) {
	current, page, err := databaseRowPageMutationAuthorization(app, actorID, rowID, permissionWorkspaceWrite)
	if err != nil {
		return current, nil, nil, err
	}
	values, err := databaseRowPageHistoryValues(app, current, stored)
	if err != nil {
		return current, nil, nil, err
	}
	now, err := readPageHistoryRowValuesNow(app, rowID)
	if err != nil {
		return current, nil, nil, err
	}
	holder := func() (pageAuthorization, error) { return page, nil }
	kept, err := leavePageHistoryRestoredValues(app, newDatabaseValueSight(app, actorID), holder, rowID, values, now)
	return current, values, kept, err
}

// revertDatabaseRowPageValues takes back a database page's own property
// values a revert of a connection's changes names (the plan's RowValues),
// each to what it was before them, as its values route writes them, and
// answers how many it took back. A computed property is left as it is; one
// gone since is left and named in the plan's kept, and the revert goes on
// (page_history_revert_gone.go), as does a relation the person may not
// write (page_history_revert_relations.go). A revert used to leave them and close the
// history in silence: an agent's wrong price stayed.
func (p *pocketBaseYgoPersistence) revertDatabaseRowPageValues(
	ctx context.Context, actorID, rowID, requestID string, plan *pageHistoryRevertPlan,
) (int, error) {
	before := plan.RowValues
	if len(before) == 0 {
		return 0, nil
	}
	stored, err := plan.storedRowValues()
	if err != nil {
		return 0, err
	}
	// A page taken out of its database since keeps no values to take back:
	// each is left, named as changed afterwards.
	if rowPage, err := isDatabaseRowPageRoom(p.app, rowID); err != nil {
		return 0, err
	} else if !rowPage {
		keepPageHistoryRevertGoneValues(plan, "", workspaceExportSortedKeys(stored))
		return 0, nil
	}
	authority, _, err := databaseRowPageMutationAuthorization(p.app, actorID, rowID, permissionWorkspaceWrite)
	if err != nil {
		return 0, err
	}
	// Known by what it takes back, wherever the row sits by then
	// (database_row_values_request_hash.go); with nothing left to take back
	// it changes nothing, as a restore's values do.
	requestHash, err := databaseRowValuesRequestHash("revert", struct {
		RowID  string                     `json:"rowId"`
		Before map[string]json.RawMessage `json:"before"`
	}{rowID, before})
	if err != nil {
		return 0, err
	}
	changeID := "page-history-revert-values:" + rowID + ":" + requestID
	// It answers too the values it leaves as they are.
	prepare := func(txApp core.App) (contentGraphMutationPreparation, pageHistoryRevertValuesLeft, error) {
		current, values, left, err := databaseRowPageValuesBack(txApp, actorID, rowID, stored)
		if err != nil || len(values) == 0 {
			return contentGraphMutationPreparation{Deferred: err == nil}, left, err
		}
		if err := leavePageHistoryGoneFiles(txApp, current.WorkspaceID, values); err != nil {
			return contentGraphMutationPreparation{}, left, err
		}
		return contentGraphMutationPreparation{Operations: []graphOperation{{
			Kind: graphOperationKindUpsertRow,
			Row: &graphDatabaseRow{
				ID: current.RowID, DataSourceID: current.DataSourceID,
				SubitemParentID: optionalDatabaseRowParent(current.SubitemParentID),
				Position:        current.Position, Values: values,
			},
		}}}, left, nil
	}
	taken, stays := 0, pageHistoryRevertValuesLeft{}
	_, err = p.applyContentGraphMutationContext(ctx, actorID, authority.ContainerPageID,
		graphMutationInput{MutationID: changeID},
		contentGraphMutationHooks{
			EnforcePageLock: true,
			StoredFiles:     true,
			Authorize: func(txApp core.App) (pageAuthorization, error) {
				current, page, err := databaseRowPageMutationAuthorization(txApp, actorID, rowID, permissionWorkspaceWrite)
				if err == nil && current.ContainerPageID != authority.ContainerPageID {
					err = errDatabaseRowPageConflict
				}
				return page, err
			},
			ResolveRequestHash: func(txApp core.App, page pageAuthorization, _ *crdt.Doc) (string, error) {
				return databaseRowValuesKnownHash(txApp, page, changeID, requestHash, func() (contentGraphMutationPreparation, error) {
					prepared, _, err := prepare(txApp)
					return prepared, err
				})
			},
			Prepare: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				prepared, left, err := prepare(txApp)
				taken, stays = 0, left
				if len(prepared.Operations) > 0 {
					taken = len(prepared.Operations[0].Row.Values)
				}
				return prepared, err
			},
		},
	)
	if err != nil {
		return 0, err
	}
	stays.keep(plan)
	return taken, nil
}

// databaseRowPageHistoryValues plans a version's values for the row's
// properties now, as its values route takes them.
func databaseRowPageHistoryValues(
	app core.App, authority databaseRowPageAuthority, stored map[string]pageHistoryRowValue,
) (map[string]graphRowValue, error) {
	properties, err := loadDatabaseRowPageProperties(app, authority, authority.ContainerPageID, authority.DataSourceID)
	if err != nil {
		return nil, err
	}
	values := map[string]graphRowValue{}
	for _, property := range properties {
		if !pageHistoryValueRestorable(property.Type) {
			continue
		}
		cell, found := stored[property.ID]
		if !found || cell.Type != property.Type {
			values[property.ID] = graphRowValue{Type: property.Type, Value: graphRowValueCleared}
			continue
		}
		value := graphRowValue{Type: cell.Type, Value: cell.Value}
		if len(cell.Spans) > 0 && json.Unmarshal(cell.Spans, &value.Spans) != nil {
			return nil, errDatabaseRowPageValuesInvalid
		}
		values[property.ID] = value
	}
	return values, nil
}

// leaveUneditableRowValues takes out of a row's values those the person, whose
// sight it is, may not edit there, and answers their properties, sorted.
func leaveUneditableRowValues(sight *databaseValueSight, rowID string, values map[string]graphRowValue) ([]string, error) {
	left := []string{}
	for propertyID := range values {
		if edits, err := sight.edits(rowID, propertyID); err != nil {
			return nil, err
		} else if !edits {
			left = append(left, propertyID)
			delete(values, propertyID)
		}
	}
	sort.Strings(left)
	return left, nil
}

// recordDatabaseRowPageHistoryBaseline starts a database page's history
// anew from its state now, after changes its history didn't record: its
// history is read and restored from its latest baseline on.
func recordDatabaseRowPageHistoryBaseline(app core.App, rowID string) error {
	frontier, err := pageHistorySnapshotFrontier(app, rowID)
	if err != nil {
		return err
	}
	page, err := app.FindRecordById(pagesCollection, rowID)
	if err != nil {
		return err
	}
	actorID := page.GetString("last_edited_by")
	if actorID == "" {
		actorID = page.GetString("created_by")
	}
	cursor := frontier + 1
	if _, err := app.DB().Insert("leafen_page_history_versions", dbx.Params{
		"id": pageHistoryVersionID(rowID, cursor), "workspace_id": page.GetString("workspace"),
		"page_id": rowID, "version_cursor": cursor, "actor_id": actorID,
		"source": pageHistoryVersionBaseline, "created_at": pageHistoryMoment(app),
	}).Execute(); err != nil {
		return err
	}
	return capturePageHistoryCheckpointAndProject(app, rowID, cursor, nil)
}

// refreshDatabaseRowPageHistoryBaseline starts a database page's history
// anew when it has one, after a write its history doesn't record.
func refreshDatabaseRowPageHistoryBaseline(app core.App, rowID string) error {
	var versions int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_page_history_versions}} WHERE [[page_id]]={:rowId}
	`).Bind(dbx.Params{"rowId": rowID}).Row(&versions); err != nil || versions == 0 {
		return err
	}
	return recordDatabaseRowPageHistoryBaseline(app, rowID)
}

// pageHistoryStartCursor is where a page's history starts: its latest
// baseline.
func pageHistoryStartCursor(app core.App, pageID string) (int, error) {
	var start int
	err := app.DB().NewQuery(`
		SELECT COALESCE(MAX([[version_cursor]]),0) FROM {{leafen_page_history_versions}}
		WHERE [[page_id]]={:pageId} AND [[source]]={:baseline}
	`).Bind(dbx.Params{"pageId": pageID, "baseline": pageHistoryVersionBaseline}).Row(&start)
	return start, err
}
