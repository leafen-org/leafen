package app

import (
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a restore leaves as it is, and says so. Whoever restores a version may
// be let to change the page and not all of what it holds: a sub-page, a row, a
// value or a property closed to their changes stays as it is, and the answer
// names each beside why (Kept), as a revert's does, so that the page and an
// agent say how many. Nothing is told of what they may not even see. Before,
// the restore said the earlier version was back, and its person took it all to
// be (2026-12-30).

// pageHistoryRestoreHeld is why a sub-page stays that another operation holds:
// a copy or a move of it, an import writing it, the trash being emptied.
const pageHistoryRestoreHeld = "held"

// pageHistoryRestoreLeft is what a restore of the page's databases, or of a
// database page's values, left as they are: the data sources by name
// (pageHistoryKeptSourceNames), and what the person may not change.
type pageHistoryRestoreLeft struct {
	Sources []string
	Kept    []pageHistoryRevertKept
}

// errPageHistorySubPageHeld is a restore that would put a sub-page in the
// trash, or take one out, while another operation holds it: asked again
// (withoutOtherWikiChange) it goes on once that is done.
var errPageHistorySubPageHeld = refuse(errPageHistoryRestoreConflict, "another change holds a page under this one")

// pageHistorySubPageFenced is whether a sub-page the person may change takes no
// change of its place now: the workspace's trash is being emptied, or an import
// writes the page.
func pageHistorySubPageFenced(app core.App, page *core.Record) (bool, error) {
	fenced, err := pageTrashEmptySnapshotFenceActive(app, page.GetString("workspace"))
	if err != nil || fenced {
		return fenced, err
	}
	return workspaceMarkdownReplacePageLeased(app, page.Id, "")
}

// refusesHeldSubPage is errPageHistorySubPageHeld for a sub-page an operation
// holds, unless the restore leaves those as they are.
func (by pageHistoryRestoreBy) refusesHeldSubPage(app core.App, actorID string, page *core.Record) error {
	if by.leavesHeld() {
		return nil
	}
	held, err := pageHistorySubPageFenced(app, page)
	if err == nil && (held || pageHeldForMember(app, actorID, page.Id) != "") {
		return errPageHistorySubPageHeld
	}
	return err
}

// pageHistorySubPagesStayed are the sub-pages a restore left where they were:
// made after the version and still on the page, or in the version and still in
// the trash. One made since the restore itself, or that the person can't open,
// is none of them. A repeated request answers the same.
func pageHistorySubPagesStayed(
	app core.App, actorID, pageID, versionID, requestID string, databases bool,
) ([]pageHistoryRevertKept, error) {
	version, err := loadPageHistoryVersion(app, pageID, versionID)
	if err != nil {
		return nil, err
	}
	restored, err := loadPageHistoryRestoreReceipt(app, actorID, requestID)
	if err != nil {
		return nil, err
	}
	held, err := readPageHistoryVersionHeld(app, pageID, version.VersionCursor, version.CreatedAt)
	if err != nil {
		return nil, err
	}
	// A wiki's pages stay with it.
	if len(held.Wiki.Sources) > 0 {
		return nil, nil
	}
	then, ids := pageHistorySubPages(held.Then), pageHistorySubPages(held.Now)
	maps.Copy(ids, then)
	kept := []pageHistoryRevertKept{}
	for _, id := range workspaceExportSortedKeys(ids) {
		page, err := app.FindRecordById(pagesCollection, id)
		if err != nil {
			if err := refusedUnlessStorage(nil, err); err != nil {
				return nil, err
			}
			continue
		}
		if page.GetString("parent_id") != pageID || page.GetBool("in_trash") != then[id] ||
			isFullPageDatabase(page) && !databases || page.GetDateTime("created").Time().UnixMilli() > restored.CreatedAt {
			continue
		}
		if !then[id] {
			if wikis, err := pageHistoryPageInWikiThen(app, held.State, held.WikiThen, id, held.At); err != nil {
				return nil, err
			} else if wikis {
				continue
			}
		}
		if _, err := authorizePage(app, actorID, id, permissionWorkspaceRead); isPermissionDenied(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		reason := pageHistoryRestoreHeld
		if _, err := authorizePage(app, actorID, id, permissionWorkspaceWrite); isPermissionDenied(err) {
			if pageHeldForMember(app, actorID, id) == "" {
				reason = pageHistoryRevertNotAllowed
			}
		} else if err != nil {
			return nil, err
		}
		kept = append(kept, pageHistoryRevertKept{BlockID: id, Reason: reason})
	}
	return kept, nil
}

// leavePageHistoryRestoredValues takes out of the values a restore writes to a
// row those the person may not change there and the relations they may not
// write, and answers those that would have changed and that they see.
func leavePageHistoryRestoredValues(
	app core.App, sight *databaseValueSight, holder func() (pageAuthorization, error), rowID string,
	values map[string]graphRowValue, now map[string]pageHistoryRowValue,
) ([]pageHistoryRevertKept, error) {
	asked := maps.Clone(values)
	left, err := leaveUneditableRowValues(sight, rowID, values)
	if err != nil {
		return nil, err
	}
	if pageHistoryRelationsDiffer(values, now) {
		page, err := holder()
		if err != nil {
			return nil, err
		}
		unreachable, err := leavePageHistoryUnreachableRelations(app, sight.readerID, page, values, now)
		if err != nil {
			return nil, err
		}
		left = append(left, unreachable...)
	}
	kept := []pageHistoryRevertKept{}
	for _, propertyID := range left {
		current, has := now[propertyID]
		if pageHistoryRowValueSame(asked[propertyID], current, has) {
			continue
		}
		if shown, err := sight.shows(rowID, propertyID); err != nil {
			return nil, err
		} else if shown {
			kept = append(kept, pageHistoryRevertKept{Field: rowID + "/values." + propertyID, Reason: pageHistoryRevertNotAllowed})
		}
	}
	return kept, nil
}

// pageHistoryRowValuesSeenDiffer is whether a value the person sees in a row
// differs from the one a restore would write.
func pageHistoryRowValuesSeenDiffer(
	sight *databaseValueSight, rowID string, values map[string]graphRowValue, now map[string]pageHistoryRowValue,
) (bool, error) {
	for _, propertyID := range slices.Sorted(maps.Keys(values)) {
		current, has := now[propertyID]
		if pageHistoryRowValueSame(values[propertyID], current, has) {
			continue
		}
		if shown, err := sight.shows(rowID, propertyID); err != nil || shown {
			return shown, err
		}
	}
	return false, nil
}
