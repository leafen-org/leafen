package organization

import (
	"encoding/json"
	"maps"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A comment window reads the workspace's next comments after the cursor in ID
// order, along the workspace's index of them, and a block window its next
// blocks page by page (nextOrganizationDiscoveryBlocks); both then leave out
// those not on one of its pages or, unless the trash is asked for, on a page in
// the trash. The trash is read once for each page
// the window's items are on, not for each item nor for the items after the
// window, so a window's work follows what it reads however much the workspace
// holds. A window's count is the
// items it read, kept or not, as the page window's is, so a window of items
// all left out still moves the cursor on.

// organizationDiscoveryBlockPagesPerTurn bounds how many pages one turn reads
// blocks of: each has its document and its history read.
const organizationDiscoveryBlockPagesPerTurn = 20

// organizationDiscoveryDocumentMostBytes is the largest document of a page a
// turn reads the words of; those of a larger one are told as unread.
const organizationDiscoveryDocumentMostBytes = 8 << 20

// nextOrganizationDiscoveryBlocks are the workspace's next blocks after the
// cursor, "page|type|block" of the last one read, and the cursor after them;
// more says whether any may be left. They come page by page, along the page's
// index of them: in the order of their IDs, which are made at random, a window
// had a block of each of as many pages, and every page's document was read
// again for almost each of its blocks.
func nextOrganizationDiscoveryBlocks(app core.App, workspaceID, cursor string, doing organizationDiscoveryNow) (read []organizationDiscoveryBlockCandidate, after string, more bool, err error) {
	page, rest, _ := strings.Cut(cursor, "|")
	blockType, block, _ := strings.Cut(rest, "|")
	for range organizationDiscoveryBlockPagesPerTurn {
		room := leafen.OrganizationDiscoveryItemsPerTurn - len(read)
		if page != "" {
			rows := []organizationDiscoveryBlockCandidate{}
			if err := app.DB().NewQuery(`
				SELECT [[id]],[[page_id]],[[type]],[[content]],[[parent_id]],[[position]],[[created_by]],[[created]],[[updated]]
				FROM {{leafen_blocks}} INDEXED BY [[idx_leafen_blocks_search_projection]]
				WHERE [[page_id]]={:page} AND ([[type]],[[id]])>({:type},{:block}) AND [[workspace_id]]={:workspaceId}
				ORDER BY [[type]],[[id]] LIMIT {:limit}
			`).Bind(dbx.Params{"page": page, "type": blockType, "block": block, "workspaceId": workspaceID, "limit": room}).All(&rows); err != nil {
				return nil, "", false, err
			}
			if read = append(read, rows...); len(rows) == room {
				last := rows[len(rows)-1]
				return read, page + "|" + last.Type + "|" + last.ID, true, nil
			}
		}
		next, found, err := doing.nextPage(app, workspaceID, page, `EXISTS (
			SELECT 1 FROM {{leafen_blocks}} [[held]] INDEXED BY [[idx_leafen_blocks_search_projection]] WHERE [[held]].[[page_id]]=[[page]].[[id]])`,
			dbx.Params{}, false)
		if err != nil {
			return nil, "", false, err
		}
		if !found {
			return read, "", false, nil
		}
		page, blockType, block = next, "", ""
	}
	// The page found last waits for the next window, whole.
	return read, page + "||", true, nil
}

// readOrganizationDiscoveryBlocks reads the workspace's next blocks after the
// cursor and keeps those on its pages out of the trash, or on any of its
// pages when the trash is asked for, each with what it says whatever its type
// (leafen.BlocksWords) and who last changed it (leafen.BlocksAuthors). Its
// count is ItemsPerTurn while blocks may be left, else 0, as the window reads
// them. Last are those asked for, or on a page taken whole, whose words
// couldn't be read, which the file says the number of (organizationDiscoveryUnread).
func readOrganizationDiscoveryBlocks(
	app core.App, payload organizationDiscoveryExportJobPayload, workspace organizationDiscoveryWorkspace, doing organizationDiscoveryNow,
) ([]discoveryItem, int, string, []discoveryItem, error) {
	read, after, more, err := nextOrganizationDiscoveryBlocks(app, workspace.ID, payload.EntityCursor, doing)
	if err != nil {
		return nil, 0, "", nil, err
	}
	onPages := make([]string, 0, len(read))
	for _, row := range read {
		onPages = append(onPages, row.PageID)
	}
	pages, err := organizationDiscoveryPagesOf(app, onPages, payload.Filter.IncludeTrashed)
	if err != nil {
		return nil, 0, "", nil, err
	}
	rows := make([]organizationDiscoveryBlockCandidate, 0, len(read))
	for _, row := range read {
		if pages.holds(row.PageID, workspace.ID) {
			rows = append(rows, row)
		}
	}
	onPage, madeBy := map[string][]leafen.WordedBlock{}, map[string]map[string]string{}
	for _, row := range rows {
		if madeBy[row.PageID] == nil {
			madeBy[row.PageID] = map[string]string{}
		}
		madeBy[row.PageID][row.ID] = row.CreatedBy
		onPage[row.PageID] = append(onPage[row.PageID], leafen.WordedBlock{ID: row.ID, Type: row.Type, Content: row.Content})
	}
	// A page's document is read by itself, and let go before the next one's.
	words, unread, authors := map[string]leafen.BlockSaid{}, map[string]bool{}, map[string]leafen.ItemAuthors{}
	for pageID, blocks := range onPage {
		said, missed, err := leafen.BlocksWords(app, pageID, blocks, organizationDiscoveryDocumentMostBytes)
		if err != nil {
			return nil, 0, "", nil, err
		}
		maps.Copy(words, said)
		people, err := leafen.BlocksAuthors(app, pageID, madeBy[pageID])
		if err != nil {
			return nil, 0, "", nil, err
		}
		maps.Copy(authors, people)
		for _, id := range missed {
			unread[id] = true
		}
	}
	items, missed := make([]discoveryItem, 0, len(rows)), []discoveryItem{}
	for _, row := range rows {
		content := map[string]any{"plainText": words[row.ID].Words, "block": discoveryJSONValue(row.Content), "blockType": row.Type, "position": row.Position}
		if row.ParentID != "" {
			content["parentBlockId"] = row.ParentID
		}
		if links := words[row.ID].Links; len(links) > 0 {
			content[discoveryLinksKey] = links
		}
		if unread[row.ID] {
			content["textUnread"] = true
		}
		item := discoveryItem{
			Type: "block", ID: row.ID, OrganizationID: payload.OrganizationID,
			WorkspaceID: workspace.ID, WorkspaceName: workspace.Name, PageID: row.PageID,
			CustodianUserIDs: discoveryCustodians(row.CreatedBy),
			CreatedAt:        discoveryMillis(row.Created), UpdatedAt: discoveryMillis(row.Updated),
			discoveryAuthors: discoveryAuthorsOf(authors[row.ID], discoveryMillis(authors[row.ID].EditedAt)),
			Content:          content,
		}
		if doing.takes(&item, payload.Filter) {
			items = append(items, item)
		}
		// Of a page taken whole those asked for were counted as it was found.
		if unread[row.ID] && organizationDiscoveryAskedOf(item, payload.Filter) != doing.whole {
			missed = append(missed, item)
		}
	}
	count := 0
	if more {
		count = leafen.OrganizationDiscoveryItemsPerTurn
	}
	return items, count, after, missed, nil
}

// organizationDiscoveryWindowPage is a page a window's items are on: its
// workspace, and whether the trash holds it.
type organizationDiscoveryWindowPage struct {
	ID        string `db:"id"`
	Workspace string `db:"workspace"`
	InTrash   bool   `db:"in_trash"`
}

type organizationDiscoveryWindowPages map[string]organizationDiscoveryWindowPage

// organizationDiscoveryPagesOf reads the pages named, each once: its
// workspace and, unless the trash is asked for, whether it is in the trash by
// the trash's one rule (leafen.PageInTrashPathSQL) — sent there itself, or
// under a page or database item that went there. A page that is gone is
// absent.
func organizationDiscoveryPagesOf(
	app core.App, pageIDs []string, includeTrashed bool,
) (organizationDiscoveryWindowPages, error) {
	pages := organizationDiscoveryWindowPages{}
	if len(pageIDs) == 0 {
		return pages, nil
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	rows := []organizationDiscoveryWindowPage{}
	if err := app.DB().NewQuery(`
		SELECT [[page]].[[id]],[[page]].[[workspace]],
			CASE WHEN {:includeTrashed}=1 THEN 0
				ELSE ` + leafen.PageInTrashPathSQL("[[page]].[[id]]") + ` END AS [[in_trash]]
		FROM {{leafen_pages}} [[page]]
		WHERE [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded), "includeTrashed": includeTrashed}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		pages[row.ID] = row
	}
	return pages, nil
}

// holds says whether a block or comment on the page belongs in the window:
// the page is the workspace's and, unless the trash is asked for, out of it.
func (pages organizationDiscoveryWindowPages) holds(pageID, workspaceID string) bool {
	page, found := pages[pageID]
	return found && page.Workspace == workspaceID && !page.InTrash
}

// holdsComment says whether a comment belongs in the window: a database
// item's comment is kept on the page holding its database, and is in the
// trash with that page or with the item.
func (pages organizationDiscoveryWindowPages) holdsComment(
	row organizationDiscoveryCommentCandidate, workspaceID string,
) bool {
	if !pages.holds(row.PageID, workspaceID) {
		return false
	}
	if row.TargetKind != leafen.CommentTargetDatabaseRow {
		return true
	}
	item, found := pages[row.TargetID]
	return !found || !item.InTrash
}
