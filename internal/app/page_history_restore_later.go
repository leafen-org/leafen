package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// pageHistoryLaterBlocks settles the page's databases and what the page holds
// now that the version it goes back to doesn't: a sub-page made since goes
// to the trash, where it can be
// restored. One the person may not put there stays the page's sub-page, its
// block after the version's, as does a page that was in the version's wiki
// with no link in its body: with its block gone, a page left under this one
// showed neither in its body nor in the trash. Without the page's databases
// (the restore's option left off) the
// databases stay as they are now: one made since stays, after the version's
// blocks, and one the version held that the page doesn't hold now stays away
// — an inline or full-page database since moved to the trash, a linked view
// since removed, none of them back nor in the restore's preview; before, it
// came back, a linked view with its tabs. With the databases, the version's
// come back and those made
// since leave, a full-page one to the trash. A wiki's database is no such
// database: it comes back with its wiki, and stays with it, and so do the
// links of the wiki's pages made since, unless the version's rows come back
// with it. It returns the
// sub-pages to put in the trash once the page is restored. The page's
// structure is only read here.
func pageHistoryLaterBlocks(
	app core.App, actorID, pageID string, target pageHistoryMaterializedState, restoreDatabases bool,
	shape pageHistoryRestoreShape, documents *pageHistoryDocuments, by pageHistoryRestoreBy,
) ([]string, error) {
	current, _, found, err := documents.read(app, ygoStructuralStream, pageID)
	if err != nil || !found {
		return nil, err
	}
	now := shape.Now
	then, err := structuralMetadata(target.Structural)
	if err != nil {
		return nil, err
	}
	if !restoreDatabases {
		if err := leavePageHistoryDatabasesAway(app, target, now, then, shape); err != nil {
			return nil, err
		}
		keepPageHistoryDatabasesAsNow(target, now, then)
	}
	links, linked := map[string]string{}, pageHistorySubPages(then)
	if shape.StaysWiki && (!restoreDatabases || !shape.StandsInVersion) {
		links = markedWikiPageLinks(now)
	}
	order, err := structuralOrder(current, "")
	if err != nil {
		return nil, err
	}
	// The page's own top blocks in their order first, then any deeper ones.
	ids := append([]string{}, order...)
	listed := map[string]bool{}
	for _, id := range order {
		listed[id] = true
	}
	for id := range now {
		if !listed[id] {
			ids = append(ids, id)
		}
	}
	trash := []string{}
	kept := []string{}
	for _, id := range ids {
		entry := now[id]
		if _, there := then[id]; there {
			continue
		}
		database, err := isPageHistoryDatabaseBlock(app, id, entry)
		if err != nil {
			return nil, err
		}
		switch {
		case database && !restoreDatabases:
			kept = append(kept, id)
		case database:
			// Taken back with the page's databases: it leaves the page, and a
			// full-page database goes to the trash.
			if isChildPageBlock(id, entry) || entry.Type == graphBlockTypeChildDatabase {
				if child, _ := entry.Content["childPageId"].(string); child != "" {
					goes, err := laterPageHistorySubPageGoes(app, actorID, by, target, shape, child)
					if err != nil {
						return nil, err
					}
					if goes {
						trash = append(trash, child)
					} else {
						kept = append(kept, id)
					}
				}
			}
		case isChildPageBlock(id, entry):
			goes, err := laterPageHistorySubPageGoes(app, actorID, by, target, shape, id)
			if err != nil {
				return nil, err
			}
			if goes {
				trash = append(trash, id)
			} else {
				kept = append(kept, id)
			}
		case links[id] != "" && !linked[links[id]]:
			kept = append(kept, id)
		}
	}
	appendPageHistoryBlocks(target, now, kept)
	return trash, nil
}

