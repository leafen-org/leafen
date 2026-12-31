package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Restoring a version with its databases brings each database the page holds
// back: its views as the version had them and, for one the page made,
// its name, its properties' names, settings and order, a property deleted
// since back and one added since deleted, and its rows' values as they were
// then, a row taken away since back from the trash and one made since to the
// trash. A property whose type changed since takes the version's type back
// as a type change does, its cells converting while its rows take their
// values then (a number made text comes back a number with
// its numbers); one no type change converts to (title, place, relation)
// keeps its type and values. Each database comes back in changes of its own,
// the first with its views and properties and its rows in as many more as
// they need. A change already made is not made again, so asking again
// finishes what an earlier restore left. A full-page database's restore panel
// can leave its properties, its rows' values or its rows' names as they are
// (three switches). A restore can take back one
// database alone (databaseId), leaving the page and its other databases as
// they are, as the restore-version tool does for an inline database.

type pageHistoryDatabaseRestore struct {
	sourceID string
	schema   []graphOperation
	// Properties in Deleted properties the version had, and those added since.
	propertiesBack, propertiesAway []string
	// Trash events holding rows the version had, and rows made since.
	rowsBack []string
	rowsAway []databaseRowPageAuthority
	rows     []graphOperation
	// authorize lets a wiki change that holds the page make it
	// (wiki_database_back.go); nil for the person's own restore.
	authorize func(core.App) (pageAuthorization, error)
	// kept is what stays as it is, closed to the person's changes
	// (page_history_restore_stays.go).
	kept []pageHistoryRevertKept
}

func (plan pageHistoryDatabaseRestore) hasEffects() bool {
	return len(plan.propertiesBack)+len(plan.propertiesAway)+len(plan.rowsBack)+len(plan.rowsAway) > 0
}

// restorePageHistoryDatabaseContents restores them and answers what it left
// as it is. The database of a wiki
// the restore took back is as the version had it already, its pages' places
// the page's own (backed).
func (p *pocketBaseYgoPersistence) restorePageHistoryDatabaseContents(
	ctx context.Context, actorID, pageID, versionID string, input pageHistoryRestoreRequest, backed map[string]struct{},
) (pageHistoryRestoreLeft, error) {
	left := pageHistoryRestoreLeft{}
	version, err := loadPageHistoryVersion(p.app, pageID, versionID)
	if err != nil {
		return left, err
	}
	state, err := materializePageHistoryVersion(p.app, pageID, version.VersionCursor)
	if err != nil {
		return left, err
	}
	owner, err := pageHistoryDatabaseOwner(p.app, pageID)
	if err != nil {
		return left, err
	}
	if input.DatabaseID != "" {
		if err := p.linkPageHistoryMovedSources(ctx, actorID, pageID, input.RequestID, input.DatabaseID, owner, state); err != nil {
			return left, err
		}
	}
	scopes, err := pageHistoryDatabaseScopes(p.app, pageID, state, input.DatabaseID)
	if err != nil {
		return left, err
	}
	for sourceID := range backed {
		delete(scopes, sourceID)
	}
	sourceIDs := make([]string, 0, len(scopes))
	for sourceID := range scopes {
		sourceIDs = append(sourceIDs, sourceID)
	}
	sort.Strings(sourceIDs)
	var failed error
	then := &pageHistoryThen{PageID: pageID, Cursor: version.VersionCursor, At: version.CreatedAt}
	for _, sourceID := range sourceIDs {
		plan, err := planPageHistoryDatabaseRestore(
			p.app, actorID, owner, pageID, sourceID, state.Databases[sourceID], then, input, scopes[sourceID],
		)
		if err == nil {
			err = p.applyPageHistoryDatabaseRestore(ctx, actorID, pageID, input.RequestID, plan)
		}
		left.Kept, failed = append(left.Kept, plan.kept...), errors.Join(failed, err)
	}
	left.Sources, err = pageHistoryKeptSourceNames(p.app, actorID, pageID, scopes)
	return left, errors.Join(failed, err)
}

