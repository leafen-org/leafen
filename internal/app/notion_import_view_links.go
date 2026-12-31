package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The link phase makes each staged Notion view once every property of its
// database exists, in the database's tab order. The first view that is a tab
// replaces the table the database was made with and becomes the view its
// block shows. A dashboard lays out the widgets the import brought over; a
// widget whose dashboard did not come over becomes a tab. A setting Leafen
// refuses as the view API would leaves the view with the rest of its place.

// notionImportViewNativeID is the ID a staged view takes; a dashboard and its
// widgets name each other by it before both are made.
func notionImportViewNativeID(jobID, sourceID string) string {
	return notionImportLinkedPropertyID(jobID, sourceID)
}

// stagedView reads a staged view's plan, or nil when the import did not
// stage the view.
func (linker *notionImportLinker) stagedView(sourceID string) (*notionImportViewPlan, error) {
	if plan, found := linker.views[sourceID]; found {
		return plan, nil
	}
	texts := []string{}
	if err := linker.app.DB().NewQuery(`
		SELECT [[text]] FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[source_id]]={:sourceId} AND [[kind]]='view'
	`).Bind(dbx.Params{"jobId": linker.job.ID, "sourceId": sourceID}).Column(&texts); err != nil {
		return nil, err
	}
	var plan *notionImportViewPlan
	if len(texts) == 1 {
		plan = &notionImportViewPlan{}
		if json.Unmarshal([]byte(texts[0]), plan) != nil {
			plan = nil
		}
	}
	linker.views[sourceID] = plan
	return plan, nil
}

func (linker *notionImportLinker) viewConverter(dataSourceID, dataSourceKey, pageID string) (*notionImportViewConverter, error) {
	if converter, found := linker.converters[dataSourceID]; found {
		return converter, nil
	}
	converter, err := newNotionImportViewConverter(linker.app, dataSourceID, pageID, func(id string) (string, bool) {
		rowID, err := linker.lookup(id, "row")
		return rowID, err == nil && rowID != ""
	})
	if err != nil {
		return nil, err
	}
	staged := []struct {
		SourceID string `db:"source_id"`
		Title    string `db:"title"`
	}{}
	if err := linker.app.DB().NewQuery(`
		SELECT [[source_id]], [[title]] FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[kind]] IN ('property','issue') AND [[parent_source_id]]={:key}
			AND instr([[source_id]], ':property:')>0
	`).Bind(dbx.Params{"jobId": linker.job.ID, "key": dataSourceKey}).All(&staged); err != nil {
		return nil, err
	}
	converter.sourceProperties = make(map[string]bool, 2*len(staged))
	names := make(map[string]string, len(staged))
	for _, property := range staged {
		_, notionID, _ := strings.Cut(property.SourceID, ":property:")
		notionID, _, _ = strings.Cut(notionID, "#")
		names[notionImportPropertyKey(notionID)] = property.Title
		converter.sourceProperties[notionImportPropertyKey(notionID)] = true
		converter.sourceProperties[notionImportPropertyKey(property.Title)] = true
	}
	if err := linker.gatheredViewProperties(converter, dataSourceKey); err != nil {
		return nil, err
	}
	if err := linker.knowSubitems(converter, dataSourceKey, dataSourceID, names); err != nil { // notion_import_subitems.go
		return nil, err
	}
	if converter.subitems != nil {
		converter.subitemsArranged = notionImportSubitemsArranged(linker.app, dataSourceID, linker.subitemsNamedBefore(*converter.subitems),
			func() bool { return converter.subitemsPlaced })
		if converter.subitemsFormer = linker.subitemBefore(*converter.subitems); converter.subitemsUnread != nil && converter.subitemsUnread.subitems != nil {
			converter.subitemsFormer = linker.subitemUnread(*converter.subitemsUnread.subitems) // notion_migration_formats_subitems.go
		}
	}
	staging, err := notionBundleStagingID(linker.app, linker.payload.ConnectionID)
	if err != nil {
		return nil, err
	}
	converter.ordersLater = staging != ""
	linker.converters[dataSourceID] = converter
	return converter, nil
}

