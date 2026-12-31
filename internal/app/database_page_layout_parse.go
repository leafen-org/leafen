package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// parseDatabasePageLayout reads a layout strictly and checks it against the
// data source's properties (checkDatabasePageLayout).
func parseDatabasePageLayout(app core.App, raw json.RawMessage, pageID, dataSourceID, workspaceID string) (databasePageLayout, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	layout := databasePageLayout{}
	if err := decoder.Decode(&layout); err != nil {
		return layout, refuse(errDatabasePageLayoutInvalid, "%s", databasePageLayoutDecodeReason(err))
	}
	properties, err := databasePageLayoutProperties(app, pageID, dataSourceID, " AND "+databasePropertyNotTrashedSQL("[[id]]"))
	if err != nil {
		return layout, err
	}
	return checkDatabasePageLayout(app, layout, properties, pageID, dataSourceID, workspaceID)
}

// databasePageLayoutProperties are a data source's properties by type, those
// a condition keeps.
func databasePageLayoutProperties(app core.App, pageID, dataSourceID, condition string) (map[string]string, error) {
	params := dbx.Params{"source": dataSourceID, "page": pageID}
	pages, err := databasePartPagesSQL(app, params, "page")
	if err != nil {
		return nil, err
	}
	rows := []struct {
		ID   string `db:"id"`
		Type string `db:"type"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[type]] FROM {{leafen_database_properties}}
		WHERE [[data_source_id]] = {:source} AND [[page_id]] IN (` + pages + `)` + condition).
		Bind(params).All(&rows); err != nil {
		return nil, err
	}
	properties := make(map[string]string, len(rows))
	for _, row := range rows {
		properties[row.ID] = row.Type
	}
	return properties, nil
}

