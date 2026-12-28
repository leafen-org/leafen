package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A dependency's link is what the two pages' relations hold — the one before
// in the later page's Blocked by, the later in the earlier one's Blocking — so
// it shows to who sees either value under its property's access rule
// (database_value_sight.go). To anyone else the two aren't linked.

// shownDatabaseDependencyEdges are a window of up to limit links the reader
// sees, read on from the cursor, and whether they see more past them.
func shownDatabaseDependencyEdges(app core.App, readerID string, binding storedDatabaseDependencyBinding, limit int, cursor databaseDependencyCursor,
	read func(databaseDependencyCursor) ([]storedDatabaseDependencyEdge, bool, error),
) ([]storedDatabaseDependencyEdge, bool, error) {
	sight := newDatabaseValueSight(app, readerID)
	ruled := ""
	for _, propertyID := range []string{binding.PredecessorPropertyID, binding.SuccessorPropertyID} {
		sourceID, err := sight.source(propertyID)
		if err != nil {
			return nil, false, err
		}
		ruled += sourceID
	}
	if ruled == "" {
		return read(cursor)
	}
	shown := []storedDatabaseDependencyEdge{}
	for {
		edges, more, err := read(cursor)
		if err != nil {
			return nil, false, err
		}
		for _, edge := range edges {
			sees, err := sight.shows(edge.SuccessorRowID, binding.PredecessorPropertyID)
			if err == nil && !sees {
				sees, err = sight.shows(edge.PredecessorRowID, binding.SuccessorPropertyID)
			}
			if err != nil {
				return nil, false, err
			}
			if !sees {
				continue
			}
			if len(shown) == limit {
				return shown, true, nil
			}
			shown = append(shown, edge)
		}
		if !more {
			return shown, false, nil
		}
		last := edges[len(edges)-1]
		cursor.PredecessorRowID, cursor.SuccessorRowID, cursor.RelatedRowID, cursor.EdgeID = last.PredecessorRowID, last.SuccessorRowID, last.RelatedRowID, last.ID
	}
}
