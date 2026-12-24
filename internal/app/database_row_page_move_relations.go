package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A moved row stays in the relations that name it (database_relation_moved_targets.go):
// the move lets go only of the relations its place makes, and a row coming
// back to a database it left finds its two-way relations as their other
// sides kept them: moved back, the row's own side of a two-way relation
// names the rows again. Its one-way
// relations, which no other side keeps, wait for it with the database it left,
// and so do its parent and its dependencies (database_row_page_move_kept.go).

// databaseRowPlaceRelation is what a place relation says of a row: the item it
// is under, the items under it, or a link to other rows — what blocks it and
// what it blocks, a wiki's Parent page and Sub-pages.
type databaseRowPlaceRelation int

const (
	databaseRowPlaceParent databaseRowPlaceRelation = iota + 1
	databaseRowPlaceSubitems
	databaseRowPlaceLink
)

// databaseRowPlaceRelations are the relations of a data source that a row's
// place in it makes rather than its values: Parent item and Sub-items (a
// wiki's Parent page and Sub-pages), which follow the rows' nesting, and
// Blocked by and Blocking, which follow its dependency edges. A move lets
// these go, as it takes the row out of its parent and its edges. Each is told
// by what it says of the row.
func databaseRowPlaceRelations(app core.App, dataSourceID string) (map[string]databaseRowPlaceRelation, error) {
	place := map[string]databaseRowPlaceRelation{}
	pages := wikiSubpagePairIDs(dataSourceID)
	place[pages.Parent], place[pages.Children] = databaseRowPlaceLink, databaseRowPlaceLink
	// The pair rows nest by is the one the sub-item settings name, an imported
	// database's or one chosen through the API under IDs of its own.
	nesting, err := loadDatabaseSubitemPairs(app, []string{dataSourceID})
	if err != nil {
		return nil, err
	}
	for _, pair := range []databaseSubitemPair{databaseSubitemPairIDs(dataSourceID), nesting[dataSourceID]} {
		if pair.Parent != "" {
			place[pair.Parent], place[pair.Children] = databaseRowPlaceParent, databaseRowPlaceSubitems
		}
	}
	bindings := []struct {
		Predecessor string `db:"predecessor_property_id"`
		Successor   string `db:"successor_property_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[predecessor_property_id]], [[successor_property_id]] FROM {{leafen_database_dependency_bindings}}
		WHERE [[data_source_id]]={:sourceId}
	`).Bind(dbx.Params{"sourceId": dataSourceID}).All(&bindings); err != nil {
		return nil, err
	}
	for _, binding := range bindings {
		place[binding.Predecessor], place[binding.Successor] = databaseRowPlaceLink, databaseRowPlaceLink
	}
	return place, nil
}

// databaseRowPageMovePairWork hands the relation pair runner the two-way
// relations of the data source the rows enter whose other side still names
// them, as the other side's change would: each of those rows' own side names
// those rows again. A row entering a data source for the first time has none.
// A relation to its own database that pairs with itself, and the place
// relations, are left as they are.
func databaseRowPageMovePairWork(
	app core.App, ownerID, targetDataSourceID string, rowIDs []string,
) ([]databaseRelationPairWork, error) {
	properties := []struct {
		ID     string `db:"id"`
		Config string `db:"config"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[config]] FROM {{leafen_database_properties}}
		WHERE [[owner]]={:owner} AND [[data_source_id]]={:sourceId} AND [[type]]={:relation}
		ORDER BY [[id]]
	`).Bind(dbx.Params{
		"owner": ownerID, "sourceId": targetDataSourceID, "relation": graphValueTypeRelation,
	}).All(&properties); err != nil || len(properties) == 0 {
		return nil, err
	}
	place, err := databaseRowPlaceRelations(app, targetDataSourceID)
	if err != nil {
		return nil, err
	}
	encodedRows, err := json.Marshal(rowIDs)
	if err != nil {
		return nil, err
	}
	work := []databaseRelationPairWork{}
	for _, property := range properties {
		config := map[string]any{}
		if json.Unmarshal([]byte(property.Config), &config) != nil {
			continue
		}
		pair := databaseRelationPairOf(property.ID, targetDataSourceID, graphValueTypeRelation, config)
		if _, placed := place[property.ID]; placed || pair == nil || pair.selfPaired(property.ID) {
			continue
		}
		// The other side's rows naming the entering rows, read on its page.
		held := []struct {
			Holder string `db:"row_id"`
			Target string `db:"target_row_id"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[items]].[[row_id]], [[items]].[[target_row_id]]
			FROM {{leafen_data_sources}} AS [[other]]
			CROSS JOIN {{leafen_database_relation_items}} AS [[items]]
				ON [[items]].[[owner]] = [[other]].[[owner]] AND [[items]].[[page_id]] = [[other]].[[page_id]]
				AND [[items]].[[target_row_id]] IN (SELECT [[value]] FROM json_each({:rows}))
			JOIN {{leafen_database_rows}} AS [[holder]] ON [[holder]].[[id]] = [[items]].[[row_id]]
			WHERE [[other]].[[owner]] = {:owner} AND [[other]].[[id]] = {:otherSource}
				AND [[items]].[[property_id]] = {:otherProperty}
				AND [[holder]].[[data_source_id]] = {:otherSource}
				AND [[items]].[[row_id]] NOT IN (SELECT [[value]] FROM json_each({:rows}))
			ORDER BY [[holder]].[[position]], [[holder]].[[id]], [[items]].[[ordinal]]
		`).Bind(dbx.Params{
			"owner": ownerID, "otherSource": pair.TargetDataSourceID, "otherProperty": pair.PairPropertyID,
			"rows": string(encodedRows),
		}).All(&held); err != nil {
			return nil, err
		}
		if len(held) == 0 {
			continue
		}
		payload := databaseRelationPairPayload{
			SourceDataSourceID: pair.TargetDataSourceID, PropertyID: pair.PairPropertyID,
			TargetDataSourceID: targetDataSourceID, PairPropertyID: property.ID,
		}
		for _, item := range held {
			last := len(payload.Links) - 1
			if last < 0 || payload.Links[last].RowID != item.Holder {
				payload.Links = append(payload.Links, databaseRelationPairLink{RowID: item.Holder})
				last++
			}
			payload.Links[last].Add = append(payload.Links[last].Add, item.Target)
		}
		work = append(work, databaseRelationPairWork{Kind: databaseRelationPairLinks, Payload: payload})
	}
	return work, nil
}
