package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A query reads a relation without the rows it names that are now in
// another database (database_relation_moved_targets.go): its filters do not
// find them — a relation holding only such a row is not counted as not
// empty — and its formulas read past them.
// relation's rows without them (loadDatabaseQueryRelationItemWindow).
//
// Where the named rows are is read for the query source's own rows, once
// each per request: the rows of a window at once before they are evaluated,
// the others as each is read. Read each request for every row a relation
// names, it took a sort by a rollup of 4,000 rows (40,000 items, 235
// requests) from 29 s to 112 s on a NAS-class server, and a table's opening
// from 140 ms to 260 ms (2026-11-29); read too for the related rows a rollup
// reads, whose relations name the query's rows back, one lookup each, the
// sort took 35 s on this Mac instead of 3.

// databaseQueryRowsAway is where the rows the query source's relations name
// are, read as the query reads them.
type databaseQueryRowsAway struct {
	*relationRowsElsewhere
	// relations are the source's own relations, the cells it reads past
	// rows away in.
	relations map[string]bool
}

// newDatabaseQueryRowsAway reads, for the relations of a query's source
// among properties, the related sources targets names, where the rows their
// cells name are.
func newDatabaseQueryRowsAway(
	app core.App, properties []storedDatabaseQueryProperty, targets map[string]string,
) *databaseQueryRowsAway {
	away := &databaseQueryRowsAway{relationRowsElsewhere: newRelationRowsElsewhere(app), relations: map[string]bool{}}
	for _, property := range properties {
		if property.Type == graphValueTypeRelation {
			away.relations[property.ID] = true
		}
	}
	away.knowTargets(targets)
	return away
}

// readsPast reports whether the query reads the relation propertyID without
// the rows away: one of its source's own, not closed to the reading.
func (context databaseQueryContext) readsPast(propertyID string) bool {
	return context.Away != nil && context.Away.relations[propertyID] && !context.ClosedRelations[propertyID]
}

// primeRelationCells reads at once where the rows the relation cells of rows,
// by row, name are, for the rows' reading after (relationCellsAsRead).
func (context databaseQueryContext) primeRelationCells(rows map[string]map[string]graphRowValue) {
	if context.Away == nil {
		return
	}
	properties, named := []string{}, []string{}
	for _, values := range rows {
		for propertyID, value := range values {
			if value.Type == graphValueTypeRelation && context.readsPast(propertyID) {
				properties = append(properties, propertyID)
				named = append(named, graphRelationRowIDs(value.Value)...)
			}
		}
	}
	// dropped read: a row whose place this misses is read again, and left out if that fails too (relationCellsAsRead)
	_ = context.Away.prime(properties, named)
}

// awayOrUnread reports whether a row a relation names is in another database
// than the relation's, or its place can't be read: left out either way, as
// an agent's read leaves it.
func (context databaseQueryContext) awayOrUnread(propertyID, rowID string) bool {
	away, err := context.Away.away(propertyID, rowID)
	return err != nil || away
}

// relationCellsAsRead is a row's relation cells without the rows each names
// that are away, or nil when none names one.
func (context databaseQueryContext) relationCellsAsRead(values map[string]graphRowValue) map[string]graphRowValue {
	if context.Away == nil {
		return nil
	}
	var read map[string]graphRowValue
	for propertyID, value := range values {
		if value.Type != graphValueTypeRelation || !context.readsPast(propertyID) {
			continue
		}
		ids := graphRelationRowIDs(value.Value)
		// Where the rows the cell names are, read at once for those not
		// read yet: looked up one by one, a row related to 3,000 pages ran
		// 3,000 statements each time a query read it, half of the query.
		// dropped read: a row whose place this misses is read again, and left out if that fails too (awayOrUnread)
		_ = context.Away.prime([]string{propertyID}, ids)
		kept := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return context.awayOrUnread(propertyID, id) })
		if len(kept) == len(ids) {
			continue
		}
		encoded, err := json.Marshal(kept)
		if err != nil {
			continue
		}
		if read == nil {
			read = make(map[string]graphRowValue, len(values))
			for key, each := range values {
				read[key] = each
			}
		}
		read[propertyID] = graphRowValue{Type: value.Type, Value: encoded, Spans: value.Spans}
	}
	return read
}
