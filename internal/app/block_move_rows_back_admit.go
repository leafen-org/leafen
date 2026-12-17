package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A way back out of a database's rows is checked as it is taken in, every row
// in one moment's read (withAccessMemo): what the rows have in common — the
// database's page and the person's role on it, the page they go back to,
// whether it is a template's, its fences and the pages above it — is asked
// once, and what each row has of its own — its page, its authority, its
// shares, its place in a wiki — is read for all of them at once
// (primeRelationRowsRemembered). Asked a row at a time, a thousand rows'
// way back was taken in seconds after the press, the tab held from leaving
// all that while.

// blockMoveRowsBackChecked checks each row a way back takes, in its order,
// each named once: one that lives in the data source and may leave it under
// the page it goes back to (checkDatabaseRowToPageParent), as the person may
// change it as it stands; it answers them as the way back's rows.
func blockMoveRowsBackChecked(txApp core.App, actorID string, roots []string, input blockMoveInput) ([]blockMoveRow, error) {
	checks := withAccessMemo(txApp)
	if err := primeRelationRowsRemembered(checks, roots); err != nil {
		return nil, err
	}
	rows, named := make([]blockMoveRow, 0, len(roots)), make(map[string]bool, len(roots))
	for _, root := range roots {
		if named[root] {
			return nil, blockMoveRefused("%s", blockMoveFollowingShape)
		}
		named[root] = true
		authority, err := authorizeDatabaseRowPage(checks, actorID, root, permissionWorkspaceWrite)
		if err != nil || authority.DataSourceID != input.DataSourceID {
			return nil, refusedUnlessStorage(errBlockMoveNotFound, err)
		}
		if err := checkDatabaseRowToPageParent(checks, databaseRowToPageRequest{
			PrincipalID: actorID, RowID: root, ParentID: input.DestinationPageID, Lock: pageLockEnforced,
		}, authority); err != nil {
			return nil, err
		}
		rows = append(rows, blockMoveRow{BlockID: root, PageID: root})
	}
	return rows, nil
}