// view makes the native view a staged Notion view stands for.
func (linker *notionImportLinker) view(source storedNotionSource) error {
	plan := notionImportViewPlan{}
	if err := json.Unmarshal([]byte(source.Text), &plan); err != nil {
		return err
	}
	linker.views[source.SourceID] = &plan
	// A merged database's views aren't made; its rows show in its target's.
	if _, merged := linker.run.mergeTarget(source.ParentSourceID); merged {
		return nil
	}
	// A view made before, by a migration's earlier run, stays as it is but
	// for what that run brought short (notion_import_corrections.go), unless
	// Notion changed it since: then it takes Notion's settings again, as a row
	// takes its values (what changed in Notion comes again).
	existing, err := linker.lookup(source.SourceID, "view")
	if err != nil {
		return err
	}
	if existing != "" {
		// A linked one Notion turned into a page since (notion_import_linked_full_page.go).
		if err := linker.fitLinkedOwnPage(plan); err != nil {
			return err
		}
		if changed, err := linker.viewChangedSince(source); err != nil {
			return err
		} else if !changed {
			// Unless it is a dashboard a run before widgets came left empty.
			if bare, err := linker.dashboardLeftBare(source, plan, existing); err != nil {
				return err
			} else if !bare {
				return linker.correctView(source, plan, existing)
			}
		}
	}
	// A linked database's dashboard stands on the source of a widget that came
	// (notion_import_dashboards.go).
	if err := linker.dashboardSource(source, &plan); err != nil {
		return err
	}
	dataSourceKey := source.ParentSourceID
	if plan.DataSourceKey != "" {
		dataSourceKey = plan.DataSourceKey
	}
	dataSourceID, err := linker.lookup(dataSourceKey, "data_source")
	if err != nil {
		return err
	}
	reasons := notionImportViewReasons{}
	var linked *linkedViewPlace
	if plan.LinkedBlock != "" {
		if linked, err = linker.linkedViewPlace(plan); err != nil || linked == nil {
			return err
		}
		if linked.gone {
			return linker.goneLinkedBlock(plan, linked)
		}
		if linked.dataSourceID == "" {
			return linker.dropLinkedBlock(plan, linked, source.Sequence)
		}
	} else if notionImportViewLinksSource(source, plan) {
		// A database's own tab or widget over another database's source.
		if linked, err = linker.ownDatabasePlace(source, plan); err != nil || linked == nil {
			return err
		}
	}
	// A form lives in the database that holds its source.
	if linked != nil && plan.Type == graphViewTypeForm {
		plan.Type = graphViewTypeTable
		reasons.add(notionImportIssueViewSettingOmitted)
	}
	if dataSourceID == "" {
		return nil
	}
	pageID, err := linker.dataSourcePage(dataSourceID)
	if err != nil {
		return err
	}
	converter, err := linker.viewConverter(dataSourceID, dataSourceKey, pageID)
	if err != nil {
		return err
	}
	base := withNotionImportTitleHidden(importViewBase(nil), plan)
	if existing != "" {
		if err := linker.keepRowOrder(existing, base); err != nil {
			return err
		}
	}
	if err := linker.knowViewSubitems(converter, source.SourceID); err != nil { // notion_import_subitem_order.go
		return err
	}
	if plan.DashboardViewID != "" {
		dashboardSource := notionImportViewSourceID(source.ParentSourceID, plan.DashboardViewID)
		dashboard, err := linker.stagedView(dashboardSource)
		if err != nil {
			return err
		}
		if dashboard != nil && dashboard.Type == graphViewTypeDashboard {
			if base["dashboardViewId"], err = linker.viewID(dashboardSource); err != nil {
				return err
			}
		} else {
			reasons.add(notionImportIssueViewSettingOmitted)
		}
	}
	config, converted, err := converter.config(plan, base)
	if err != nil {
		return err
	}
	for reason := range converted {
		reasons.add(reason)
	}
	if plan.Type == graphViewTypeDashboard {
		if config, err = linker.dashboardLayout(source, plan, config, reasons); err != nil {
			return err
		}
	}
	name, named := notionImportViewOwnName(plan.Name)
	if named {
		if config, err = withViewNameGiven(config, name); err != nil {
			return err
		}
	}
	view := &graphDatabaseView{
		ID: notionImportViewNativeID(linker.job.ID, source.SourceID), DataSourceID: dataSourceID, Type: plan.Type,
		Name: name, Position: fmt.Sprintf("p%010d", source.Position), Config: config,
	}
	if existing != "" {
		position, kept, err := linker.keptView(existing, dataSourceID)
		if err != nil || !kept {
			return err
		}
		view.ID, view.Position = existing, position
	}
	operations, references := []graphOperation{}, notionGraphApplyReferences{}
	if linked != nil {
		view.ContainerID, pageID = linked.block.ID, linked.block.PageID
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertView, View: view})
		sourceTitle, err := linker.sourceTitle(dataSourceID)
		if err != nil {
			return err
		}
		if references, err = linked.references(linker.app, view); err != nil {
			return err
		}
		if block, first := linked.blockOperation(view.ID, sourceTitle); first {
			operations = append([]graphOperation{block}, operations...)
		} else if block, members, err := linked.memberOperation(linker.app, linker.payload.AuthorityOwnerID, linker.job.WorkspaceID, view.ID); err != nil {
			return err
		} else if block != nil {
			// A view of another source makes it one of the block's members.
			operations = append([]graphOperation{*block}, operations...)
			maps.Copy(references.sources, members)
		}
	} else if existing != "" {
		operations = []graphOperation{{Kind: graphOperationKindUpsertView, View: view}}
	} else if operations, err = linker.viewOperations(source, plan, view); err != nil {
		return err
	}
	_, err = validateGraphMutationWithAllReferenceCachesMode(
		linker.app, linker.payload.AuthorityOwnerID, linker.job.WorkspaceID, pageID, operations,
		nil, references.sources, nil, references.properties, nil, nil, false, false,
	)
	var refused *graphRequestError
	if errors.As(err, &refused) && refused.status == http.StatusBadRequest {
		view.Config = notionImportJSON(base)
		reasons.add(notionImportIssueViewSettingOmitted)
	} else if err != nil {
		return err
	}
	batch, err := loadStructuralMutationBatch(linker.app, pageID, linker.documents)
	if err != nil {
		return err
	}
	if err := applyNotionGraphOperationsWith(
		linker.app, batch, linker.payload.AuthorityOwnerID, linker.job.WorkspaceID, pageID, linker.job.Owner,
		operations, references,
	); err != nil {
		rejected := &notionImportRefusedError{}
		if linked != nil && errors.As(err, &rejected) {
			// One Leafen won't take is reported where it stood, as one whose
			// source did not come over.
			return linker.dropLinkedBlock(plan, linked, source.Sequence)
		}
		return err
	}
	for _, reason := range reasons.sorted() {
		if err := recordNotionImportViewIssue(linker.app, linker.job.ID, source.SourceID, reason); err != nil {
			return err
		}
	}
	if err := keepNotionImportViewDropped(linker.app, linker.payload.MigrationID, linker.job.WorkspaceID, source.SourceID, view.ID, reasons); err != nil {
		return err
	} else if err := linker.subitemsOn(converter, dataSourceID); err != nil { // notion_import_subitems.go
		return err
	} else if err := linker.keepViewSubitems(converter, source.SourceID, view.ID, view.Type, notionImportViewSettings(view.Config)); err != nil {
		return err
	}
	if existing != "" {
		if err := takeNotionMigrationSource(linker.app, linker.payload, linker.job.ID, source.SourceID, "view"); err != nil {
			return err
		}
		// Made again, it answers for this run's problems alone (notion_import_late.go).
		return forgetNotionMigrationViewIssues(linker.app, linker.payload.MigrationID, source.SourceID)
	}
	return linker.mappings.insert(source.SourceID, view.ID, "view")
}

