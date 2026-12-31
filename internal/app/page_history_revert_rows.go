package app

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Reverting a connection's changes takes back what they did to the rows of
// the page's databases, as a version's restore does: a row they added goes to
// the trash, one they removed comes back from it, and one they edited takes
// the values they changed back. Each value goes back while it reads as they
// left it; one someone else changed afterwards is kept, and the revert names
// it, as it names one whose property is gone since
// (page_history_revert_gone.go). A row they added that someone else worked in
// is kept whole (page_history_revert_rows_held.go). Each row is found where
// it is now (page_history_revert_rows_now.go).

// pageHistoryRevertCell is a value the changes of a page's history changed.
type pageHistoryRevertCell struct {
	Type string
	// Before is the value as it was before the reverted versions, where they
	// edited it (reverted) and not someone else alone.
	Before   pageHistoryRowValue
	reverted bool
	// Left is the value as they left it, where a later change says so, naming
	// what it replaced; else it is read from the row's own history at At, the
	// moment of their last change to it.
	Left *pageHistoryRowValue
	At   int64
	// untold is one of theirs from before changes kept what they replaced.
	untold bool
	// again is one they edited after someone else had changed the row.
	again bool
}

// pageHistoryRevertRow is what the reverted versions did to a row.
type pageHistoryRevertRow struct {
	// Change is their first change to it, and Trashed whether they left it in
	// the trash.
	Change  string
	Trashed bool
	Cells   map[string]*pageHistoryRevertCell
	// Since and At are the moments of their first and last changes to it.
	Since, At int64
	// shared is whether someone else changed it after their first.
	shared bool
}

// notePageHistoryRevertRow keeps a version's change to a row from the first
// reverted version's on: what it did, and the values as it found them.
func notePageHistoryRevertRow(rows map[string]*pageHistoryRevertRow, change pageHistoryRowChange, reverted bool, at int64) {
	row := rows[change.ID]
	if row == nil {
		if !reverted {
			return
		}
		row = &pageHistoryRevertRow{Change: change.Change, Cells: map[string]*pageHistoryRevertCell{}, Since: at}
		rows[change.ID] = row
	}
	if reverted {
		row.At = at
		switch change.Change {
		case pageHistoryChangeRowTrashed:
			row.Trashed = true
		case pageHistoryChangeRowRestored:
			row.Trashed = false
		}
	} else {
		row.shared = true
	}
	edited := make(map[string]string, len(change.Values)+len(change.Unspelled))
	for _, value := range change.Values {
		edited[value.PropertyID] = value.Type
	}
	for propertyID, valueType := range change.Unspelled {
		edited[propertyID] = valueType
	}
	for propertyID, valueType := range edited {
		row.noteCell(propertyID, valueType, change, reverted, at)
	}
}

func (row *pageHistoryRevertRow) noteCell(propertyID, valueType string, change pageHistoryRowChange, reverted bool, at int64) {
	cell, before, told := row.Cells[propertyID], change.Before[propertyID], change.Before != nil
	if cell == nil {
		cell = &pageHistoryRevertCell{Type: valueType, Before: before, At: row.At}
		row.Cells[propertyID] = cell
	}
	if cell.Left == nil && told && (cell.reverted || !reverted) {
		cell.Left = &before
	}
	if !reverted {
		return
	}
	// It goes back to what someone else made of it between their changes, and
	// in a row they added, kept for someone else's change, to what it was then.
	kept := row.shared && !cell.again && (row.Change == pageHistoryChangeRowAdded || row.Change == pageHistoryChangeRowRestored)
	if !cell.reverted || kept || cell.Left != nil && !pageHistoryRowValuesAlike(*cell.Left, before, true) {
		cell.Before = before
	}
	cell.Type, cell.reverted, cell.Left, cell.At = valueType, true, nil, at
	cell.untold, cell.again = cell.untold || !told, cell.again || row.shared
}

// pageHistoryRevertRows is a plan's rows as they go back now: a database at a
// time on the page holding it, with the rows it takes back and the values.
type pageHistoryRevertRows struct {
	restores map[pageHistoryRevertRowPlace]*pageHistoryDatabaseRestore
	// rows are how many rows go back in any way, returned those that come
	// back from the trash, and cells the values that go back.
	rows, returned, cells int
}

