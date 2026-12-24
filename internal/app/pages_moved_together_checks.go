package app

import (
	"maps"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Pages moved together (child_page_blocks_moved.go) go to one page, mostly
// from one, and each asked anew who the mover is in the workspace, what they
// may do with the page they leave and with the one they go to, and with
// those above both: half of what was left of the move's time once its bodies
// were changed together. A transaction is the only one writing while it
// lasts, so those answers change only by what it writes itself. A page moved
// under another writes its own place, shares and roles and those of the
// pages under it, and nothing of any other page: what was asked of the two
// parents is kept from one page to the next, what is asked of a page itself
// only until that page is written, and nothing at all once a page with
// others under it, or one asked about as a parent, has moved.

// movedPagesChecks are the answers pages moved together share.
type movedPagesChecks struct {
	// shared are the answers about the parents asked about, asked.
	shared map[any]accessMemoEntry
	asked  map[string]bool
	// page is the page being moved, and own the answers asked for it: kept
	// without the app that asked, which is the transaction (transactionKept).
	page string
	own  map[any]accessMemoEntry
}

// checksOf is the app a page's move asks its checks of: the same until the
// page is written (written). One that goes to the top of a place asks
// everything for itself, as a page moved alone does: there its shares go too.
func (moved *movedChildPages) checksOf(app core.App, principalID, pageID, parentID string) (core.App, error) {
	checks := &moved.checks
	if checks.own != nil && checks.page == pageID {
		return &accessMemoApp{App: app, memo: checks.own}, nil
	}
	own := &accessMemoApp{App: app, memo: map[any]accessMemoEntry{}}
	checks.page, checks.own = pageID, own.memo
	if parentID == "" || checks.asked[pageID] {
		return own, nil
	}
	leaves := struct {
		ParentID string `db:"parent_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[parent_id]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": pageID}).One(&leaves); err != nil {
		return own, ignoreNoRows(err)
	}
	if checks.shared == nil {
		checks.shared, checks.asked = map[any]accessMemoEntry{}, map[string]bool{}
	}
	about := &accessMemoApp{App: app, memo: checks.shared}
	for _, parent := range []string{parentID, leaves.ParentID} {
		if parent == "" || parent == pageID || checks.asked[parent] {
			continue
		}
		checks.asked[parent] = true
		// Asked for what they leave in the memo: each check asks its own again, and answers for it.
		if _, err := authorizePageBody(about, principalID, parent, permissionWorkspaceWrite); storageFailure(err) {
			return nil, err
		}
		if _, err := pageInTrashPath(about, parent); storageFailure(err) {
			return nil, err
		}
	}
	maps.Copy(own.memo, checks.shared)
	// Above one of the parents, its record is read again: it is written from it.
	delete(own.memo, recordMemoKey{collection: pagesCollection, id: pageID})
	return own, nil
}

// written says the page being moved is written: what was asked for it no
// longer holds, nor, where others are under it or it was asked about as a
// parent, what the pages share.
func (moved *movedChildPages) written(app core.App, pageID string) error {
	checks := &moved.checks
	checks.page, checks.own = "", nil
	if checks.shared == nil {
		return nil
	}
	above := checks.asked[pageID]
	if !above {
		if err := app.DB().NewQuery(`
			SELECT EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[parent_id]] = {:id} AND [[workspace]] = (
					SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]] = {:id}))
				OR EXISTS (SELECT 1 FROM {{leafen_data_sources}} WHERE [[page_id]] = {:id})
		`).Bind(dbx.Params{"id": pageID}).Row(&above); err != nil {
			return err
		}
	}
	if above {
		checks.shared, checks.asked = nil, nil
	}
	return nil
}

// recordMovedPageInteraction keeps a moved page's interaction to be written
// with those of the pages moved with it, and says whether it did.
func recordMovedPageInteraction(app core.App, interaction pageInteraction) bool {
	moved := childPagesMovedTogether(app)
	if moved != nil {
		moved.interactions = append(moved.interactions, interaction)
	}
	return moved != nil
}
