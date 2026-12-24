package app

import (
	"encoding/json"
	"maps"
	"slices"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A property made in a database stays out of the database's tables whose
// shown properties were set, but for the table it was made from, wherever
// they are ("오른쪽에 삽입" in one table, not in the next; a linked table on
// another page hides it too; a table never touched shows it). A view in
// another layout keeps it out of the table it left behind
// (databaseViewTableSettings) — the view it was made from too, whose own
// layout shows it — so it comes back a table as one that stayed. The page
// whose screen made it from a view sets its own tables, writing beside it
// the views it changes and the one it was made from (madePropertyViews.ts);
// one the app made with none of its source's views beside it was made
// outside a view (a page's "속성 추가") and the page's tables hide it as
// they hide one a program makes (databaseNewPropertiesHiddenInTables). The tables on other
// pages are each that page's, so the relation pair runner sets them after the
// change, as it writes a two-way relation's other side. A table that already
// names the property — the one it was made from, or one its screen hid it in
// — is left as it is: made from a linked table on another page, that page's
// tables name it before the source has it, which also tells the change that
// the source page's own tables are its to set. A new Verification's Owner,
// which the server makes beside it, goes where the table has the
// Verification: right after it, or hidden with it.

const databaseRelationPairHideNew = "hide-new"

// databaseTableKeepsItsShownProperties tells a table that hides some property,
// or lists the ones it shows, from one never touched, which shows every
// property its source has (a linked table on another page too), and from
// one whose columns were only moved, sized or wrapped, which shows a new
// one after its own by name.
func databaseTableKeepsItsShownProperties(config map[string]any) bool {
	if _, lists := config["visibleProperties"]; lists {
		return true
	}
	hidden, _ := config["hiddenProperties"].([]any)
	return len(hidden) > 0
}

// databaseTableNamesProperty tells a table whose settings already say where
// the property shows, or that it hides.
func databaseTableNamesProperty(config map[string]any, propertyID string) bool {
	for _, key := range []string{"hiddenProperties", "visibleProperties", "propertyOrder"} {
		if listed, ok := config[key].([]any); ok && slices.Contains(listed, any(propertyID)) {
			return true
		}
	}
	return false
}

// databaseViewTableSettings answers the settings of the table a view shows
// or comes back as: its own while it is a table, those the table left behind
// when the view became another layout (databaseViewKeptTable), or none for a
// view never a table.
func databaseViewTableSettings(viewType string, config map[string]any) map[string]any {
	if viewType == graphViewTypeTable {
		return config
	}
	return databaseViewKeptTable(config)
}

// databaseViewKeptTable answers the settings a view's table left behind when
// it became another layout, which the app keeps under layoutSettings.table.
func databaseViewKeptTable(config map[string]any) map[string]any {
	kept, _ := config["layoutSettings"].(map[string]any)
	table, _ := kept["table"].(map[string]any)
	return table
}

// databaseViewWithTableSettings is the view's settings with its table's
// replaced: the whole while it is a table, the table it left behind otherwise.
func databaseViewWithTableSettings(viewType string, config, table map[string]any) map[string]any {
	if viewType == graphViewTypeTable {
		return table
	}
	next := maps.Clone(config)
	kept := maps.Clone(next["layoutSettings"].(map[string]any))
	kept["table"] = table
	next["layoutSettings"] = kept
	return next
}

// databaseViewNamesProperty tells a view whose settings name the property in
// any layout, the table it left behind too: its page's screen made it.
func databaseViewNamesProperty(viewType string, config map[string]any, propertyID string) bool {
	if databaseTableNamesProperty(config, propertyID) {
		return true
	}
	table := databaseViewTableSettings(viewType, config)
	return table != nil && databaseTableNamesProperty(table, propertyID)
}

// databaseNewPropertiesHiddenInTables keeps properties made outside a view (by
// a program, or a relation's other side) out of the page's tables of the
// source whose shown properties were set.
func databaseNewPropertiesHiddenInTables(app core.App, pageID, dataSourceID string, made []string) ([]graphOperation, error) {
	return databaseNewPropertiesSettledInTables(app, pageID, dataSourceID, made, nil)
}

// databaseMadeVerificationOwners pairs each new Verification among the made
// properties with the Owner made with it, which its Verification property
// names.
func databaseMadeVerificationOwners(made []string, typeAndConfig func(id string) (string, map[string]any)) []verificationSourceLink {
	links := []verificationSourceLink{}
	for _, id := range made {
		kind, config := typeAndConfig(id)
		if owner, _ := config["ownerPropertyId"].(string); kind == graphValueTypeVerification && owner != "" && slices.Contains(made, owner) {
			links = append(links, verificationSourceLink{verification: id, owner: owner})
		}
	}
	return links
}

// databaseNewPropertiesSettledInTables keeps the made properties out of the
// page's tables of the source whose shown properties were set, those its
// views in other layouts left behind too, but for those a table names
// already. A table that names a new Verification and not the Owner made with
// it takes the Owner where it has the Verification: right after it, or
// hidden with it (placeVerificationOwners).
func databaseNewPropertiesSettledInTables(
	app core.App, pageID, dataSourceID string, made []string, owners []verificationSourceLink,
) ([]graphOperation, error) {
	if len(made) == 0 {
		return nil, nil
	}
	views, err := loadDatabaseViewRecords(app, pageID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(views))
	for id := range views {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	operations := []graphOperation{}
	for _, id := range ids {
		view := views[id]
		settings := databaseViewTableSettings(view.Type, view.Config)
		if view.DataSourceID != dataSourceID || settings == nil || !databaseTableKeepsItsShownProperties(settings) {
			continue
		}
		table := maps.Clone(settings)
		placed := []verificationSourceLink{}
		for _, link := range owners {
			if databaseTableNamesProperty(settings, link.verification) && !databaseTableNamesProperty(settings, link.owner) {
				placed = append(placed, link)
			}
		}
		hidden, _ := table["hiddenProperties"].([]any)
		hides := false
		for _, property := range made {
			if databaseTableNamesProperty(settings, property) || slices.ContainsFunc(placed, func(link verificationSourceLink) bool {
				return link.owner == property
			}) {
				continue
			}
			hidden, hides = append(hidden, property), true
		}
		if !hides && len(placed) == 0 {
			continue
		}
		if hides {
			table["hiddenProperties"] = hidden
		}
		placeVerificationOwners(table, placed)
		encoded, err := json.Marshal(databaseViewWithTableSettings(view.Type, view.Config, table))
		if err != nil {
			return nil, err
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
			ID: id, DataSourceID: view.DataSourceID, ContainerID: view.ContainerID, Type: view.Type,
			Name: view.Name, Position: view.Position, Config: encoded,
		}})
	}
	return operations, nil
}