// viewID is the view a staged view is: the one an earlier run made of it, or
// the one this run makes.
func (linker *notionImportLinker) viewID(sourceID string) (string, error) {
	if id, err := linker.lookup(sourceID, "view"); err != nil || id != "" {
		return id, err
	}
	return notionImportViewNativeID(linker.job.ID, sourceID), nil
}

// viewChangedSince reports whether Notion changed a view an earlier run made:
// the ledger keeps what the run before staged of it (notion_migration_rerun.go).
// One the ledger knows nothing of stays.
func (linker *notionImportLinker) viewChangedSince(source storedNotionSource) (bool, error) {
	if linker.payload.MigrationRerunSince <= 0 {
		return false, nil
	}
	// One showing a property made since takes it (notion_import_late.go).
	if notionImportViewShowsLate(linker.payload, source) {
		return true, nil
	}
	known := ""
	err := linker.app.DB().NewQuery(`
		SELECT [[state]] FROM {{leafen_notion_migration_ledger}}
		WHERE [[migration_id]]={:migrationId} AND [[source_id]]={:sourceId} AND [[kind]]='view'
	`).Bind(dbx.Params{"migrationId": linker.payload.MigrationID, "sourceId": source.SourceID}).Row(&known)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && known != "" && comparedText(known) != comparedText(source.Text), err
}