func (p *pocketBaseYgoPersistence) applyPageHistoryDatabaseRestore(
	ctx context.Context, actorID, pageID, requestID string, plan pageHistoryDatabaseRestore,
) error {
	effects, operations, rows := plan, append([]graphOperation(nil), plan.schema...), plan.rows
	for {
		taken := min(len(rows), max(maxGraphMutationOperations-len(operations), 0))
		operations, rows = append(operations, rows[:taken]...), rows[taken:]
		if len(operations) > 0 || effects.hasEffects() {
			if err := p.applyPageHistoryDatabaseRestoreChange(ctx, actorID, pageID, requestID, effects, operations); err != nil {
				return err
			}
		}
		if len(rows) == 0 {
			return nil
		}
		effects, operations = pageHistoryDatabaseRestore{sourceID: plan.sourceID, authorize: plan.authorize}, nil
	}
}

// applyPageHistoryDatabaseRestoreChange makes one change of a database's
// restore, known by what it makes.
func (p *pocketBaseYgoPersistence) applyPageHistoryDatabaseRestoreChange(
	ctx context.Context, actorID, pageID, requestID string,
	effects pageHistoryDatabaseRestore, operations []graphOperation,
) error {
	encoded, err := json.Marshal(struct {
		Source, Request      string
		Operations           []graphOperation
		PropertiesBack, Away []string
		RowsBack             []string
		RowsAway             []string
	}{
		effects.sourceID, requestID, operations, effects.propertiesBack, effects.propertiesAway,
		effects.rowsBack, pageHistoryRowIDs(effects.rowsAway),
	})
	if err != nil {
		return err
	}
	digest := sha256.Sum256(append([]byte("page-history-restore-databases\x00"+pageID+"\x00"), encoded...))
	requestHash := hex.EncodeToString(digest[:])
	historyRows := make([]pageHistoryRowChange, 0, len(effects.rowsBack)+len(effects.rowsAway))
	for _, root := range effects.rowsBack {
		// Its sub-items come back with it.
		back := []string{}
		if err := p.app.DB().NewQuery(`SELECT [[row_id]] FROM {{leafen_database_row_trash}}
			INDEXED BY [[idx_leafen_database_row_trash_root]] WHERE [[root_row_id]]={:root} ORDER BY [[row_id]]`).
			Bind(dbx.Params{"root": root}).Column(&back); err != nil {
			return err
		}
		if len(back) == 0 {
			back = append(back, root)
		}
		for _, id := range back {
			historyRows = append(historyRows, pageHistoryRowChange{ID: id, Change: pageHistoryChangeRowRestored})
		}
	}
	for _, row := range effects.rowsAway {
		historyRows = append(historyRows, pageHistoryRowChange{ID: row.RowID, Change: pageHistoryChangeRowTrashed})
	}
	_, err = p.applyContentGraphMutationContext(ctx, actorID, pageID,
		graphMutationInput{MutationID: "page-history-restore-databases:" + requestHash[:40]},
		contentGraphMutationHooks{
			// The views come back as the version had them, a moved source's as
			// linked tabs of the database it left (refuseLinkedViewsGained):
			// a database of several sources of its own takes no such view
			// newly. It writes no blocks, which is all else StoredBlocks says.
			HistoryRows: historyRows, StoredFiles: true, StoredBlocks: true,
			Authorize: effects.authorize,
			ResolveRequestHash: func(core.App, pageAuthorization, *crdt.Doc) (string, error) {
				return requestHash, nil
			},
			// What comes back from the trash does before its changes.
			Prepare: func(txApp core.App, authorization pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				now := time.Now().UTC()
				for _, propertyID := range effects.propertiesBack {
					target, err := loadDatabasePropertyTrashTarget(txApp, pageID, propertyID)
					if err == nil && target.DeletedAt != 0 && target.Deleting == 0 {
						err = restoreDatabaseProperty(txApp, target)
					}
					if err != nil && !errors.Is(err, errDatabaseMutationNotFound) {
						return contentGraphMutationPreparation{}, err
					}
				}
				for _, root := range effects.rowsBack {
					if _, err := restoreDatabaseRowEvent(txApp, root, actorID, now); err != nil &&
						!errors.Is(err, errDatabaseRowPageConflict) {
						return contentGraphMutationPreparation{}, err
					}
				}
				return contentGraphMutationPreparation{Operations: operations},
					leavePageHistoryGoneInChanges(txApp, authorization.Workspace.WorkspaceID, operations)
			},
			// What the version didn't have goes once the views no longer use it.
			AfterApply: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) error {
				now := time.Now().UTC()
				for _, propertyID := range effects.propertiesAway {
					target, err := loadDatabasePropertyTrashTarget(txApp, pageID, propertyID)
					if err == nil && target.DeletedAt == 0 {
						err = trashDatabaseProperty(txApp, target, actorID, now)
					}
					if err != nil && !errors.Is(err, errDatabaseMutationNotFound) &&
						!errors.Is(err, errDatabasePropertyInUse) && !errors.Is(err, errDatabaseMutationConflict) {
						return err
					}
				}
				for _, row := range effects.rowsAway {
					trashed, err := trashedDatabaseRowIDs(txApp, []string{row.RowID})
					if err != nil {
						return err
					}
					if _, gone := trashed[row.RowID]; gone {
						continue
					}
					if _, err := trashDatabaseRowEvent(txApp, row, actorID, now); err != nil &&
						!errors.Is(err, errDatabaseRowPageConflict) {
						return err
					}
				}
				return nil
			},
		},
	)
	return err
}

