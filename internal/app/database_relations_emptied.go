package app

import (
	"encoding/json"
	"fmt"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A relation made another type leaves its cells empty in every type but text,
// whose cells mention the pages (database_property_conversion_mentions.go).
// The screen asks before it makes one so. An agent's tool and the API make the
// change as asked and say in the answer how many cells lost their links, and
// how to have them back while the change is kept.
//
// They are counted once the change is made, outside its write: counted in
// it, cell by cell, a relation of many rows held everyone's saving for as
// long. The count reads the cells not converted yet and those the
// conversion's turns converted already, as it kept them, together, so it is
// the same whenever it is read; the change's receipt keeps it for a repeat
// of the change to answer with.

// databaseRelationConversionsRecorded are the conversions of relations among
// these properties (a JSON list of their IDs) to a type but text this change
// recorded: pending, none of their cells converted yet.
func databaseRelationConversionsRecorded(app core.App, pageID, propertyIDs string) ([]string, error) {
	recorded := []string{}
	err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_database_property_conversions}}
		WHERE [[page_id]] = {:pageId} AND [[status]] = 'pending' AND [[processed]] = 0
			AND [[from_type]] = {:relation} AND [[to_type]] <> {:text}
			AND [[property_id]] IN (SELECT [[value]] FROM json_each({:ids}))
		ORDER BY [[property_id]]
	`).Bind(dbx.Params{
		"pageId": pageID, "relation": graphValueTypeRelation, "text": graphValueTypeRichText, "ids": propertyIDs,
	}).Column(&recorded)
	return recorded, err
}

// databaseRelationsEmptied counts, by property, the cells each of these
// conversions of a relation empties of its links, in rows not in the trash:
// those holding links not converted yet, and those converted that held some.
func databaseRelationsEmptied(app core.App, conversionIDs []string) (map[string]int, error) {
	encoded, err := json.Marshal(conversionIDs)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		PropertyID string `db:"property_id"`
		Cells      int    `db:"cells"`
	}{}
	untrashed := func(row string) string {
		return `NOT EXISTS (SELECT 1 FROM {{leafen_database_row_trash}} [[trash]] WHERE [[trash]].[[row_id]] = ` + row + `)`
	}
	if err := app.DB().NewQuery(`
		SELECT [[conversion]].[[property_id]] AS [[property_id]],
			CASE WHEN [[conversion]].[[status]] = 'pending' THEN (SELECT COUNT(*) FROM {{leafen_database_row_values}} [[cell]]
				WHERE [[cell]].[[owner]] = [[conversion]].[[owner]] AND [[cell]].[[page_id]] = [[conversion]].[[page_id]]
					AND [[cell]].[[property_id]] = [[conversion]].[[property_id]]
					AND [[cell]].[[type]] = {:relation} AND [[cell]].[[value]] NOT IN ('', '[]', 'null')
					AND ` + untrashed("[[cell]].[[row_id]]") + `) ELSE 0 END
			+ (SELECT COUNT(*) FROM {{leafen_database_property_conversion_cells}} [[kept]]
				WHERE [[kept]].[[conversion_id]] = [[conversion]].[[id]]
					AND [[kept]].[[value_type]] = {:relation} AND [[kept]].[[value]] NOT IN ('', '[]', 'null')
					AND ` + databasePropertyConversionOfRowSQL("[[kept]].[[row_id]]") + ` AND ` + untrashed("[[kept]].[[row_id]]") + `) AS [[cells]]
		FROM {{leafen_database_property_conversions}} [[conversion]]
		WHERE [[conversion]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"relation": graphValueTypeRelation, "ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	emptied := map[string]int{}
	for _, row := range rows {
		if row.Cells > 0 {
			emptied[row.PropertyID] += row.Cells
		}
	}
	if len(emptied) == 0 {
		return nil, nil
	}
	return emptied, nil
}

// withRelationsEmptied answers a change that just recorded conversions of
// relations to another type with the cells they empty, read now that the
// change is made, and keeps them in its receipt behind the answer: the
// conversion's first turn takes the one write connection as the change
// commits, and the answer doesn't wait for it. The change is made either
// way: a count that couldn't be read leaves its answer without it, and a
// repeat of the change sent before the receipt keeps it answers without it.
func (p *pocketBaseYgoPersistence) withRelationsEmptied(
	ownerID, pageID string, conversionIDs []string, receipt graphMutationReceipt, err error,
) (graphMutationReceipt, error) {
	if err != nil || len(conversionIDs) == 0 || receipt.Duplicate {
		return receipt, err
	}
	emptied, countErr := databaseRelationsEmptied(p.app, conversionIDs)
	if countErr != nil {
		p.app.Logger().Warn("leafen: the cells a relation made another type empties weren't counted", "page", pageID, "error", countErr)
		return receipt, nil
	}
	if len(emptied) == 0 {
		return receipt, nil
	}
	receipt.RelationsEmptied = emptied
	encoded, encodeErr := json.Marshal(emptied)
	if encodeErr != nil {
		return receipt, nil
	}
	go func() {
		if _, err := p.app.DB().NewQuery(`
			UPDATE {{leafen_graph_mutations}} SET [[counts_json]] = json_set([[counts_json]], '$.relationsEmptied', json({:emptied}))
			WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[mutation_id]] = {:mutationId}
		`).Bind(dbx.Params{"emptied": string(encoded), "owner": ownerID, "pageId": pageID, "mutationId": receipt.MutationID}).Execute(); err != nil {
			p.app.Logger().Warn("leafen: the cells a relation made another type empties weren't kept with its change", "page", pageID, "error", err)
		}
	}()
	return receipt, nil
}

// databaseRelationsEmptiedSaid says what each of these relations lost, with
// back, how it has its links again.
func databaseRelationsEmptiedSaid(app core.App, pageID string, emptied map[string]int, back func(propertyID string) string) []string {
	said := make([]string, 0, len(emptied))
	for propertyID, count := range emptied {
		property, exists, err := loadDatabasePropertyRecord(app, pageID, propertyID)
		if err != nil || !exists { // dropped read: unread, or gone since, there is no column to name; the change is made
			continue
		}
		lost := "1 cell lost its links"
		if count != 1 {
			lost = fmt.Sprintf("%d cells lost their links", count)
		}
		said = append(said, fmt.Sprintf("%q was a relation and is a %s now: %s, kept for %d days. %s",
			property.Name, property.Type, lost, int(recoverableBlockTrashRetention.Hours()/24), back(propertyID)))
	}
	slices.Sort(said)
	return said
}

// notionRelationsEmptied is what the API's answer says of them, nil for none.
func notionRelationsEmptied(app core.App, pageID string, emptied map[string]int) map[string]any {
	said := databaseRelationsEmptiedSaid(app, pageID, emptied, func(string) string {
		return "Make it a relation to the same data source again by then and they come back, but in cells written since."
	})
	if len(said) == 0 {
		return nil
	}
	return map[string]any{"warnings": said}
}