// keptView reads where a view an earlier run made stands; one a person
// deleted stays gone, and one moved to another database stays as it is.
func (linker *notionImportLinker) keptView(viewID, dataSourceID string) (string, bool, error) {
	stored := struct {
		DataSourceID string `db:"data_source_id"`
		Position     string `db:"position"`
	}{}
	err := linker.app.DB().NewQuery(`SELECT [[data_source_id]],[[position]] FROM {{leafen_database_views}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": viewID}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return stored.Position, stored.DataSourceID == dataSourceID, nil
}

// keepRowOrder keeps in base the row order of a view an earlier run made,
// which Notion's settings don't hold: the rows placed in it stay placed, and
// one made before views kept their own order keeps the database's.
func (linker *notionImportLinker) keepRowOrder(viewID string, base map[string]any) error {
	config := ""
	err := linker.app.DB().NewQuery(`SELECT [[config]] FROM {{leafen_database_views}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": viewID}).Row(&config)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	kept := struct {
		RowOrder []any `json:"rowOrder"`
	}{}
	if json.Unmarshal([]byte(config), &kept) != nil || kept.RowOrder == nil {
		delete(base, "rowOrder")
		return nil
	}
	base["rowOrder"] = kept.RowOrder
	return nil
}

// viewOperations makes a view. The first tab also becomes the view the
// database block shows, and the first tab of each data source removes the
// table the data source was made with; a plan staged before data sources
// had their own first tab removes the database's with its first tab.
func (linker *notionImportLinker) viewOperations(
	source storedNotionSource, plan notionImportViewPlan, view *graphDatabaseView,
) ([]graphOperation, error) {
	operations := []graphOperation{{Kind: graphOperationKindUpsertView, View: view}}
	sourceFirst := plan.SourceFirst || plan.Primary && plan.DataSourceKey == ""
	if !plan.Primary && !sourceFirst {
		return operations, nil
	}
	defaultID, err := linker.lookup(notionImportDefaultViewSourceID(source.ParentSourceID), "view")
	if err != nil {
		return nil, err
	}
	ownDefaultID := defaultID
	if plan.DataSourceKey != "" {
		if ownDefaultID, err = linker.lookup(notionImportDefaultViewSourceID(plan.DataSourceKey), "view"); err != nil {
			return nil, err
		}
	}
	removeOwnDefault := func() []graphOperation {
		if !sourceFirst || ownDefaultID == "" {
			return operations
		}
		return append(operations, graphOperation{
			Kind: graphOperationKindDeleteView, ViewDeletion: &graphDatabaseDelete{ID: ownDefaultID},
		})
	}
	if !plan.Primary {
		return removeOwnDefault(), nil
	}
	blockID, err := linker.lookup(source.ParentSourceID+":block", "block")
	if err != nil || defaultID == "" || blockID == "" {
		return removeOwnDefault(), err
	}
	blocks := []struct {
		ParentID string `db:"parent_id"`
		Position string `db:"position"`
		Content  string `db:"content"`
	}{}
	if err := linker.app.DB().NewQuery(`
		SELECT [[parent_id]], [[position]], [[content]] FROM {{leafen_blocks}} WHERE [[id]] = {:id}
	`).Bind(dbx.Params{"id": blockID}).All(&blocks); err != nil {
		return nil, err
	}
	content := map[string]any{}
	if len(blocks) != 1 || json.Unmarshal([]byte(blocks[0].Content), &content) != nil || content["viewId"] != defaultID {
		return removeOwnDefault(), nil
	}
	content["viewId"] = view.ID
	var parentID *string
	if blocks[0].ParentID != "" {
		parentID = &blocks[0].ParentID
	}
	operations = append(operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: &graphBlock{
		ID: blockID, ParentID: parentID, Position: blocks[0].Position,
		Type: graphBlockTypeInlineDatabase, Content: notionImportJSON(content),
	}})
	return removeOwnDefault(), nil
}

// recordNotionImportViewIssue reports what a view lost, under its database.
func recordNotionImportViewIssue(app core.App, jobID, viewSourceID, reason string) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_notion_import_sources}}
			([[job_id]], [[source_id]], [[kind]], [[parent_source_id]], [[parent_kind]], [[position]], [[title]],
			 [[text]], [[blueprint]], [[discovery_status]], [[discovery_cursor]], [[discovery_position]], [[created]])
		SELECT [[job_id]], [[source_id]] || '#' || {:reason}, 'issue', [[parent_source_id]], {:parentKind},
			[[position]], [[title]], {:reason}, 0, 'complete', '', 0, {:created}
		FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[source_id]]={:sourceId} AND [[kind]]='view'
		ON CONFLICT ([[job_id]], [[source_id]]) DO NOTHING
	`).Bind(dbx.Params{
		"jobId": jobID, "sourceId": viewSourceID, "reason": reason,
		"parentKind": notionImportViewIssueParentKind, "created": time.Now().UTC().UnixMilli(),
	}).Execute()
	return err
}