func pageHistoryRowIDs(rows []databaseRowPageAuthority) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.RowID)
	}
	return ids
}

// planPageHistoryDatabaseRestore lists what differs from the version in one
// database the page holds now.
func planPageHistoryDatabaseRestore(
	app core.App, actorID, owner, pageID, sourceID string, kept pageHistoryDatabaseState, then *pageHistoryThen,
	input pageHistoryRestoreRequest, scope pageHistoryDatabaseScope,
) (pageHistoryDatabaseRestore, error) {
	if scope.LinkedBy != "" {
		return planPageHistoryLinkedSourceViews(app, owner, pageID, sourceID, kept, scope)
	}
	plan := pageHistoryDatabaseRestore{sourceID: sourceID}
	params := dbx.Params{"owner": owner, "pageId": pageID, "sourceId": sourceID}
	var held int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_data_sources}} WHERE [[id]]={:sourceId} AND [[owner]]={:owner} AND [[page_id]]={:pageId}
	`).Bind(params).Row(&held); err != nil {
		return plan, err
	}
	// A database the page held then and holds no longer keeps what it has
	// where it is now.
	if kept.Source != nil && held == 0 {
		return plan, nil
	}
	views := []pageHistoryCurrentView{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[container_id]],[[type]],[[name]],[[position]],[[config]] FROM {{leafen_database_views}}
		WHERE [[owner]]={:owner} AND [[page_id]]={:pageId} AND [[data_source_id]]={:sourceId}
	`).Bind(params).All(&views); err != nil {
		return plan, err
	}
	if scope.ContainerID != "" {
		mine := views[:0]
		for _, view := range views {
			if scope.holdsView(view.ContainerID) {
				mine = append(mine, view)
			}
		}
		views = mine
		keptMine := []pageHistoryDatabaseView{}
		for _, view := range kept.Views {
			if scope.holdsView(view.ContainerID) {
				keptMine = append(keptMine, view)
			}
		}
		kept.Views = keptMine
	}
	keptViews := map[string]struct{}{}
	for _, view := range kept.Views {
		keptViews[view.ID] = struct{}{}
		same := false
		for _, current := range views {
			if current.ID == view.ID {
				same = pageHistorySameView(view, current.state())
			}
		}
		if !same {
			plan.schema = append(plan.schema, graphOperation{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
				ID: view.ID, DataSourceID: sourceID, ContainerID: view.ContainerID, Type: view.Type,
				Name: view.Name, Position: view.Position, Config: view.Config,
			}})
		}
	}
	for _, current := range views {
		if _, found := keptViews[current.ID]; !found && len(kept.Views) > 0 {
			plan.schema = append(plan.schema, graphOperation{
				Kind: graphOperationKindDeleteView, ViewDeletion: &graphDatabaseDelete{ID: current.ID},
			})
		}
	}
	if kept.Source == nil || scope.ViewsOnly {
		return plan, nil
	}
	if err := planPageHistoryDataSourceRestore(app, &plan, kept); err != nil {
		return plan, err
	}
	// A version that doesn't know its properties leaves them and the values.
	if len(kept.Properties) == 0 {
		return plan, planPageHistoryRowRestore(app, &plan, actorID, owner, pageID, nil, then)
	}
	restoredTypes, err := planPageHistoryPropertyRestore(app, &plan, actorID, pageID, kept, input.KeepDatabaseProperties)
	if err != nil {
		return plan, err
	}
	for propertyID, valueType := range restoredTypes {
		if valueType == graphValueTypeTitle && input.KeepRowNames || valueType != graphValueTypeTitle && input.KeepRowValues {
			delete(restoredTypes, propertyID)
		}
	}
	return plan, planPageHistoryRowRestore(app, &plan, actorID, owner, pageID, restoredTypes, then)
}

