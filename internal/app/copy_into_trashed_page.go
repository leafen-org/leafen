package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page stands before all of it does: a database page's duplicate and an item
// made from a template show at once, and their databases and sub-pages are
// copied into them after, a large database for minutes
// (database_row_page_database_copies.go); a copied database's items and
// templates take those of their bodies so too. Meanwhile people may send the
// page to the trash, or the page its database is on. The copy goes on there:
// restored, the page is whole. It was refused there before as a person's
// change of a trashed page is, taken as closed to its maker, and passed over:
// each database not yet begun was missing for good from the restored page, and
// no one was told. The sub-pages a copy or a paste brings come one after
// another too, and those not yet begun stayed links to the pages they were to
// be copies of, as they did where the page they are copied from went there.
//
// Only the trash is left aside. The maker's own access to the page, a hold on
// it and a deletion for good are asked as before.

type trashLeftAsideMemoKey struct{}

// leaveTrashAside has the decisions made in a read scope admit a write to the
// body of a page in the trash, for a copy or move under way there.
func leaveTrashAside(scope *accessMemoApp) *accessMemoApp {
	scope.memo[trashLeftAsideMemoKey{}] = accessMemoEntry{value: true}
	return scope
}

func trashLeftAside(app core.App) bool {
	holder, ok := app.(accessMemoHolder)
	if !ok {
		return false
	}
	_, aside := holder.accessMemo()[trashLeftAsideMemoKey{}]
	return aside
}

// pageInTrashWhenAsked says whether a page is in the trash, itself or with one
// above it, and was so already as the copy under way that asks was asked for,
// at askedAt; for one asked for now, 0, whether it is there.
func pageInTrashWhenAsked(app core.App, pageID string, askedAt int64) (bool, error) {
	effect, trashed, err := loadPageTrashEffect(app, pageID)
	if err != nil || !trashed || askedAt == 0 {
		return trashed, err
	}
	at, err := time.Parse(time.RFC3339Nano, effect.TrashedAt)
	return err != nil || at.UnixMilli() < askedAt, nil
}
