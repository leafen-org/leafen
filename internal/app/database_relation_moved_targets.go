package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A row moved to another database stays in the relations that name it, and
// they show it again once it moves back (a row of A moved to B leaves every
// relation to A — one way and two ways, from A itself, from a database
// beside it and from another page — showing the rest, and moved back to A
// it is in all of them again, its own two-way relations too). While it is
// in another database every read leaves
// it out of a relation to the one it left: the screen's cells and rollups,
// an agent's fetch, rows and SQL, a query's filters, the Public API's pages
// (notionRelationRowsShown). A write of the relation keeps only what it
// names, so a value written while the row is away no longer holds it, the
// API's write of the relation too. The move itself lets go only of the
// relations a row's place in its
// database makes — its sub-items and parent, its dependencies — which follow
// the row's place, not its values (database_row_page_move_plan.go).

// databaseRelationTargetHereSQL is the condition that the row targetRow, a
// relation propertyID names, is still in the data source the relation
// relates; a row no longer there, as one moved to another database, is
// left out. A row gone or of a relation without its data source stays to
// the other rules.
func databaseRelationTargetHereSQL(targetRow, propertyID string) string {
	return `NOT EXISTS (SELECT 1 FROM {{leafen_database_rows}} AS [[moved_target]]
		JOIN {{leafen_database_properties}} AS [[moved_relation]] ON [[moved_relation]].[[id]] = ` + propertyID + `
		WHERE [[moved_target]].[[id]] = ` + targetRow + `
			AND COALESCE(json_extract([[moved_relation]].[[config]], '$.relationDatabaseId'), '') != ''
			AND [[moved_target]].[[data_source_id]] != json_extract([[moved_relation]].[[config]], '$.relationDatabaseId'))`
}

// relationRowsElsewhere judges, for the relation cells of one read, the rows
// each names that are now in another data source than the relation's. What
// it reads it keeps for the read.
type relationRowsElsewhere struct {
	app     core.App
	targets map[string]string
	sources map[string]string
}

func newRelationRowsElsewhere(app core.App) *relationRowsElsewhere {
	return &relationRowsElsewhere{app: app, targets: map[string]string{}, sources: map[string]string{}}
}

// prime reads at once the data sources the relations propertyIDs relate and
// those the rows rowIDs are in, of those it hasn't read.
func (elsewhere *relationRowsElsewhere) prime(propertyIDs, rowIDs []string) error {
	properties := unknownRelationIDs(propertyIDs, elsewhere.targets)
	rows := unknownRelationIDs(rowIDs, elsewhere.sources)
	if len(properties) > 0 {
		encoded, err := json.Marshal(properties)
		if err != nil {
			return err
		}
		read := []struct {
			ID     string `db:"id"`
			Target string `db:"target"`
		}{}
		if err := elsewhere.app.DB().NewQuery(`
			SELECT [[id]], COALESCE(json_extract([[config]], '$.relationDatabaseId'), '') AS [[target]]
			FROM {{leafen_database_properties}}
			WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND json_valid([[config]])
		`).Bind(dbx.Params{"ids": string(encoded)}).All(&read); err != nil {
			return err
		}
		// Known once read: a property read with no target relates nothing.
		for _, id := range properties {
			elsewhere.targets[id] = ""
		}
		for _, property := range read {
			elsewhere.targets[property.ID] = property.Target
		}
	}
	if len(rows) > 0 {
		encoded, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		read := []struct {
			ID     string `db:"id"`
			Source string `db:"data_source_id"`
		}{}
		if err := elsewhere.app.DB().NewQuery(`
			SELECT [[id]], [[data_source_id]] FROM {{leafen_database_rows}}
			WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
		`).Bind(dbx.Params{"ids": string(encoded)}).All(&read); err != nil {
			return err
		}
		// Known once read: a row read nowhere is gone, for the other rules.
		for _, id := range rows {
			elsewhere.sources[id] = ""
		}
		for _, row := range read {
			elsewhere.sources[row.ID] = row.Source
		}
	}
	return nil
}

// unknownRelationIDs are ids, each once and in order, that known doesn't
// hold: a set keeps it one pass over a long relation's thousands of rows.
func unknownRelationIDs(ids []string, known map[string]string) []string {
	var unknown []string
	var seen map[string]struct{}
	for _, id := range ids {
		if _, held := known[id]; held || id == "" {
			continue
		}
		if seen == nil {
			seen = make(map[string]struct{}, len(ids))
		}
		if _, twice := seen[id]; !twice {
			seen[id] = struct{}{}
			unknown = append(unknown, id)
		}
	}
	return unknown
}

// knowTargets takes the data sources relations relate, by relation, from a
// read that has them already, as a query's context does.
func (elsewhere *relationRowsElsewhere) knowTargets(targets map[string]string) {
	for propertyID, target := range targets {
		if _, known := elsewhere.targets[propertyID]; !known && propertyID != "" {
			elsewhere.targets[propertyID] = target
		}
	}
}

// away reports whether rowID, which the relation propertyID names, is in
// another data source than the one the relation relates.
func (elsewhere *relationRowsElsewhere) away(propertyID, rowID string) (bool, error) {
	target, targetKnown := elsewhere.targets[propertyID]
	source, sourceKnown := elsewhere.sources[rowID]
	if !targetKnown || !sourceKnown {
		if err := elsewhere.prime([]string{propertyID}, []string{rowID}); err != nil {
			return false, err
		}
		target, source = elsewhere.targets[propertyID], elsewhere.sources[rowID]
	}
	return target != "" && source != "" && source != target, nil
}

// shown is a relation propertyID's stored value without the rows away from
// its data source, and whether it left any out.
func (elsewhere *relationRowsElsewhere) shown(propertyID string, value json.RawMessage) (json.RawMessage, bool, error) {
	ids := graphRelationRowIDs(value)
	if err := elsewhere.prime([]string{propertyID}, ids); err != nil {
		return value, false, err
	}
	kept := make([]string, 0, len(ids))
	for _, id := range ids {
		away, err := elsewhere.away(propertyID, id)
		if err != nil {
			return value, false, err
		}
		if !away {
			kept = append(kept, id)
		}
	}
	if len(kept) == len(ids) {
		return value, false, nil
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return value, false, err
	}
	return encoded, true, nil
}