func planPageHistoryDataSourceRestore(app core.App, plan *pageHistoryDatabaseRestore, kept pageHistoryDatabaseState) error {
	current := pageHistoryDatabaseSource{}
	if err := app.DB().NewQuery(`
		SELECT [[title]],[[title_spans]],[[icon]],[[icon_type]],[[description]],[[description_spans]],[[description_hidden]],[[cover]],[[cover_position]]
		FROM {{leafen_data_sources}} WHERE [[id]]={:sourceId}
	`).Bind(dbx.Params{"sourceId": plan.sourceID}).Row(
		&current.Title, &current.TitleSpans, &current.Icon, &current.IconType, &current.Description, &current.DescriptionSpans,
		&current.DescriptionHidden, &current.Cover, &current.CoverPosition,
	); err != nil {
		return err
	}
	source := *kept.Source
	if pageHistorySameSource(&source, &current) {
		return nil
	}
	// The version's name comes back as it was formatted, or plain.
	titleSpans := decodeStoredTextSpans(source.TitleSpans)
	if titleSpans == nil {
		titleSpans = []graphTextSpan{}
	}
	plan.schema = append(plan.schema, graphOperation{Kind: graphOperationKindUpsertDataSource, DataSource: &graphDataSource{
		ID: plan.sourceID, Title: source.Title, TitleSpans: titleSpans, Icon: &source.Icon, IconType: &source.IconType,
		Description: &source.Description, DescriptionSpans: decodeStoredTextSpans(source.DescriptionSpans),
		DescriptionHidden: &source.DescriptionHidden, Cover: &source.Cover, CoverPosition: &source.CoverPosition,
	}})
	return nil
}

