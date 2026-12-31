package app

import (
	"database/sql"
	"encoding/hex"
	"errors"
	"maps"
	"slices"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An export holds what the person exporting may see under the databases'
// property access rules (database_property_access.go): a property shown to
// nobody in their place leaves its database, and a value they may not see —
// or a formula or rollup reading one — is left out of each row, and a
// discussion on one out of its page's (comment_closed_values.go). A view
// filtering, sorting or grouping by such a property shows no rows, as its
// screen shows them none (viewRows): every row in its place told the file's
// readers more than the view does.

// applyPropertyAccess takes from the document what its principal may not see:
// of every database it holds a property or a row of, a single page's of a
// database it holds nothing else of too. Rules that can't be read fail the
// export, which then writes nothing.
func (document *workspaceExportDocument) applyPropertyAccess(app core.App) error {
	if err := document.withoutClosedComments(app); err != nil {
		return err
	}
	sources, rowIDs := workspaceExportSortedKeys(document.Properties), []string{}
	for _, source := range workspaceExportSortedKeys(document.Rows) {
		if _, known := document.Properties[source]; !known {
			sources = append(sources, source)
		}
		for _, row := range document.Rows[source] {
			rowIDs = append(rowIDs, row.ID)
		}
	}
	sort.Strings(sources)
	reader, err := newDatabasePropertyAccessReaderOfRows(app, document.Principal, sources, rowIDs)
	if err != nil || reader == nil {
		return err
	}
	document.Access = reader
	for _, source := range sources {
		restricted := reader.restrictedProperties(source)
		if len(restricted) == 0 {
			continue
		}
		for _, row := range document.Rows[source] {
			values := row.Values
			accessRow := &databasePropertyAccessRow{ID: row.ID, CreatedBy: row.CreatedBy, People: func(propertyID string) []string {
				return peopleInGraphValue(values[propertyID])
			}}
			hidden := []string{}
			for _, propertyID := range restricted {
				level, err := reader.level(source, propertyID, accessRow)
				if err != nil {
					return err
				}
				if !propertyAccessShowsValues(level) {
					hidden = append(hidden, propertyID)
				}
			}
			for _, propertyID := range hidden {
				delete(row.Values, propertyID)
				if row.Hidden == nil {
					row.Hidden = map[string]bool{}
				}
				row.Hidden[propertyID] = true
			}
		}
		kept := document.Properties[source][:0]
		for _, property := range document.Properties[source] {
			if reader.restricted(source, property.ID) {
				shown, err := reader.propertyShown(source, property.ID)
				if err != nil {
					return err
				}
				if !shown {
					continue
				}
			}
			kept = append(kept, property)
		}
		document.Properties[source] = kept
	}
	return nil
}

// withoutClosedComments takes from the document the discussions on values its
// principal may not see.
func (document *workspaceExportDocument) withoutClosedComments(app core.App) error {
	sight := newDatabaseValueSight(app, document.Principal)
	for pageID, comments := range document.Comments {
		closed := map[string]bool{}
		for _, comment := range comments {
			body, _ := comment.Body.(map[string]any)
			if propertyID := mapString(body, "propertyId"); propertyID != "" && comment.ParentID == "" {
				shown, err := sight.shows(comment.RowID, propertyID)
				if err != nil {
					return err
				}
				closed[comment.ID] = !shown
			}
		}
		document.Comments[pageID] = slices.DeleteFunc(comments, func(comment *workspaceExportDocComment) bool {
			return closed[comment.ID] || closed[comment.ParentID]
		})
	}
	return nil
}

// withoutHiddenRows takes from the document the unlinked items its
// principal has no role in (database_row_unlinked_access.go), with their
// pages' bodies and comments.
func (document *workspaceExportDocument) withoutHiddenRows(app core.App) error {
	sources := make([]string, 0, len(document.Rows))
	for id := range document.Rows {
		sources = append(sources, id)
	}
	sort.Strings(sources)
	access, err := loadDatabaseRowAccess(app, document.Principal, sources)
	if err != nil || access == nil {
		return err
	}
	for pageID, comments := range document.Comments {
		document.Comments[pageID] = slices.DeleteFunc(comments, func(comment *workspaceExportDocComment) bool {
			return access.hides(comment.RowID)
		})
	}
	for source, rows := range document.Rows {
		kept := rows[:0]
		for _, row := range rows {
			if access.hides(row.ID) {
				delete(document.RowByID, row.ID)
				delete(document.RowBlocks, row.ID)
				continue
			}
			kept = append(kept, row)
		}
		document.Rows[source] = kept
	}
	return nil
}

// workspaceExportArchiveAccess filters a native archive's items the same
// way, and leaves out every item of an unlinked item its principal has no
// role in: the item, its page's body and document, and its comments. A file
// only what it leaves out names stays out with it (files).
type workspaceExportArchiveAccess struct {
	app       core.App
	principal string
	readers   map[string]*databasePropertyAccessReader
	// rows: each unlinked item's source's access, by source; hidden: what
	// was decided of each page or item seen.
	rows   map[string]*databaseRowAccess
	hidden map[string]bool
	// settings tells the settings as the principal reads them (settings_as_shown.go).
	settings *settingsSight
	// closes is the principal's closer for the mentions the archive holds
	// (workspace_export_archive_mentions.go).
	closes func() searchMentionCloser
	quotes workspaceExportArchiveQuotes
	files  workspaceExportArchiveFiles
}

// workspaceExportArchiveFiles are the files the archive's items name, and
// those named by what it leaves out, by ID.
type workspaceExportArchiveFiles struct{ named, closed map[string]struct{} }

// leavesOut is whether the archive holds neither the file nor its name: only
// what its principal may not see names it.
func (files workspaceExportArchiveFiles) leavesOut(fileID string) bool {
	if _, closed := files.closed[fileID]; !closed {
		return false
	}
	_, named := files.named[fileID]
	return !named
}

func newWorkspaceExportArchiveAccess(app core.App, principal string, payload workspaceExportJobPayload) *workspaceExportArchiveAccess {
	settings := newSettingsSight(app, principal)
	settings.whole = payload.moves()
	if scope, keyed := parseUserKeyScope(payload.KeyScope); keyed {
		settings.scope = scope
	}
	return &workspaceExportArchiveAccess{app: app, principal: principal, settings: settings, readers: map[string]*databasePropertyAccessReader{},
		rows: map[string]*databaseRowAccess{}, hidden: map[string]bool{}, closes: readerCloser(app, principal),
		quotes: workspaceExportArchiveQuotes{whole: payload.Scope.Kind == workspaceExportScopeWorkspace},
		files:  workspaceExportArchiveFiles{named: map[string]struct{}{}, closed: map[string]struct{}{}}}
}

// rowHidden is whether the page or item is an unlinked item the principal
// has no role in.
func (access *workspaceExportArchiveAccess) rowHidden(rowID string) (bool, error) {
	if rowID == "" {
		return false, nil
	}
	if hidden, known := access.hidden[rowID]; known {
		return hidden, nil
	}
	var source string
	err := access.app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_rows}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": rowID}).Row(&source)
	if errors.Is(err, sql.ErrNoRows) {
		access.hidden[rowID] = false
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return access.rowHiddenIn(source, rowID)
}

// rowHiddenIn is rowHidden for an item of a data source known.
func (access *workspaceExportArchiveAccess) rowHiddenIn(source, rowID string) (bool, error) {
	rows, known := access.rows[source]
	if !known {
		var err error
		if rows, err = loadDatabaseRowAccess(access.app, access.principal, []string{source}); err != nil {
			return false, err
		}
		access.rows[source] = rows
	}
	access.hidden[rowID] = rows.hides(rowID)
	return access.hidden[rowID], nil
}

func (access *workspaceExportArchiveAccess) reader(dataSourceID string) (*databasePropertyAccessReader, error) {
	if reader, known := access.readers[dataSourceID]; known {
		return reader, nil
	}
	reader, err := newDatabasePropertyAccessReader(access.app, access.principal, []string{dataSourceID})
	if err != nil {
		return nil, err
	}
	access.readers[dataSourceID] = reader
	return reader, nil
}

// keep is whether the archive keeps the item, taking from a row what the
// principal may not see, and noting the files that leaves unnamed.
func (access *workspaceExportArchiveAccess) keep(item workspaceExportInventoryItem) (bool, error) {
	kept, err := access.keeps(item)
	if err == nil && !kept {
		workspaceFileIDsNamed(item.Value, access.files.closed)
	}
	return kept, err
}

func (access *workspaceExportArchiveAccess) keeps(item workspaceExportInventoryItem) (bool, error) {
	owner := ""
	switch item.Kind {
	case workspaceExportItemRow:
		owner = mapString(item.Value, "id")
	case workspaceExportItemRowPageBlock, workspaceExportItemRowBlockTrash:
		owner = mapString(item.Value, "rowId")
	case workspaceExportItemYgo:
		owner = mapString(item.Value, "pageId")
	case workspaceExportItemComment:
		// A database page's is kept on the page holding its database.
		owner = mapString(item.Value, "targetId")
	}
	if hidden, err := access.rowHidden(owner); err != nil || hidden {
		return false, err
	}
	if item.Kind == workspaceExportItemComment {
		// The export of a discussion on a value is of that value (comment_closed_values.go).
		err := refuseClosedComment(access.app, access.principal, mapString(item.Value, "id"))
		if errors.Is(err, errCommentNotFound) {
			return false, nil
		}
		return err == nil, err
	}
	if shown, err := access.settingsAsShown(item); err != nil || !shown {
		return false, err
	}
	if item.Kind != workspaceExportItemProperty && item.Kind != workspaceExportItemRow && item.Kind != workspaceExportItemTemplate {
		return true, nil
	}
	source := mapString(item.Value, "dataSourceId")
	reader, err := access.reader(source)
	if err != nil || reader == nil {
		return err == nil, err
	}
	if item.Kind == workspaceExportItemProperty {
		propertyID := mapString(item.Value, "id")
		if !reader.restricted(source, propertyID) {
			return true, nil
		}
		return reader.propertyShown(source, propertyID)
	}
	if item.Kind == workspaceExportItemTemplate {
		return true, access.templateAsShown(reader, source, item.Value)
	}
	values, _ := item.Value["values"].(map[string]any)
	before := maps.Clone(values)
	if err := reader.redactRowItem(source, item.Value); err != nil {
		return false, err
	}
	for propertyID, value := range before {
		if _, shown := values[propertyID]; !shown {
			workspaceFileIDsNamed(map[string]any{propertyID: value}, access.files.closed)
		}
	}
	// The archive keeps a row's stored shape; what was hidden is just absent.
	delete(item.Value, "hiddenValues")
	delete(item.Value, "readOnlyValues")
	delete(item.Value, "emptyValues")
	return true, nil
}

// settingsAsShown puts the settings an item holds as the principal reads them
// (settings_as_shown.go): a button goes without the steps closed to them, and
// an automation that waits on such a property or has such a step, which
// brought back would do something else, isn't kept.
func (access *workspaceExportArchiveAccess) settingsAsShown(item workspaceExportInventoryItem) (bool, error) {
	source := mapString(item.Value, "dataSourceId")
	switch item.Kind {
	case workspaceExportItemBlock:
		return true, access.blockStepsAsShown(mapString(item.Value, "pageId"), item.Value)
	case workspaceExportItemRowPageBlock:
		return true, access.blockStepsAsShown(mapString(item.Value, "rowId"), item.Value)
	case workspaceExportItemBlockTrash, workspaceExportItemRowBlockTrash:
		snapshot, _ := item.Value["snapshot"].(map[string]any)
		return true, access.blockStepsAsShown(firstNonempty(mapString(item.Value, "rowId"), mapString(item.Value, "pageId")), snapshot["blocks"])
	case workspaceExportItemTemplate:
		return true, access.blockStepsAsShown(mapString(item.Value, "id"), item.Value["blocks"])
	case workspaceExportItemYgo:
		return true, access.structureStepsAsShown(item.Value)
	case workspaceExportItemProperty:
		config, _ := item.Value["config"].(map[string]any)
		if mapString(item.Value, "type") == graphValueTypeButton {
			_, err := access.settings.withoutClosedSteps(config, buttonPropertyStepsKey, stepsPlace{dataSourceID: source})
			return true, err
		}
		_, err := access.settings.propertyConfig(source, mapString(item.Value, "id"), mapString(item.Value, "type"), config)
		delete(config, formulaClosedReadsKey)
		return true, err
	case workspaceExportItemView:
		err := access.settings.view(item.Value)
		delete(item.Value, settingsUseClosedKey)
		return true, err
	case workspaceExportItemDatabaseAutomation:
		if closed, err := access.settings.closed(item.Value["trigger"], source, unnamed); err != nil || closed {
			return false, err
		}
		steps, _ := item.Value["actionDocument"].(map[string]any)
		closed, err := access.settings.steps(steps, stepsPlace{dataSourceID: source, automation: true})
		return !closed, err
	}
	return true, nil
}

// blockStepsAsShown puts the steps of the buttons among a page's blocks, one or
// a list of them, as the archive keeps them.
func (access *workspaceExportArchiveAccess) blockStepsAsShown(pageID string, blocks any) error {
	if list, ok := blocks.([]any); ok {
		for _, block := range list {
			if err := access.blockStepsAsShown(pageID, block); err != nil {
				return err
			}
		}
		return nil
	}
	block, _ := blocks.(map[string]any)
	content, _ := block["content"].(map[string]any)
	_, err := access.settings.withoutClosedSteps(content, buttonBlockStepsKey, stepsPlace{pageID: pageID})
	return err
}

// structureStepsAsShown does so in a page's structure document, a V1 update in
// hex, which holds its blocks again.
func (access *workspaceExportArchiveAccess) structureStepsAsShown(value map[string]any) error {
	state, err := hex.DecodeString(mapString(value, "structuralStateHex"))
	if err != nil || len(state) == 0 {
		return nil
	}
	pageID := mapString(value, "pageId")
	shown, err := structureStepsRead(state, pageID, func(block map[string]any) (bool, error) {
		content, _ := block["content"].(map[string]any)
		return access.settings.withoutClosedSteps(content, buttonBlockStepsKey, stepsPlace{pageID: pageID})
	})
	if err == nil {
		value["structuralStateHex"] = hex.EncodeToString(shown)
	}
	return err
}

// templateAsShown takes from a database template the values it gives its new
// pages in properties whose values the principal may not see.
func (access *workspaceExportArchiveAccess) templateAsShown(reader *databasePropertyAccessReader, source string, template map[string]any) error {
	given, _ := template["properties"].(map[string]any)
	spans, _ := template["propertySpans"].(map[string]any)
	for propertyID, value := range given {
		if !reader.restricted(source, propertyID) {
			continue
		}
		level, err := reader.level(source, propertyID, nil)
		if err != nil {
			return err
		}
		if !propertyAccessShowsValues(level) {
			workspaceFileIDsNamed(map[string]any{propertyID: value}, access.files.closed)
			delete(given, propertyID)
			delete(spans, propertyID)
		}
	}
	return nil
}

// hides is whether the row's value is one the principal may not see.
func (document *workspaceExportDocument) hides(property *workspaceExportDocProperty, row *workspaceExportDocRow) bool {
	return row.Hidden[property.ID]
}