// checkDatabasePageLayout checks a layout against its data source's
// properties: the one property group, the one content module on the page,
// each property placed once, the title nowhere but the heading. A refusal
// names the field (layout.page[1].propertyId …) and why.
func checkDatabasePageLayout(
	app core.App, layout databasePageLayout, properties map[string]string, pageID, dataSourceID, workspaceID string,
) (databasePageLayout, error) {
	placed := map[string]string{}
	// place is why a property can't stand at field, or "".
	place := func(field, id string) string {
		kind, found := properties[id]
		switch {
		case !found:
			return fmt.Sprintf("%s names no property of the data source", field)
		case kind == "title":
			return fmt.Sprintf("%s is the title, which stays in the heading", field)
		case placed[id] != "":
			return fmt.Sprintf("%s is placed at %s already: each property stands in one place", field, placed[id])
		}
		placed[id] = field
		return ""
	}
	heading := layout.Heading
	if len(heading.Pinned) > databasePageLayoutMaxPinned {
		return layout, databasePageLayoutRefused("heading.pinned holds %d properties, over %d", len(heading.Pinned), databasePageLayoutMaxPinned)
	}
	if !oneOf(heading.Backlinks, "", "show", "hover", "off") {
		return layout, databasePageLayoutRefused("heading.backlinks is show, hover or off, not %q", heading.Backlinks)
	}
	for index, id := range heading.Pinned {
		if reason := place(fmt.Sprintf("heading.pinned[%d]", index), id); reason != "" {
			return layout, databasePageLayoutRefused("%s", reason)
		}
	}
	counts := map[string]int{}
	moduleIDs := map[string]bool{}
	for index, module := range append(append([]databasePageLayoutModule{}, layout.Page...), layout.Panel...) {
		inPanel := index >= len(layout.Page)
		at := fmt.Sprintf("page[%d]", index)
		if inPanel {
			at = fmt.Sprintf("panel[%d]", index-len(layout.Page))
		}
		if !layoutID(module.ID) {
			return layout, databasePageLayoutRefused("%s.id is 1–%d characters", at, databasePageLayoutMaxID)
		}
		if moduleIDs[module.ID] {
			return layout, databasePageLayoutRefused("%s.id is another module's too", at)
		}
		moduleIDs[module.ID] = true
		counts[module.Kind]++
		if module.Style != "" && (module.Kind != "property" || !oneOf(module.Style, databasePageLayoutCardStyles...)) {
			return layout, databasePageLayoutRefused("%s.style is landscape, portrait or square (files) or large or small (a number), on a property's own card only", at)
		}
		switch module.Kind {
		case "properties", "comments":
			if module.PropertyID != "" || len(module.Relations) > 0 {
				return layout, databasePageLayoutRefused("%s: propertyId and relations don't go with kind %s", at, module.Kind)
			}
		case "relations":
			if module.PropertyID != "" || len(module.Relations) == 0 {
				return layout, databasePageLayoutRefused("%s.relations names the relation properties it shows, and no propertyId", at)
			}
			for relationIndex, relation := range module.Relations {
				field := fmt.Sprintf("%s.relations[%d]", at, relationIndex)
				if properties[relation.PropertyID] != graphValueTypeRelation {
					return layout, databasePageLayoutRefused("%s.propertyId names no relation property of the data source", field)
				}
				if !oneOf(relation.Display, "minimized", "section") {
					return layout, databasePageLayoutRefused("%s.display is minimized or section, not %q", field, relation.Display)
				}
				if reason := place(field+".propertyId", relation.PropertyID); reason != "" {
					return layout, databasePageLayoutRefused("%s", reason)
				}
			}
		case "content":
			if module.PropertyID != "" {
				return layout, databasePageLayoutRefused("%s: propertyId doesn't go with kind content", at)
			}
			if inPanel {
				return layout, databasePageLayoutRefused("%s: the content module stands on the page, not in the panel", at)
			}
		case "property":
			if reason := place(at+".propertyId", module.PropertyID); reason != "" {
				return layout, databasePageLayoutRefused("%s", reason)
			}
		default:
			return layout, databasePageLayoutRefused("%s.kind is properties, comments, relations, content or property, not %q", at, module.Kind)
		}
	}
	switch {
	case counts["properties"] != 1:
		return layout, databasePageLayoutRefused("page and panel hold one properties module, not %d", counts["properties"])
	case counts["content"] != 1:
		return layout, databasePageLayoutRefused("page holds one content module, not %d", counts["content"])
	case counts["comments"] > 1 || counts["relations"] > 1:
		return layout, databasePageLayoutRefused("page and panel hold at most one comments and one relations module")
	}
	sections := map[string]bool{}
	for index, item := range layout.PropertyGroup {
		at := fmt.Sprintf("propertyGroup[%d]", index)
		switch item.Kind {
		case "section":
			switch {
			case !layoutID(item.ID) || sections[item.ID]:
				return layout, databasePageLayoutRefused("%s.id is a section's own id, 1–%d characters", at, databasePageLayoutMaxID)
			case item.PropertyID != "":
				return layout, databasePageLayoutRefused("%s: propertyId doesn't go with kind section", at)
			case utf8.RuneCountInString(item.Name) > databasePageLayoutMaxName:
				return layout, databasePageLayoutRefused("%s.name is at most %d characters", at, databasePageLayoutMaxName)
			}
			sections[item.ID] = true
		case "property":
			if item.ID != "" || item.Name != "" {
				return layout, databasePageLayoutRefused("%s: id and name go only with kind section", at)
			}
			if reason := place(at+".propertyId", item.PropertyID); reason != "" {
				return layout, databasePageLayoutRefused("%s", reason)
			}
		default:
			return layout, databasePageLayoutRefused("%s.kind is section or property, not %q", at, item.Kind)
		}
	}
	if !oneOf(layout.Structure, "simple", "tabbed") {
		return layout, databasePageLayoutRefused("structure is simple or tabbed, not %q", layout.Structure)
	}
	if layout.Structure == "simple" && len(layout.Tabs) > 0 {
		return layout, databasePageLayoutRefused("tabs go only with structure tabbed")
	}
	tabs := map[string]bool{}
	for index, tab := range layout.Tabs {
		if tabs[tab.ID] {
			return layout, databasePageLayoutRefused("tabs[%d].id is a tab's own id, 1–%d characters", index, databasePageLayoutMaxID)
		}
		tabs[tab.ID] = true
		if err := checkDatabasePageLayoutTab(app, tab, index, properties, pageID, dataSourceID, workspaceID); err != nil {
			return layout, err
		}
	}
	if err := layout.ContentTab.kept(len(layout.Tabs)); err != nil {
		return layout, err
	}
	if !oneOf(layout.Options.InlineComments, "default", "minimal") {
		return layout, databasePageLayoutRefused("options.inlineComments is default or minimal, not %q", layout.Options.InlineComments)
	}
	if layout.Heading.Pinned == nil {
		layout.Heading.Pinned = []string{}
	}
	if layout.Panel == nil {
		layout.Panel = []databasePageLayoutModule{}
	}
	if layout.PropertyGroup == nil {
		layout.PropertyGroup = []databasePageLayoutGroupItem{}
	}
	if layout.Tabs == nil {
		layout.Tabs = []databasePageLayoutTab{}
	}
	return layout, nil
}

