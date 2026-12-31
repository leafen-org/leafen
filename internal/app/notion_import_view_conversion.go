package app

import (
	"encoding/json"
	"net/url"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Notion import reads a Notion view into a native view config through the
// normalization the view API uses for the same request (updatedViewConfig),
// so an imported view holds what creating it through the API would. First it
// points each property the view names at the imported property, by Notion's
// property ID or by name, and sets aside what that normalization cannot keep:
// conditions, sorts and settings on properties the import did not bring,
// timestamp conditions, and settings Leafen has no place for. Each setting is
// then applied on its own, so one it refuses leaves the others. What is set
// aside is reported against the view.

type notionImportViewConverter struct {
	scope notionViewFilterScope
	// notionIDs maps each imported property's Notion ID, unescaped, to it.
	notionIDs map[string]string
	// sourceProperties holds what the data source had when it was read: its
	// properties' Notion IDs, unescaped, and names.
	sourceProperties map[string]bool
	// The imported properties as stored.
	stored []notionImportStoredProperty
	// The relation its sub-items nest by, those turning them on made, the one
	// a version before told, and whether views show them and it can't be told
	// (notion_import_subitem_pair.go); whether a view shows them nested
	// (notion_import_subitems.go); and, while a reading that names another
	// relation is still to be matched, how it converts without it
	// (notion_migration_formats_subitems.go).
	subitems       *databaseSubitemPair
	subitemsMade   []databaseSubitemPair
	subitemsBefore *databaseSubitemPair
	subitemsUntold bool
	// subitemsByPair is sub-items taken as on by their relation alone, and
	// subitemsNotSaid the view, by its source's ID, that says nothing tells
	// whether they are (notion_import_subitems_unsaid.go).
	subitemsByPair  bool
	subitemsNotSaid string
	// subitemsRead is a reading of the source's own settings that has the
	// data source: the pair is its word, or none for sub-items off.
	subitemsRead bool
	// subitemsOff is a bundle's word that they are off (notion_bundle_subitems.go).
	subitemsOff    bool
	subitemsShown  bool
	subitemsUnread *notionImportViewConverter
	// subitemsNest is a data source whose sub-items this import turns on, or
	// an earlier run did: its rows nest in every view that doesn't say
	// otherwise. subitemFamilies reads them by the rows they are under,
	// subitemsArranged tells those a person arranged in a view,
	// subitemsFormer the rows that were ones to the run before, and
	// subitemsPlaced whether that run placed them in the view being converted
	// (notion_import_subitem_order.go).
	subitemsNest     bool
	subitemFamilies  func() ([]notionImportSubitemFamily, error)
	subitemsArranged func(notionImportSubitemFamily, []string) (bool, error)
	subitemsFormer   func(rowID string) (bool, error)
	subitemsPlaced   bool
	// ordersLater is a bundle's, whose views take the order of their rows,
	// sub-items too, once they are made (notion_bundle_row_orders.go).
	ordersLater bool
	// before is the conversion it converts as before of, to tell what an
	// earlier one brought short (asOf, notion_import_corrections.go); 0 as
	// this Leafen does.
	before int
}

// asOf is the converter as it converted by an earlier conversion.
func (converter *notionImportViewConverter) asOf(conversion int) *notionImportViewConverter {
	earlier := *converter
	earlier.before = conversion + 1
	if earlier.lacks(2) {
		told := earlier.subitemsBefore != nil && earlier.subitems != nil && *earlier.subitemsBefore == *earlier.subitems
		earlier.subitems, earlier.subitemsNest, earlier.subitemsMade = earlier.subitemsBefore, earlier.subitemsNest && told, nil
		if earlier.subitemsBefore != nil {
			earlier.subitemsMade = []databaseSubitemPair{*earlier.subitemsBefore}
		}
	}
	if earlier.lacks(3) {
		earlier.subitemsNotSaid = ""
		earlier.subitemsNest, earlier.subitemsShown = earlier.subitemsNest && !earlier.subitemsByPair, earlier.subitemsShown && !earlier.subitemsByPair
	}
	return &earlier
}

// lacks reports whether it converts as before a conversion, and so without
// what that one brought.
func (converter *notionImportViewConverter) lacks(conversion int) bool {
	return converter.before != 0 && converter.before <= conversion
}

// inSource reports whether the data source had the property a view names.
func (converter *notionImportViewConverter) inSource(reference any) bool {
	text, _ := reference.(string)
	return text != "" && converter.sourceProperties[notionImportPropertyKey(text)]
}

func newNotionImportViewConverter(
	app core.App, dataSourceID, pageID string, rowToNative func(string) (string, bool),
) (*notionImportViewConverter, error) {
	properties, err := notionViewScopeProperties(app, dataSourceID, pageID)
	if err != nil {
		return nil, err
	}
	stored := []notionImportStoredProperty{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[config]] FROM {{leafen_database_properties}}
		WHERE [[data_source_id]]={:dataSourceId} AND [[page_id]]={:pageId}
	`).Bind(dbx.Params{"dataSourceId": dataSourceID, "pageId": pageID}).All(&stored); err != nil {
		return nil, err
	}
	converter := &notionImportViewConverter{scope: newNotionViewFilterScope(properties), notionIDs: map[string]string{}}
	// Once for all the views of the data source it makes.
	converter.subitemFamilies = sync.OnceValues(func() ([]notionImportSubitemFamily, error) {
		return notionImportSubitemFamilies(app, dataSourceID, converter.subitems)
	})
	// A view lists every property it shows or hides, however many, and its
	// filter is read as Notion's views give it.
	converter.scope.wholePropertyLists = true
	converter.scope.readsNotionForm = true
	for _, property := range stored {
		config := struct {
			NotionPropertyID string `json:"notionPropertyId"`
		}{}
		if _, visible := converter.scope.byID[property.ID]; !visible {
			continue
		}
		converter.stored = append(converter.stored, property)
		if json.Unmarshal([]byte(property.Config), &config) == nil && config.NotionPropertyID != "" {
			converter.notionIDs[notionImportPropertyKey(config.NotionPropertyID)] = property.ID
		}
	}
	// A person is the imported person until someone maps it to a member, as
	// in the rows' values; "me" is whoever looks at the view.
	converter.scope.userToNative = func(id string) (string, bool) {
		id = strings.TrimSpace(id)
		return notionMigrationKeptID(id), id != ""
	}
	converter.scope.rowToNative = rowToNative
	return converter, nil
}

// notionImportPropertyKey is a Notion property ID as Notion writes it
// unescaped; a view and its database may escape the same ID differently.
func notionImportPropertyKey(id string) string {
	if unescaped, err := url.PathUnescape(id); err == nil {
		return unescaped
	}
	return id
}

// property finds the imported property a Notion view names.
func (converter *notionImportViewConverter) property(reference any) (notionViewProperty, bool) {
	text, _ := reference.(string)
	if text == "" {
		return notionViewProperty{}, false
	}
	if id, found := converter.notionIDs[notionImportPropertyKey(text)]; found {
		return converter.scope.byID[id], true
	}
	property, found := converter.scope.byName[text]
	return property, found
}

// importViewPlacedRowsMax is how many rows a view an import makes places at
// most. A view's settings travel whole, and a file import stages a view in
// one chunk (workspaceImportStagedChunkBytes), so a file of more rows than
// this keeps the database's one order: its rows in the file's order, by their
// positions, and a row made later at the end.
const importViewPlacedRowsMax = 20000

// importViewBase is what a view an import makes starts from — every view of a
// Notion import, the tables a database is made with, a CSV's or an export
// ZIP's database: its own row order (the web's viewRowOrder.ts) with the rows
// placed whose order the import knows, in that order. A file gives its rows'
// order, and Notion's CSV import places them so (seen 2026-11-12): they show
// in the file's order, a row made later through the API follows them all,
// newest first, and New puts its row on top. Notion's API doesn't give the
// order people arranged a view's rows in
// (notionImportIssueViewRowOrderUnavailable), so a Notion import places
// none: the rows show newest first, as the API lists them, and a row made
// later — through the API, MCP, New or another view — takes the place it
// takes in a Notion view with none placed: the top (seen 2026-11-12).
func importViewBase(placed []string) map[string]any {
	if len(placed) > importViewPlacedRowsMax {
		return map[string]any{}
	}
	return map[string]any{"rowOrder": append([]string{}, placed...)}
}

// config reads a staged Notion view into a native view config over base,
// with the reasons for what it left out.
func (converter *notionImportViewConverter) config(
	plan notionImportViewPlan, base map[string]any,
) (json.RawMessage, notionImportViewReasons, error) {
	reasons := notionImportViewReasons{}
	if converter.subitemsNotSaid != "" && converter.subitemsNotSaid == plan.ID {
		reasons.add(notionImportIssueViewSubitemsNotSaid)
	}
	current, err := json.Marshal(base)
	if err != nil {
		return nil, nil, err
	}
	apply := func(filter, sorts, quickFilters, configuration json.RawMessage) {
		next, err := converter.scope.updatedViewConfig(plan.Type, string(current), filter, sorts, quickFilters, configuration)
		if err != nil {
			reasons.add(notionImportIssueViewSettingOmitted)
			return
		}
		current = next
	}
	if plan.Truncated {
		reasons.add(notionImportIssueViewSettingOmitted)
	}
	// A filter the view's settings refuse whole keeps the conditions they
	// take one by one: one that can't stand doesn't take the others along.
	if filter := converter.filter(plan.Filter, reasons); filter != nil {
		if kept := converter.filterParts(plan.Type, string(current), filter, reasons); kept != nil {
			apply(kept, nil, nil, nil)
		}
	}
	if sorts := converter.sorts(plan.Sorts, reasons); sorts != nil {
		apply(nil, sorts, nil, nil)
	}
	for _, quickFilter := range converter.quickFilters(plan.QuickFilters, reasons) {
		apply(nil, nil, quickFilter, nil)
	}
	for _, field := range converter.configuration(plan.Type, plan.Configuration, reasons) {
		apply(nil, nil, nil, field)
	}
	// Notion doesn't say whether a view's filter bar is open. It stands closed,
	// with the filter and sort buttons blue, as a new view's does.
	config := map[string]any{}
	if err := json.Unmarshal(current, &config); err != nil {
		return nil, nil, err
	}
	config["filterBarHidden"] = true
	converter.subitemPairHidden(plan, config)                          // notion_import_subitems.go
	if err := converter.placeSubitems(plan.Type, config); err != nil { // notion_import_subitem_order.go
		return nil, nil, err
	}
	// Nor whether a board wraps its cards. It does until someone turns it off,
	// as a new board's (seen 2026-11-05: a board made through its API wraps).
	if plan.Type == graphViewTypeBoard {
		config["wrap"] = true
	}
	if current, err = json.Marshal(config); err != nil {
		return nil, nil, err
	}
	return current, reasons, nil
}

func notionImportJSON(value any) json.RawMessage {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return encoded
}
