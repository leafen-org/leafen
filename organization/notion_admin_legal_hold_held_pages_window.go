package organization

import (
	"encoding/json"
	"errors"
	"sort"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A hold's export carries the pages the hold keeps — the pages a permanent
// deletion refuses and the hold's list of pages names — each with every
// block on it, its body, and nothing else: a hold made in Leafen on
// everything or on a workspace keeps every page of the workspace, a
// database's rows among them; one on people or pages keeps those its list
// names (legalHoldKeptPageIDs).

// What an export says of a page and of a block (leafen.ContentCustodianItem).
// A page's inTrash, true or false, is the trash's one rule
// (leafen.PageInTrashPathSQL): a page is in the trash when it went there
// itself or sits under a page or database item that did — a database's row
// on its own or with its database, a sub-page with the page holding it — and
// its page record says so only of a page that went there itself.
var (
	legalHoldExportPageColumns = `[[item]].[[id]] AS [[page_id]], [[item]].[[created_by]], [[item]].[[last_edited_by]],
			json_object(
				'id', [[item]].[[id]], 'title', [[item]].[[title]], 'content', [[item]].[[content]],
				'inTrash', json(CASE WHEN ` + leafen.PageInTrashPathSQL("[[item]].[[id]]") + ` THEN 'true' ELSE 'false' END)
			) AS [[payload]]`
	legalHoldExportBlockColumns = `[[item]].[[page_id]], [[item]].[[created_by]], [[item]].[[last_edited_by]],
			json_object(
				'id', [[item]].[[id]], 'pageId', [[item]].[[page_id]],
				'parentId', [[item]].[[parent_id]], 'position', [[item]].[[position]],
				'type', [[item]].[[type]], 'content', json([[item]].[[content]])
			) AS [[payload]]`
)

// legalHoldPageIDsAfter is the first limit IDs, in ID order, of the pages a
// hold keeps in the workspace after the page ID after.
type legalHoldPageIDsAfter func(after string, limit int) ([]string, error)

// firstUniqueLegalHoldIDs is the first limit of ids in order, each once.
func firstUniqueLegalHoldIDs(ids []string, limit int) []string {
	sort.Strings(ids)
	unique := ids[:0]
	for index, id := range ids {
		if index == 0 || id != ids[index-1] {
			unique = append(unique, id)
		}
	}
	return unique[:min(limit, len(unique))]
}

// legalHoldWholeWorkspacePageIDs is how a window finds every page of the
// workspace, along the workspace's index of them.
func legalHoldWholeWorkspacePageIDs(app core.App, workspaceID string) legalHoldPageIDsAfter {
	return func(after string, limit int) ([]string, error) {
		ids := []string{}
		err := app.DB().NewQuery(`
			SELECT [[id]] FROM {{leafen_pages}}
			WHERE [[workspace]] = {:workspaceId} AND [[id]] > {:after}
			ORDER BY [[id]] LIMIT {:limit}
		`).Bind(dbx.Params{"workspaceId": workspaceID, "after": after, "limit": limit}).Column(&ids)
		return ids, err
	}
}

// legalHoldHeldPage is a page of the workspace a window reads.
type legalHoldHeldPage struct {
	ID    string `db:"id"`
	Owner string `db:"owner"`
}

// listLegalHoldHeldPagesWindow is the next items of a hold's export: the
// pages the hold keeps (pages), in ID order, each page and then its blocks in ID order,
// one more than a window holds when there are more. The cursor is the last
// item written: a page (afterKind "page"), whose blocks come next, or a
// block (afterKind "block", afterID) on the page afterPageID. Each page's
// blocks are read along the index of its body, so a window reads what it
// holds, whatever the workspace holds.
func listLegalHoldHeldPagesWindow(
	app core.App, workspaceID string, pages legalHoldPageIDsAfter, afterKind, afterID, afterPageID string,
) ([]leafen.ContentCustodianItem, bool, error) {
	if workspaceID == "" || pages == nil || (afterKind == "") != (afterPageID == "") {
		return nil, false, leafen.ErrLegalHoldUnavailable
	}
	limit := leafen.ContentCustodianWindowLimit + 1
	items := []leafen.ContentCustodianItem{}
	if afterKind != "" {
		// The rest of the page the last window stopped in.
		held, err := legalHoldHeldPages(app, workspaceID, []string{afterPageID})
		if err != nil || len(held) != 1 {
			return nil, false, errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
		afterBlock := ""
		if afterKind == "block" {
			afterBlock = afterID
		}
		blocks, err := legalHoldHeldPageBlocks(app, workspaceID, held[0], afterBlock, limit)
		if err != nil {
			return nil, false, err
		}
		items = append(items, blocks...)
	}
	for afterPage := afterPageID; len(items) < limit; {
		ids, err := pages(afterPage, limit-len(items))
		if err != nil {
			return nil, false, errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
		if len(ids) == 0 {
			break
		}
		held, err := legalHoldHeldPages(app, workspaceID, ids)
		if err != nil || len(held) != len(ids) {
			return nil, false, errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
		encoded, err := json.Marshal(ids)
		if err != nil {
			return nil, false, errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
		found := []leafen.ContentCustodianItem{}
		if err := app.DB().NewQuery(`
			SELECT 'page' AS [[kind]], [[item]].[[id]], ` + legalHoldExportPageColumns + `
			FROM {{leafen_pages}} [[item]]
			WHERE [[item]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
			ORDER BY [[item]].[[id]]
		`).Bind(dbx.Params{"ids": string(encoded)}).All(&found); err != nil || len(found) != len(held) {
			return nil, false, errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
		for index, page := range found {
			if len(items) >= limit {
				break
			}
			items = append(items, page)
			blocks, err := legalHoldHeldPageBlocks(app, workspaceID, held[index], "", limit-len(items))
			if err != nil {
				return nil, false, err
			}
			items = append(items, blocks...)
		}
		afterPage = ids[len(ids)-1]
	}
	hasMore := len(items) > leafen.ContentCustodianWindowLimit
	if hasMore {
		items = items[:leafen.ContentCustodianWindowLimit]
	}
	return items, hasMore, nil
}

// legalHoldHeldPages is the pages (ids, in ID order) of the workspace, in
// ID order, with the owner their bodies are kept under.
func legalHoldHeldPages(app core.App, workspaceID string, ids []string) ([]legalHoldHeldPage, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	held := []legalHoldHeldPage{}
	err = app.DB().NewQuery(`
		SELECT [[id]], [[owner]] FROM {{leafen_pages}}
		WHERE [[workspace]] = {:workspaceId} AND [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
		ORDER BY [[id]]
	`).Bind(dbx.Params{"workspaceId": workspaceID, "ids": string(encoded)}).All(&held)
	return held, err
}

// legalHoldHeldPageBlocks is the first limit blocks on the page after the
// block after, in ID order.
func legalHoldHeldPageBlocks(
	app core.App, workspaceID string, page legalHoldHeldPage, after string, limit int,
) ([]leafen.ContentCustodianItem, error) {
	if limit <= 0 {
		return nil, nil
	}
	blocks := []leafen.ContentCustodianItem{}
	if err := app.DB().NewQuery(`
		SELECT 'block' AS [[kind]], [[item]].[[id]], ` + legalHoldExportBlockColumns + `
		FROM {{leafen_blocks}} [[item]]
		WHERE [[item]].[[owner]] = {:owner} AND [[item]].[[page_id]] = {:pageId}
			AND [[item]].[[workspace_id]] = {:workspaceId} AND [[item]].[[id]] > {:after}
		ORDER BY [[item]].[[id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"owner": page.Owner, "pageId": page.ID, "workspaceId": workspaceID, "after": after, "limit": limit,
	}).All(&blocks); err != nil {
		return nil, errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	return blocks, nil
}
