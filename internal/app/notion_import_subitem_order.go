package app

import (
	"cmp"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The order a view keeps the sub-items it nests in (notion_import_subitems.go).
// Under a row they stand as its Sub-items name them, whenever each was made
// and from whichever side it was linked, a new one last; the source gives
// that order with the relation. So a view that nests them places them in that
// order and leaves the rows on top unplaced, newest first, as any view of an
// import does (importViewBase); a view that shows them flat places none. A
// run again keeps them so in the views it leaves as they were too: a view a
// version before this one made, which showed them newest first, and one whose
// parent names them in another order since. The sub-items a person put in an
// order of their own in Leafen, under one parent, stay as they put them,
// newest first too: the ledger keeps which views a run placed them in
// (notionMigrationLedgerViewSubitems), which show no order they weren't given.

// notionImportSubitemFamily is a row with its sub-items, as its Sub-items
// name them.
type notionImportSubitemFamily struct {
	Parent   string
	Children []string
}

// notionImportSubitemFamilies are a data source's rows with sub-items, each
// sub-item under the first that names it; none without the pair.
func notionImportSubitemFamilies(app core.App, dataSourceID string, pair *databaseSubitemPair) ([]notionImportSubitemFamily, error) {
	if pair == nil {
		return nil, nil
	}
	rows := []struct {
		ID    string `db:"id"`
		Value string `db:"value"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[row]].[[id]], [[value]].[[value]] FROM {{leafen_database_rows}} AS [[row]]
			JOIN {{leafen_database_row_values}} AS [[value]] ON [[value]].[[row_id]] = [[row]].[[id]] AND [[value]].[[property_id]] = {:property}
			WHERE ` + databaseSourceRowsSQL("[[row]]", "{:source}") + ` ORDER BY [[row]].[[id]]`).
		Bind(dbx.Params{"source": dataSourceID, "property": pair.Children}).All(&rows); err != nil {
		return nil, err
	}
	families, seen := []notionImportSubitemFamily{}, map[string]bool{}
	for _, row := range rows {
		family := notionImportSubitemFamily{Parent: row.ID}
		for _, id := range graphRelationRowIDs(json.RawMessage(row.Value)) {
			if !seen[id] {
				seen[id] = true
				family.Children = append(family.Children, id)
			}
		}
		if len(family.Children) > 0 {
			families = append(families, family)
		}
	}
	return families, nil
}

// placeSubitems places the sub-items a view shows nested in the view's own
// order; a view that keeps the database's one order, or shows none nested,
// stays as it is.
func (converter *notionImportViewConverter) placeSubitems(viewType string, config map[string]any) error {
	if converter.lacks(1) || converter.ordersLater || !converter.subitemsNest || !notionImportShowsSubitemsNested(viewType, config) {
		return nil
	}
	families, err := converter.subitemFamilies()
	if err != nil {
		return err
	}
	if err := takeNotionImportFormerSubitems(config, families, converter.subitemsFormer); err != nil {
		return err
	}
	return placeNotionImportSubitems(config, families, converter.subitemsArranged)
}

// takeNotionImportFormerSubitems takes out of a view's own order the rows an
// earlier run placed there as sub-items that stand on top now, so they stand
// among the rows on top as any other. A view whose order holds a row that was
// never one is a person's, who arranged its rows, and stays as it is. former
// says of a row whether it was one to the run before; nil on a first run.
func takeNotionImportFormerSubitems(config map[string]any, families []notionImportSubitemFamily, former func(rowID string) (bool, error)) error {
	order := notionImportPlacedRows(config)
	if former == nil || len(order) == 0 {
		return nil
	}
	nested := map[string]bool{}
	for _, family := range families {
		for _, id := range family.Children {
			nested[id] = true
		}
	}
	kept := make([]string, 0, len(order))
	for _, id := range order {
		if nested[id] {
			kept = append(kept, id)
		} else if was, err := former(id); err != nil || !was {
			return err
		}
	}
	if len(kept) < len(order) {
		config["rowOrder"] = kept
	}
	return nil
}

// notionImportPlacedRows are the rows a view's own order places; nil for a
// view that keeps the database's one order.
func notionImportPlacedRows(config map[string]any) []string {
	switch stored := config["rowOrder"].(type) {
	case []string:
		return stored
	case []any:
		placed := make([]string, 0, len(stored))
		for _, item := range stored {
			if id, ok := item.(string); ok {
				placed = append(placed, id)
			}
		}
		return placed
	}
	return nil
}

// placeNotionImportSubitems puts each row's sub-items in a view's own order as
// the row names them: in the places those of them it holds have, and those it
// doesn't hold yet after them — only the rows under one parent stand beside
// each other. Those a person arranged (arranged, nil for none) keep their
// order. A view places no more rows than it can hold (importViewPlacedRowsMax).
func placeNotionImportSubitems(
	config map[string]any, families []notionImportSubitemFamily, arranged func(notionImportSubitemFamily, []string) (bool, error),
) error {
	kept := notionImportPlacedRows(config)
	if kept == nil {
		return nil
	}
	places := make(map[string]int, len(kept))
	for index, id := range kept {
		if _, twice := places[id]; !twice {
			places[id] = index
		}
	}
	order, after, last := slices.Clone(kept), map[int][]string{}, []string{}
	for _, family := range families {
		stands, missing := []string{}, []string{}
		for _, id := range family.Children {
			if _, placed := places[id]; placed {
				stands = append(stands, id)
			} else {
				missing = append(missing, id)
			}
		}
		if len(stands) == 0 {
			last = append(last, missing...)
			continue
		}
		slices.SortFunc(stands, func(left, right string) int { return cmp.Compare(places[left], places[right]) })
		if arranged != nil {
			if theirs, err := arranged(family, stands); err != nil {
				return err
			} else if theirs {
				last = append(last, missing...)
				continue
			}
		}
		for index, id := range stands {
			order[places[id]] = family.Children[index]
		}
		at := places[stands[len(stands)-1]]
		after[at] = append(after[at], family.Children[len(stands):]...)
	}
	if len(order)+len(last) > importViewPlacedRowsMax {
		return nil
	}
	placed := make([]string, 0, len(order)+len(last))
	for index, id := range order {
		placed = append(append(placed, id), after[index]...)
	}
	if placed = append(placed, last...); len(placed) <= importViewPlacedRowsMax {
		config["rowOrder"] = placed
	}
	return nil
}

// notionImportSubitemsArranged tells the sub-items of a row a person put in
// an order of their own, in a view: they stand (stands) not as the row named
// them to the run before (before), nor newest first in a view that run placed
// none in (placed): such a view shows them so and writes them down when a row
// is made or moved in it.
func notionImportSubitemsArranged(
	app core.App, dataSourceID string, before func(parent string) ([]string, error), placed func() bool,
) func(notionImportSubitemFamily, []string) (bool, error) {
	var created map[string]int64
	return func(family notionImportSubitemFamily, stands []string) (bool, error) {
		// Those an order names stand in it, others come among them aside: a row
		// that went under the parent since stands where it stood before.
		as := func(order []string) bool {
			here := slices.DeleteFunc(slices.Clone(order), func(id string) bool { return !slices.Contains(stands, id) })
			there := slices.DeleteFunc(slices.Clone(stands), func(id string) bool { return !slices.Contains(order, id) })
			return len(here) > 0 && slices.Equal(here, there)
		}
		if len(stands) < 2 || as(family.Children) {
			return false, nil
		}
		if created == nil {
			rows := []struct {
				ID      string `db:"id"`
				Created int64  `db:"created"`
			}{}
			if err := app.DB().NewQuery(`SELECT [[row]].[[id]], [[row]].[[created]] FROM {{leafen_database_rows}} AS [[row]]
				WHERE ` + databaseSourceRowsSQL("[[row]]", "{:source}")).Bind(dbx.Params{"source": dataSourceID}).All(&rows); err != nil {
				return false, err
			}
			created = make(map[string]int64, len(rows))
			for _, row := range rows {
				created[row.ID] = row.Created
			}
		}
		newest := slices.Clone(family.Children)
		slices.SortFunc(newest, func(left, right string) int {
			return cmp.Or(cmp.Compare(created[right], created[left]), cmp.Compare(left, right))
		})
		if before == nil {
			return !as(newest), nil
		}
		named, err := before(family.Parent)
		if err != nil {
			return false, err
		}
		if as(newest) && !(placed() && slices.ContainsFunc(named, func(id string) bool { return slices.Contains(stands, id) })) {
			return false, nil
		}
		return !as(named), nil
	}
}

// notionMigrationLedgerViewSubitems marks, in a migration's ledger, a view a
// run placed the sub-items it nests in, by the view's own key.
const notionMigrationLedgerViewSubitems = "view_subitems"

// knowViewSubitems has a converter know whether the run before placed the
// sub-items of the view it converts next.
func (linker *notionImportLinker) knowViewSubitems(converter *notionImportViewConverter, viewSourceID string) error {
	converter.subitemsPlaced = false
	if linker.payload.MigrationID == "" || linker.payload.MigrationRerunSince <= 0 {
		return nil
	}
	state, err := notionMigrationLedgerState(linker.app, linker.payload.MigrationID, viewSourceID, notionMigrationLedgerViewSubitems)
	converter.subitemsPlaced = state != ""
	return err
}

// notionImportViewSettings is a view's config read.
func notionImportViewSettings(config json.RawMessage) map[string]any {
	settings := map[string]any{}
	_ = json.Unmarshal(config, &settings)
	return settings
}

// keepViewSubitems keeps for the next run whether this one placed the
// sub-items of a view, by the config it leaves the view with.
func (linker *notionImportLinker) keepViewSubitems(
	converter *notionImportViewConverter, viewSourceID, viewID, viewType string, config map[string]any,
) error {
	if linker.payload.MigrationID == "" {
		return nil
	}
	params := dbx.Params{"migrationId": linker.payload.MigrationID, "sourceId": viewSourceID, "kind": notionMigrationLedgerViewSubitems}
	if !converter.subitemsNest || !notionImportShowsSubitemsNested(viewType, config) || notionImportPlacedRows(config) == nil {
		_, err := linker.app.DB().NewQuery(`DELETE FROM {{leafen_notion_migration_ledger}}
			WHERE [[migration_id]]={:migrationId} AND [[source_id]]={:sourceId} AND [[kind]]={:kind}`).Bind(params).Execute()
		return err
	}
	params["workspaceId"], params["viewId"] = linker.job.WorkspaceID, viewID
	_, err := linker.app.DB().NewQuery(`
		INSERT INTO {{leafen_notion_migration_ledger}} ([[migration_id]],[[workspace_id]],[[source_id]],[[kind]],[[native_id]],[[state]])
		VALUES ({:migrationId},{:workspaceId},{:sourceId},{:kind},{:viewId},'placed')
		ON CONFLICT ([[migration_id]],[[source_id]],[[kind]]) DO UPDATE SET [[native_id]]=excluded.[[native_id]],[[state]]=excluded.[[state]]
	`).Bind(params).Execute()
	return err
}

// subitemsNamedBefore are a row's sub-items as the row named them to the run
// that last took it, which the ledger keeps with the row; none for a row it
// doesn't know.
func (linker *notionImportLinker) subitemsNamedBefore(pair databaseSubitemPair) func(string) ([]string, error) {
	return func(parent string) ([]string, error) { return linker.relatedBefore(parent, pair.Children) }
}

// subitemBefore says whether a row named a Parent item to that run; nil on a
// first run, which has none before it.
func (linker *notionImportLinker) subitemBefore(pair databaseSubitemPair) func(string) (bool, error) {
	if linker.payload.MigrationRerunSince <= 0 {
		return nil
	}
	return func(rowID string) (bool, error) {
		parents, err := linker.relatedBefore(rowID, pair.Parent)
		return len(parents) > 0, err
	}
}

// relatedBefore are the rows a row related to by a relation as the run that
// last took it read it.
func (linker *notionImportLinker) relatedBefore(rowID, propertyID string) ([]string, error) {
	if linker.payload.MigrationRerunSince <= 0 {
		return nil, nil
	}
	sources := func(nativeID, kind string) ([]string, error) {
		found := []string{}
		return found, linker.app.DB().NewQuery(`SELECT [[source_id]] FROM {{leafen_notion_import_mappings}}
			WHERE [[job_id]]={:jobId} AND [[kind]]={:kind} AND [[native_id]]={:id}`).
			Bind(dbx.Params{"jobId": linker.job.ID, "kind": kind, "id": nativeID}).Column(&found)
	}
	rows, err := sources(rowID, "row")
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	properties, err := sources(propertyID, "property")
	if err != nil {
		return nil, err
	}
	state, err := notionMigrationLedgerState(linker.app, linker.payload.MigrationID, rows[0], "row")
	if err != nil {
		return nil, err
	}
	values := map[string]notionDatabaseRowValuePlan{}
	if json.Unmarshal([]byte(state), &values) != nil {
		return nil, nil
	}
	named := []string{}
	for _, property := range properties {
		related, _ := values[property].Value.([]any)
		for _, value := range related {
			notionID, _ := value.(string)
			relatedID, err := linker.lookup(notionID, "row")
			if err != nil {
				return nil, err
			}
			named = append(named, relatedID)
		}
	}
	return named, nil
}