// planPageHistoryPropertyRestore plans the version's properties back and
// reports the type each property the version had takes. One whose rule keeps
// it from whoever restores stays as it is, and is told where they see it; its
// values are each row's to ask of (leavePageHistoryRestoredValues).
func planPageHistoryPropertyRestore(
	app core.App, plan *pageHistoryDatabaseRestore, actorID, pageID string, kept pageHistoryDatabaseState, keepProperties bool,
) (map[string]string, error) {
	properties := []struct {
		ID       string `db:"id"`
		Type     string `db:"type"`
		Name     string `db:"name"`
		Position string `db:"position"`
		Config   string `db:"config"`
		Deleted  int64  `db:"deleted_at"`
		Deleting int    `db:"deleting"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[property]].[[id]],[[property]].[[type]],[[property]].[[name]],[[property]].[[position]],[[property]].[[config]],
			COALESCE([[trash]].[[deleted_at]],0) AS [[deleted_at]], COALESCE([[trash]].[[deleting]],0) AS [[deleting]]
		FROM {{leafen_database_properties}} AS [[property]]
		LEFT JOIN {{leafen_database_property_trash}} AS [[trash]] ON [[trash]].[[property_id]]=[[property]].[[id]]
		WHERE [[property]].[[page_id]]={:pageId} AND [[property]].[[data_source_id]]={:sourceId}
		ORDER BY [[property]].[[position]],[[property]].[[id]]
	`).Bind(dbx.Params{"pageId": pageID, "sourceId": plan.sourceID}).All(&properties); err != nil {
		return nil, err
	}
	keptByID := map[string]pageHistoryDatabaseProperty{}
	for _, property := range kept.Properties {
		keptByID[property.ID] = property
	}
	reader, err := newDatabasePropertyAccessReader(app, actorID, []string{plan.sourceID})
	if err != nil {
		return nil, err
	}
	types := map[string]string{}
	for _, current := range properties {
		property, inVersion := keptByID[current.ID]
		now := pageHistoryDatabaseProperty{
			ID: current.ID, Type: current.Type, Name: current.Name, Position: current.Position, Config: pageHistoryDatabaseJSON(current.Config),
		}
		if err := reader.refusePropertyEdit(plan.sourceID, current.ID); storageFailure(err) {
			return nil, err
		} else if err != nil {
			if inVersion && current.Deleted == 0 && current.Deleting == 0 && current.Type == property.Type {
				types[property.ID] = property.Type
			}
			differs := inVersion && (current.Deleted != 0 || !pageHistorySameProperty(property, now)) ||
				!inVersion && current.Deleted == 0 && current.Type != graphValueTypeTitle
			if keepProperties || current.Deleting != 0 || !differs {
				continue
			}
			if shown, err := reader.propertyShown(plan.sourceID, current.ID); err != nil {
				return nil, err
			} else if shown {
				plan.kept = append(plan.kept, pageHistoryRevertKept{Field: "properties." + current.ID, Reason: pageHistoryRevertNotAllowed})
			}
			continue
		}
		if keepProperties {
			// They stay as they are; those that read the version's values take them.
			if inVersion && current.Deleted == 0 && current.Deleting == 0 && current.Type == property.Type {
				types[property.ID] = property.Type
			}
			continue
		}
		if !inVersion {
			if current.Deleted == 0 && current.Type != graphValueTypeTitle {
				plan.propertiesAway = append(plan.propertiesAway, current.ID)
			}
			continue
		}
		if current.Deleting != 0 || !pageHistoryPropertyTypeRestorable(current.Type, property.Type) {
			continue
		}
		types[property.ID] = property.Type
		if current.Deleted != 0 {
			plan.propertiesBack = append(plan.propertiesBack, property.ID)
		} else if pageHistorySameProperty(property, now) {
			continue
		}
		plan.schema = append(plan.schema, graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
			ID: property.ID, DataSourceID: plan.sourceID, Type: property.Type, Name: property.Name,
			Position: property.Position, Config: databaseButtonVersionConfig(property.Type, property.Name, property.Config),
		}})
	}
	return types, nil
}

// pageHistoryPropertyTypeRestorable tells whether a property can take back
// the type a version had: one its cells read the same as, or one a type
// change converts its cells to.
func pageHistoryPropertyTypeRestorable(current, then string) bool {
	if graphValueTypesShareRepresentation(current, then) {
		return true
	}
	_, err := newDatabasePropertyConversion(current, then, nil, nil, databasePropertyConversionNames{})
	return err == nil
}