// laterPageHistorySubPageGoes reports whether a sub-page the version's blocks
// don't hold goes to the trash: one made since that the person may put there
// and that no other operation holds. The restore's answer says of the others
// (pageHistorySubPagesStayed).
func laterPageHistorySubPageGoes(
	app core.App, actorID string, by pageHistoryRestoreBy, target pageHistoryMaterializedState, shape pageHistoryRestoreShape, pageID string,
) (bool, error) {
	if held, err := pageHistoryPageInWikiThen(app, target, shape.Then, pageID, shape.At); err != nil || held {
		return false, err
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return false, refusedUnlessStorage(nil, err)
	}
	if err := by.refusesHeldSubPage(app, actorID, page); err != nil {
		return false, err
	}
	if _, err := authorizePageBody(app, actorID, pageID, permissionWorkspaceWrite); isPermissionDenied(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	fenced, err := pageHistorySubPageFenced(app, page)
	return !fenced && err == nil, err
}

// leavePageHistoryDatabasesAway takes out of the version's blocks the
// databases the page doesn't hold now, so that a restore leaving the
// databases as they are doesn't bring them back. A database moved to another
// page stays there too, as it did (bringBackPageHistoryBlocks). The database
// of the wiki the page turns into again comes back with it.
func leavePageHistoryDatabasesAway(
	app core.App, target pageHistoryMaterializedState, now, then map[string]structuralBlockMetadata, shape pageHistoryRestoreShape,
) error {
	away := map[string][]string{}
	for id, entry := range then {
		if _, there := now[id]; there || shape.Back && id == shape.Then.BlockID {
			continue
		}
		database, err := isPageHistoryDatabaseBlock(app, id, entry)
		if err != nil {
			return err
		}
		if database {
			away[entry.ParentID] = append(away[entry.ParentID], id)
		}
	}
	if len(away) == 0 {
		return nil
	}
	orders := map[string][]string{}
	for parentID := range away {
		order, err := structuralOrder(target.Structural, parentID)
		if err != nil {
			return err
		}
		orders[parentID] = order
	}
	target.Structural.Transact(func(transaction *crdt.Transaction) {
		metadata := transaction.GetMap(ygoBlockMetadataRoot)
		for parentID, ids := range away {
			leaving := map[string]bool{}
			for _, id := range ids {
				leaving[id] = true
				metadata.Delete(transaction, id)
			}
			array := transaction.GetArray(blockOrderRoot(parentID))
			// From the end, so each index still stands.
			for index := len(orders[parentID]) - 1; index >= 0; index-- {
				if leaving[orders[parentID][index]] {
					array.Delete(transaction, index, 1)
				}
			}
		}
	})
	return nil
}

// keepPageHistoryDatabasesAsNow writes into the version's blocks the
// content of the page's database blocks as they stand now, each where the
// version has it, so that a restore leaving the databases as they are
// doesn't give them the sources, links or selected tab they had then: the
// restore lists them "변경 없이 유지될 항목" and leaves a data source moved
// since to another database on the page where it stands. Taken back as the version had them,
// the source went back to the database it had left.
func keepPageHistoryDatabasesAsNow(target pageHistoryMaterializedState, now, then map[string]structuralBlockMetadata) {
	kept := []string{}
	for id, entry := range then {
		if current, there := now[id]; there && entry.Type == graphBlockTypeInlineDatabase &&
			current.Type == graphBlockTypeInlineDatabase {
			kept = append(kept, id)
		}
	}
	if len(kept) == 0 {
		return
	}
	target.Structural.Transact(func(transaction *crdt.Transaction) {
		metadata := transaction.GetMap(ygoBlockMetadataRoot)
		for _, id := range kept {
			metadata.Set(transaction, id, map[string]any{
				"parentId": then[id].ParentID, "type": graphBlockTypeInlineDatabase, "content": now[id].Content,
			})
		}
	})
}

// isPageHistoryDatabaseBlock is whether a block is a database: an inline one (a
// linked view too), or a full-page one under the page.
func isPageHistoryDatabaseBlock(app core.App, id string, entry structuralBlockMetadata) (bool, error) {
	if entry.Type == graphBlockTypeInlineDatabase || entry.Type == graphBlockTypeChildDatabase {
		return true, nil
	}
	if entry.Type != graphBlockTypeChildPage {
		return false, nil
	}
	child, _ := entry.Content["childPageId"].(string)
	if child == "" {
		return false, nil
	}
	page, err := app.FindRecordById(pagesCollection, child)
	if err != nil {
		return false, refusedUnlessStorage(nil, err)
	}
	return isFullPageDatabase(page), nil
}

// trashPageHistoryLaterSubPages puts the sub-pages a restore left out in the
// trash, each as the person restoring would. Those that couldn't go stayed on
// the page (laterPageHistorySubPageGoes): one refused here would be on no page
// and in no trash, so the restore is.
func trashPageHistoryLaterSubPages(app core.App, actorID, requestID string, pageIDs []string) error {
	for _, id := range pageIDs {
		page, err := app.FindRecordById(pagesCollection, id)
		if storageFailure(err) {
			return err
		}
		if err != nil || page.GetBool("in_trash") {
			continue
		}
		input := normalizePageMetadataInput(pageMetadataInput{
			Title: page.GetString("title"), ParentID: page.GetString("parent_id"), InTrash: true,
			MutationID: pageHistoryTrashedSubPageChange(requestID, id), BaseCursor: page.GetInt("cursor"),
		})
		_, status, err := applyPageMetadata(app, actorID, id, input, pageMetadataRequestHash(id, input))
		if err != nil {
			return err
		}
		if status != pageMetadataApplied {
			return errPageHistorySubPageHeld
		}
	}
	return nil
}
