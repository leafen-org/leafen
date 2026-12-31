package app

import (
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A sub-page's line is in the body of the page it is under, and nowhere else:
// its block, or the link marked as a wiki's of a wiki's page. A version may
// hold the lines of sub-pages that have since gone under another page, out of
// the wiki or to the top of a teamspace, or were deleted for good. Those the
// person restoring can move come back first (returnMovedPageHistorySubPages);
// the others stay where they are, so the restored body has no line of theirs,
// and the restore's answer names those that moved. A page at the top of a
// teamspace has no block anywhere to tell where it is, so its own record says.

// pageHistorySubPagePlace is where a sub-page is now: the page it sits under,
// in a wiki too, and the data source it is a row of.
type pageHistorySubPagePlace struct {
	ID       string `db:"id"`
	ParentID string `db:"tree_parent_id"`
	SourceID string `db:"data_source_id"`
}

// pageHistorySubPagePlaces reads where sub-pages are now, by their IDs; one
// deleted for good is nowhere.
func pageHistorySubPagePlaces(app core.App, ids []string) (map[string]pageHistorySubPagePlace, error) {
	places := make(map[string]pageHistorySubPagePlace, len(ids))
	for start := 0; start < len(ids); start += 500 {
		rows := []pageHistorySubPagePlace{}
		if err := app.DB().Select("page.id", "page.data_source_id", pageTreeParentSQL("[[page]]")+" AS [[tree_parent_id]]").
			From(pagesCollection + " AS page").
			Where(dbx.In("page.id", stringSliceAsAny(ids[start:min(start+500, len(ids))])...)).All(&rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			places[row.ID] = row
		}
	}
	return places, nil
}

// pageHistorySubPagesAway are the sub-pages a version's blocks hold that are
// not under the page: whether each still exists, moved elsewhere, or was
// deleted for good. One a copy is still making is under it, not made yet.
func pageHistorySubPagesAway(
	app core.App, workspaceID, pageID string, metadata map[string]structuralBlockMetadata,
) (map[string]bool, error) {
	held := []string{}
	for id, entry := range metadata {
		if isChildPageBlock(id, entry) {
			held = append(held, id)
		}
	}
	for _, id := range markedWikiPageLinks(metadata) {
		held = append(held, id)
	}
	places, err := pageHistorySubPagePlaces(app, held)
	if err != nil {
		return nil, err
	}
	away := map[string]bool{}
	for _, id := range held {
		place, exists := places[id]
		if exists && place.ParentID == pageID {
			continue
		}
		if !exists {
			if coming, err := pageDuplicationTargetToCome(app, id, workspaceID); err != nil {
				return nil, err
			} else if coming {
				continue
			}
		}
		away[id] = exists
	}
	return away, nil
}

// pageHistorySubPagesLeft are the sub-pages a restored version held that
// stayed where they had moved to, by id. A full-page database counts only when
// the page's databases were to come back too: kept as they are, it stays by
// the person's choice. A repeated request answers the same.
func pageHistorySubPagesLeft(app core.App, pageID, versionID string, databases bool) ([]string, error) {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return nil, err
	}
	version, err := loadPageHistoryVersion(app, pageID, versionID)
	if err != nil {
		return nil, err
	}
	state, err := materializePageHistoryParts(app, pageID, version.VersionCursor, pageHistoryReplayStructure)
	if err != nil {
		return nil, err
	}
	metadata, err := structuralMetadata(state.Structural)
	if err != nil {
		return nil, err
	}
	away, err := pageHistorySubPagesAway(app, page.GetString("workspace"), pageID, metadata)
	if err != nil {
		return nil, err
	}
	left := []string{}
	for id, exists := range away {
		if !exists {
			continue
		}
		if database, err := isPageHistoryDatabaseBlock(app, id, metadata[id]); err != nil {
			return nil, err
		} else if !database || databases {
			left = append(left, id)
		}
	}
	sort.Strings(left)
	return left, nil
}
