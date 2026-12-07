package app

import (
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The pages an import's answers name — its roots, which "완료됨" and the
// window its end shows in open ("열기", "가져오기로 이동하기"), and each row's
// page in its list — follow the rule every link to a page follows: one in
// the trash still opens, there, under the band that says so and offers to
// restore it; one deleted for good is out of everyone's sight
// (page_deletion_hold.go), so nothing offers to open it. Before, only
// "완료됨" left a root deleted for good out; the end window of an import
// whose page went for good while it ran opened a page no one can find.

// workspaceImportPagesInSight says which of the pages are still there to
// open, in the trash or not.
func workspaceImportPagesInSight(app core.App, workspaceID string, ids []string) (map[string]bool, error) {
	inSight := map[string]bool{}
	if len(ids) == 0 {
		return inSight, nil
	}
	params := dbx.Params{"workspaceId": workspaceID}
	names := make([]string, 0, len(ids))
	for index, id := range ids {
		name := "page" + strconv.Itoa(index)
		params[name] = id
		names = append(names, "{:"+name+"}")
	}
	found := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[candidate]].[[id]] FROM {{leafen_pages}} AS [[candidate]]
		WHERE [[candidate]].[[workspace]] = {:workspaceId} AND [[candidate]].[[id]] IN (` + strings.Join(names, ", ") + `)
			AND ` + pageOutsideDeletionFenceSQL("[[candidate]].[[id]]", "{:workspaceId}"),
	).Bind(params).Column(&found); err != nil {
		return nil, err
	}
	for _, id := range found {
		inSight[id] = true
	}
	return inSight, nil
}

// workspaceImportRootsInSight is an import's roots without the ones deleted
// for good, and its first root if that one is still there.
func workspaceImportRootsInSight(app core.App, workspaceID string, roots []string, primary *string) ([]string, *string, error) {
	asked := roots
	if primary != nil {
		asked = append([]string{*primary}, roots...)
	}
	inSight, err := workspaceImportPagesInSight(app, workspaceID, asked)
	if err != nil {
		return nil, nil, err
	}
	kept := make([]string, 0, len(roots))
	for _, id := range roots {
		if inSight[id] {
			kept = append(kept, id)
		}
	}
	if primary != nil && !inSight[*primary] {
		primary = nil
	}
	return kept, primary, nil
}

// dropWorkspaceImportItemPagesOutOfSight leaves out of a batch's rows the
// pages deleted for good: such a row says it came in, with nothing to open.
func dropWorkspaceImportItemPagesOutOfSight(app core.App, workspaceID string, items []workspaceImportBatchItem) error {
	ids := []string{}
	for _, item := range items {
		if item.PageID != "" {
			ids = append(ids, item.PageID)
		}
	}
	inSight, err := workspaceImportPagesInSight(app, workspaceID, ids)
	if err != nil {
		return err
	}
	for index := range items {
		if !inSight[items[index].PageID] {
			items[index].PageID = ""
		}
	}
	return nil
}