// planDatabaseNewPropertyHiding answers, for the properties a change to the
// page makes, the page's own tables to hide them in when they were made from
// a table on another page, or, in a change from the app (`outsideViews`),
// outside a view — none of their source's views written beside them — and
// the work that hides them in the tables of the other pages.
func planDatabaseNewPropertyHiding(
	app core.App, ownerID, pageID string, operations []graphOperation, outsideViews bool,
) ([]graphOperation, []databaseRelationPairWork, error) {
	made := map[string][]string{}
	asked := []string{}
	written := map[string]struct{}{}
	writtenSources := map[string]bool{}
	for _, operation := range operations {
		switch {
		case operation.Kind == graphOperationKindUpsertProperty && operation.Property != nil:
			asked = append(asked, operation.Property.ID)
		case operation.Kind == graphOperationKindUpsertView && operation.View != nil:
			written[operation.View.ID] = struct{}{}
			writtenSources[operation.View.DataSourceID] = true
		}
	}
	if len(asked) == 0 {
		return operations, nil, nil
	}
	stored, err := loadDatabaseRelationPairProperties(app, ownerID, asked)
	if err != nil {
		return nil, nil, err
	}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertProperty || operation.Property == nil {
			continue
		}
		if _, exists := stored[operation.Property.ID]; !exists && !slices.Contains(made[operation.Property.DataSourceID], operation.Property.ID) {
			made[operation.Property.DataSourceID] = append(made[operation.Property.DataSourceID], operation.Property.ID)
		}
	}
	// A new Verification's Owner goes where the Verification goes.
	configs := map[string]*graphProperty{}
	for _, operation := range operations {
		if operation.Kind == graphOperationKindUpsertProperty && operation.Property != nil {
			configs[operation.Property.ID] = operation.Property
		}
	}
	typeAndConfig := func(id string) (string, map[string]any) {
		config := map[string]any{}
		property := configs[id]
		if property == nil {
			return "", config
		}
		if len(property.Config) > 0 {
			_ = json.Unmarshal(property.Config, &config)
		}
		return property.Type, config
	}
	work := []databaseRelationPairWork{}
	for _, dataSourceID := range workspaceExportSortedKeys(made) {
		properties := made[dataSourceID]
		views := []struct {
			PageID string `db:"page_id"`
			Type   string `db:"type"`
			Config string `db:"config"`
		}{}
		// reads every one: a view of the source may stand on any page.
		if err := app.DB().NewQuery(`SELECT [[page_id]], [[type]], [[config]] FROM {{leafen_database_views}}
			WHERE [[owner]]={:owner} AND [[data_source_id]]={:source} AND [[page_id]]<>{:page}
			ORDER BY [[page_id]], [[id]]`).Bind(dbx.Params{
			"owner": ownerID, "source": dataSourceID, "page": pageID,
		}).All(&views); err != nil {
			return nil, nil, err
		}
		// A page whose view names one of them made them all, as a new
		// Verification its Owner: its screen set its own views naming what it
		// knew, and the runner places with them what the server made beside
		// it, a Verification's Owner. Another page's tables, and the tables its
		// views in other layouts left behind, hide them; so do this page's when
		// the app made them outside a view, writing none of the source's views.
		hiding, madeOn := []string{}, map[string]bool{}
		for _, view := range views {
			config, err := databaseRecordConfig(view.Config)
			if err != nil {
				continue
			}
			for _, property := range properties {
				if databaseViewNamesProperty(view.Type, config, property) {
					madeOn[view.PageID] = true
				}
			}
			table := databaseViewTableSettings(view.Type, config)
			if table != nil && databaseTableKeepsItsShownProperties(table) && !slices.Contains(hiding, view.PageID) {
				hiding = append(hiding, view.PageID)
			}
		}
		for _, page := range hiding {
			work = append(work, databaseRelationPairWork{Kind: databaseRelationPairHideNew, Payload: databaseRelationPairPayload{
				TargetDataSourceID: dataSourceID, PageID: page, PropertyIDs: properties,
			}})
		}
		if len(madeOn) == 0 && (!outsideViews || writtenSources[dataSourceID]) {
			continue
		}
		hidden, err := databaseNewPropertiesSettledInTables(app, pageID, dataSourceID, properties,
			databaseMadeVerificationOwners(properties, typeAndConfig))
		if err != nil {
			return nil, nil, err
		}
		for _, operation := range hidden {
			if _, own := written[operation.View.ID]; !own {
				operations = append(operations, operation)
			}
		}
	}
	return operations, work, nil
}

// databaseNewPropertiesHiddenOnPage is the runner's turn of that work: the
// page's tables of the source hide the properties the source still has, a
// new Verification's Owner going where its Verification is.
func databaseNewPropertiesHiddenOnPage(app core.App, ownerID string, payload databaseRelationPairPayload) ([]graphOperation, error) {
	stored, err := loadDatabaseRelationPairProperties(app, ownerID, payload.PropertyIDs)
	if err != nil {
		return nil, err
	}
	kept := []string{}
	for _, id := range payload.PropertyIDs {
		if property, exists := stored[id]; exists && property.DataSourceID == payload.TargetDataSourceID {
			kept = append(kept, id)
		}
	}
	owners := databaseMadeVerificationOwners(kept, func(id string) (string, map[string]any) {
		return stored[id].Type, stored[id].Config
	})
	return databaseNewPropertiesSettledInTables(app, payload.PageID, payload.TargetDataSourceID, kept, owners)
}
