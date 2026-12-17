package app

import (
	"fmt"
	"strings"
)

// What a refused read of a data source's dependencies says to fix
// (request_refusal.go): the field as the request names it and what it takes,
// after "Check the database dependency request.".

const databaseDependencyCursorProblem = "cursor isn't a nextCursor this read gave for the same rows at the same expectedRevision: leave it out to read from the start"

var databaseDependencyVisibleRowsProblem = fmt.Sprintf("visibleRowIds lists 1 to %d row IDs, each once, none empty", maxDatabaseDependencyVisibleRows)

// databaseDependencyReadProblem is why what both reads send can't be used, or
// "".
func databaseDependencyReadProblem(dataSourceID string, revision, limit int) string {
	if limit < 1 || limit > maxDatabaseDependencyReadItems {
		return fmt.Sprintf("limit is a number from 1 to %d, not %d", maxDatabaseDependencyReadItems, limit)
	}
	return firstNonempty(identifierFieldProblem("dataSourceId", dataSourceID, maxGraphIdentifierLength, true),
		expectedRevisionProblem("expectedRevision", revision, 1, "the dependency configuration's revision as a timeline view of the data source reads it"))
}

// databaseDependencyEdgesProblem is why one row's links can't be read.
func databaseDependencyEdgesProblem(input databaseDependencyEdgeRequest) string {
	if input.Direction != databaseDependencyDirectionPredecessors && input.Direction != databaseDependencyDirectionSuccessors {
		return fmt.Sprintf("direction is %s or %s, not %.80q", databaseDependencyDirectionPredecessors, databaseDependencyDirectionSuccessors, input.Direction)
	}
	return firstNonempty(databaseDependencyReadProblem(input.DataSourceID, input.ExpectedRevision, input.Limit),
		identifierFieldProblem("rowId", input.RowID, maxGraphIdentifierLength, true), queryPathProblem)
}

// databaseDependencyGraphProblem is why the links among the rows a view shows
// can't be read.
func databaseDependencyGraphProblem(input databaseDependencyGraphRequest) string {
	seen := map[string]bool{}
	for _, id := range input.VisibleRowIDs {
		id = strings.TrimSpace(id)
		if id == "" || len(id) > maxGraphIdentifierLength || seen[id] {
			return databaseDependencyVisibleRowsProblem
		}
		seen[id] = true
	}
	if len(seen) < 1 || len(seen) > maxDatabaseDependencyVisibleRows {
		return databaseDependencyVisibleRowsProblem
	}
	return firstNonempty(databaseDependencyReadProblem(input.DataSourceID, input.ExpectedRevision, input.Limit), queryPathProblem)
}