// checkDatabasePageLayoutTab checks a tab, the index-th of its layout, by
// itself: its names, its view, and the data source and relation it shows.
func checkDatabasePageLayoutTab(
	app core.App, tab databasePageLayoutTab, index int, properties map[string]string, pageID, dataSourceID, workspaceID string,
) error {
	at := fmt.Sprintf("tabs[%d]", index)
	switch {
	case !layoutID(tab.ID):
		return databasePageLayoutRefused("%s.id is a tab's own id, 1–%d characters", at, databasePageLayoutMaxID)
	case tab.DataSourceID == "" || len(tab.DataSourceID) > databasePageLayoutMaxID:
		return databasePageLayoutRefused("%s.dataSourceId names the data source the tab shows, 1–%d characters", at, databasePageLayoutMaxID)
	case len(tab.RelationPropertyID) > databasePageLayoutMaxID:
		return databasePageLayoutRefused("%s.relationPropertyId is at most %d characters", at, databasePageLayoutMaxID)
	case utf8.RuneCountInString(tab.Name) > databasePageLayoutMaxName:
		return databasePageLayoutRefused("%s.name is at most %d characters", at, databasePageLayoutMaxName)
	}
	if tab.View != nil {
		if !oneOf(tab.View.Type, databasePageLayoutTabViewTypes...) {
			return databasePageLayoutRefused("%s.view.type is %s, not %q", at, strings.Join(databasePageLayoutTabViewTypes, ", "), tab.View.Type)
		}
		if databasePageLayoutViewSettingsBytes(tab.View.Config) > databasePageLayoutMaxViewBytes {
			return databasePageLayoutRefused("%s.view.config is over %d bytes, its rowOrder apart", at, databasePageLayoutMaxViewBytes)
		}
		config, err := normalizeJSONObject(tab.View.Config)
		if err != nil {
			return databasePageLayoutRefused("%s.view.config is an object", at)
		}
		tab.View.Config = config
	}
	var found int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_data_sources}} WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspace}`).
		Bind(dbx.Params{"id": tab.DataSourceID, "workspace": workspaceID}).Row(&found); err != nil {
		return err
	}
	if found != 1 {
		return databasePageLayoutRefused("%s.dataSourceId names no data source of the workspace", at)
	}
	// A relation tab's property is this data source's relation to the tab's.
	if tab.RelationPropertyID == "" {
		return nil
	}
	if properties[tab.RelationPropertyID] != "relation" {
		return databasePageLayoutRefused("%s.relationPropertyId names no relation property of the data source", at)
	}
	var related int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_relation_property_targets}}
		WHERE [[page_id]] = {:page} AND [[property_id]] = {:property} AND [[source_id]] = {:source} AND [[target_source_id]] = {:target}`).
		Bind(dbx.Params{"page": pageID, "property": tab.RelationPropertyID, "source": dataSourceID, "target": tab.DataSourceID}).
		Row(&related); err != nil {
		return err
	}
	if related != 1 {
		return databasePageLayoutRefused("%s.relationPropertyId relates to another data source than dataSourceId", at)
	}
	return nil
}

// databasePageLayoutDecodeReason is why a layout doesn't read: a field it
// doesn't have, a value of the wrong kind, or no JSON object.
func databasePageLayoutDecodeReason(err error) string {
	if field, unknown := strings.CutPrefix(err.Error(), "json: unknown field "); unknown {
		return "layout has no field " + field
	}
	var wrongKind *json.UnmarshalTypeError
	if errors.As(err, &wrongKind) && wrongKind.Field != "" {
		return "layout." + bodyRefusalReason("page layout", err)
	}
	return "layout is the page layout as an object, as GET reads it"
}
