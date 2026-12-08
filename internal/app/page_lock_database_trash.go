package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// inlineDatabaseTrashedFromLockedPage reports whether an operation takes an
// inline database of the page off it, to the trash, the database not locked
// itself: a page's lock keeps its blocks but leaves its databases to their
// own lock, and its database's block menu there still offers "휴지통으로
// 이동", which takes the database off the page while the page stays locked;
// a locked database's menu offers none (Notion's, seen 2026-12-08 in Chrome,
// two tabs at two times).
func inlineDatabaseTrashedFromLockedPage(app core.App, ownerID, pageID string, operation graphOperation) (bool, error) {
	if operation.Kind != graphOperationKindDeleteBlock || operation.Deletion == nil {
		return false, nil
	}
	stored, found, err := loadStoredDatabaseBlock(app, ownerID, pageID, operation.Deletion.BlockID)
	if err != nil || !found || stored.Type != graphBlockTypeInlineDatabase {
		return false, err
	}
	return !databaseBlockContentLocked([]byte(stored.Content)), nil
}