// planPageHistoryRevertRows plans a plan's rows as they stand now. One no
// database holds now is kept, as is one someone put in the trash since, a
// value changed since or of a property gone since, and a row or a value the
// person may not change by hand. A row whose own sharing closes it to them
// (database_row_unlinked_access.go) is left out, and nothing says it is
// there: it is in no count, among no names and not in what was kept. One such
// row or value used to refuse the whole revert, and a closed row the
// connection had added went to the trash with the others.
func planPageHistoryRevertRows(app core.App, actorID string, plan *pageHistoryRevertPlan) (pageHistoryRevertRows, error) {
	planned := pageHistoryRevertRows{restores: map[pageHistoryRevertRowPlace]*pageHistoryDatabaseRestore{}}
	ids := make([]string, 0, len(plan.Rows))
	for id := range plan.Rows {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	asked := map[string]pageHistoryRevertHolder{}
	keep := func(field, reason string) {
		plan.Kept = append(plan.Kept, pageHistoryRevertKept{Field: field, Reason: reason})
	}
	restoreAt := func(authority databaseRowPageAuthority) *pageHistoryDatabaseRestore {
		place := pageHistoryRevertRowPlace{pageID: authority.ContainerPageID, sourceID: authority.DataSourceID}
		if planned.restores[place] == nil {
			planned.restores[place] = &pageHistoryDatabaseRestore{sourceID: authority.DataSourceID}
		}
		return planned.restores[place]
	}
	access, err := unlinkedRowAccessFor(app, actorID, ids)
	if err != nil {
		return planned, err
	}
	going, trashed, sight := []pageHistoryRevertRowGoing{}, map[string]bool{}, newDatabaseValueSight(app, actorID)
	for _, id := range ids {
		row := plan.Rows[id]
		authority, err := readDatabaseRowPageAuthority(app, id)
		if errors.Is(err, errDatabaseRowPageNotFound) || errors.Is(err, sql.ErrNoRows) {
			keep(id, pageHistoryRevertChangedLater)
			continue
		}
		if err != nil {
			return planned, err
		}
		if access.hides(id) {
			continue
		}
		holder, err := pageHistoryRevertHolderOf(app, actorID, authority.ContainerPageID, asked)
		if err != nil {
			return planned, err
		}
		if !holder.may {
			keep(id, pageHistoryRevertDatabase)
			continue
		}
		if access.readOnly(id) {
			keep(id, pageHistoryRevertNotAllowed)
			continue
		}
		now, err := readPageHistoryRevertRowNow(app, id, row.At)
		if err != nil {
			return planned, err
		}
		took := false
		if !plan.cellsAlone(id) && (row.Change == pageHistoryChangeRowAdded || row.Change == pageHistoryChangeRowRestored) {
			if authority.TrashedAt != 0 {
				continue
			}
			changed, err := now.anyChangedSince(app, id, row)
			if err != nil {
				return planned, err
			}
			going = append(going, pageHistoryRevertRowGoing{authority: authority, row: row, changed: changed})
			if !changed {
				continue
			}
			// Kept whole, but for what they changed after someone else had.
			for propertyID, cell := range row.Cells {
				if !cell.again {
					delete(row.Cells, propertyID)
				}
			}
		} else if authority.TrashedAt != 0 {
			if !row.Trashed && row.Change != pageHistoryChangeRowRemoved || plan.cellsAlone(id) {
				keep(id, pageHistoryRevertChangedLater)
				continue
			}
			root, err := databaseRowTrashEventRoot(authority)
			if err != nil {
				return planned, err
			}
			// It comes back with the row it went to the trash under.
			if access.readOnly(root) {
				keep(id, pageHistoryRevertNotAllowed)
				continue
			}
			if restore := restoreAt(authority); !trashed[root] {
				trashed[root] = true
				restore.rowsBack = append(restore.rowsBack, root)
			}
			planned.returned++
			took = true
		}
		values, left, err := now.valuesBack(app, id, row)
		if err != nil {
			return planned, err
		}
		gone, err := leavePageHistoryRevertGoneValues(app, authority, values)
		if err != nil {
			return planned, err
		}
		keepPageHistoryRevertGoneValues(plan, id+"/", gone)
		keepPageHistoryRevertGoneValues(plan, id+"/", left)
		unreachable, err := leavePageHistoryUnreachableRelations(app, actorID, holder.authorization, values, now.now)
		if err != nil {
			return planned, err
		}
		keepPageHistoryRevertValues(plan, id+"/", unreachable, pageHistoryRevertDatabase)
		uneditable, err := leaveUneditableRowValues(sight, id, values)
		if err != nil {
			return planned, err
		}
		keepPageHistoryRevertValues(plan, id+"/", uneditable, pageHistoryRevertNotAllowed)
		if len(values) > 0 {
			restore := restoreAt(authority)
			restore.rows = append(restore.rows, graphOperation{Kind: graphOperationKindUpsertRow, Row: &graphDatabaseRow{
				ID: id, DataSourceID: authority.DataSourceID, SubitemParentID: optionalDatabaseRowParent(authority.SubitemParentID),
				Position: authority.Position, Values: values,
			}})
			planned.cells += len(values)
			took = true
		}
		if took {
			planned.rows++
		}
	}
	reasons, err := pageHistoryRevertRowsHeld(app, going, plan.with)
	if err != nil {
		return planned, err
	}
	for _, row := range going {
		if reason := reasons[row.authority.RowID]; reason != "" {
			keep(row.authority.RowID, reason)
			continue
		}
		restore := restoreAt(row.authority)
		restore.rowsAway = append(restore.rowsAway, row.authority)
		planned.rows++
	}
	return planned, nil
}

// places are where the rows' changes are made, in order.
func (planned pageHistoryRevertRows) places() []pageHistoryRevertRowPlace {
	places := make([]pageHistoryRevertRowPlace, 0, len(planned.restores))
	for place := range planned.restores {
		places = append(places, place)
	}
	sort.Slice(places, func(left, right int) bool {
		if places[left].pageID != places[right].pageID {
			return places[left].pageID < places[right].pageID
		}
		return places[left].sourceID < places[right].sourceID
	})
	return places
}

// revertPageHistoryRows carries out a plan's rows and answers them.
func (p *pocketBaseYgoPersistence) revertPageHistoryRows(
	ctx context.Context, actorID, requestID string, plan *pageHistoryRevertPlan,
) (pageHistoryRevertRows, error) {
	planned, err := planPageHistoryRevertRows(p.app, actorID, plan)
	if err != nil {
		return planned, err
	}
	for _, place := range planned.places() {
		if err := p.applyPageHistoryDatabaseRestore(ctx, actorID, place.pageID, requestID, *planned.restores[place]); err != nil {
			return planned, err
		}
	}
	return planned, nil
}
