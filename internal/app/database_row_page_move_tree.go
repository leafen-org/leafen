package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// databaseRowPageMoveTreeRow is a moved row: the row itself and every
// sub-item under it, which move with it.
type databaseRowPageMoveTreeRow struct {
	ID       string `db:"id"`
	ParentID string `db:"subitem_parent_id"`
	Depth    int    `db:"depth"`
}

// databaseRowPageMoveTree lists the row and its sub-items, parents first.
// A move is still one change, so a tree past half a change's operations is
// refused as a conflict.
func databaseRowPageMoveTree(app core.App, authority databaseRowPageAuthority) ([]databaseRowPageMoveTreeRow, error) {
	tree, err := databaseRowTreeRead(app, authority, false)
	if err != nil {
		return nil, err
	}
	rows := make([]databaseRowPageMoveTreeRow, len(tree))
	for index, row := range tree {
		rows[index] = databaseRowPageMoveTreeRow{ID: row.ID, ParentID: row.ParentID, Depth: row.Depth}
	}
	return rows, nil
}

func databaseRowPageMoveTreeIDs(tree []databaseRowPageMoveTreeRow) []string {
	ids := make([]string, len(tree))
	for index, row := range tree {
		ids[index] = row.ID
	}
	return ids
}

// databaseRowPageMoveTreeOperations writes the moved rows in the target,
// after its last row (tail), as a page moved into a database goes:
// the row leaves its parent item and each sub-item keeps its own. The row
// itself goes to the place given (at), as undoing a move puts it back where
// it stood; none is after the last.
func databaseRowPageMoveTreeOperations(
	tree []databaseRowPageMoveTreeRow, values databaseRowPageMoveValues, targetDataSourceID, tail, at string,
) ([]graphOperation, error) {
	operations := make([]graphOperation, 0, len(tree))
	position := tail
	for index, row := range tree {
		var parentID *string
		if index > 0 {
			parentID = optionalDatabaseRowParent(row.ParentID)
		}
		var err error
		if position, err = databasePositionAfter(position); err != nil {
			return nil, err
		}
		place := position
		if index == 0 && at != "" {
			place = at
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertRow, Row: &graphDatabaseRow{
			ID: row.ID, DataSourceID: targetDataSourceID, SubitemParentID: parentID,
			Position: place, Values: values.Values[row.ID],
		}})
	}
	return operations, nil
}
