package app

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a workspace's trash holds, as its window lists it, for a reader
// without the screen — an agent emptying the trash or bringing something
// back: GET /workspaces/{workspaceId}/trash. Its lines are the trash
// window's (web AuthenticatedTrashView and TrashView), from the same reads
// the window makes — the pages the start-up read gives the reader, of those
// the lines are made from (readTrashListPageRows), the database pages in the trash
// (listDatabaseRowTrash) and the databases there (readDeletedDatabaseWindow)
// — by the window's rule, before its filters and search:
//
//   - a page in the trash, and each page under one there that the reader
//     reads, which went with it (listed beside the page it went with), less a
//     full-page database's page left as a signpost and a page holding
//     nothing (page_trash_holds_nothing.go);
//   - a database page in the trash, a page of a data source in the trash
//     among them; one the page list holds too (a wiki's page) once, as the
//     database page;
//   - a database in the trash, below the page holding it.
//
// They come the latest first, as the window orders them: by when each went
// there — one that went with what holds it at its own last edit — then the
// one higher up first. A line's id is what notion-restore-pages and the
// trash's restore and delete operations take; its lastEditedBy is what the
// window's "last edited by" filter, the reader's own at first, reads. Who may
// read the list reads it as the window: a reader of the workspace, each
// line one they may see (a database one whose page they may edit).
//
// The Notion-compatible tools have no such read (delete and restore only); the
// compatible API finds what is in the trash with its search (filter in_trash,
// notion_search_api.go), the trash's own items alone. This one lists the
// window's lines, beside the trash's other routes (trash/empty,
// trash/legal-holds), in their words.

func registerPageTrashListRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+pageTrashListPath, readPageTrashList)
}

func readPageTrashList(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	after, err := decodeTimeIDCursor(event.Request.URL.Query().Get("cursor"))
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodePagePermanentDeleteInvalid, "Give the nextCursor of the last list, or none to start.")
	}
	lines, kinds, err := readTrashLinesKept(event.Request.Context(), event.App, user.Id, workspaceID)
	items, next := []pageTrashLine{}, ""
	if err == nil {
		items, next, err = trashLinesWindow(event.App, user.Id, lines, after)
	}
	if err == nil {
		err = nameTrashPageLines(event.App, user.Id, workspaceID, items, kinds.pages)
	}
	if err == nil {
		err = nameTrashDatabasePageLines(event.App, user.Id, items, kinds.databasePages)
	}
	switch {
	case isPermissionDenied(err):
		return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
	case err != nil:
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodePagePermanentDeleteUnavailable,
			"Couldn't read the trash.", "page_trash", "list", errorCodePagePermanentDeleteUnavailable, err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, pageTrashListResponse{Items: items, NextCursor: next})
}

// trashListRowsRead is how many database pages one read of the trash's
// lines takes at a time: all of them in one read, as its window is cut from
// every line.
const trashListRowsRead = 1 << 20

// trashLineEntry is a line of the trash with where it stands in the window's
// order: the moment it is placed at and how deep it sits; page says a page's
// line, the one kind whose title the start-up read names, and root the page
// in the trash it went there with, whose edit access says whether its reader
// sees it (trashLinesWindow).
type trashLineEntry struct {
	line   pageTrashLine
	moment int64
	depth  int
	page   bool
	root   string
}

// trashLineKinds are the lines of the trash named after the window is cut:
// the page lines, and the database pages read untitled.
type trashLineKinds struct {
	pages, databasePages map[string]bool
}

// readTrashLines reads a workspace's trash, every line, in its reader's
// window's order, with which of them are named after (trashLineKinds). What
// only the lines an answer shows need is read for those alone, as reading it
// for every line made each window of a long trash take longer the longer the
// trash: whether the reader may bring a page line back (trashLinesWindow),
// the titles of the page lines (nameTrashPageLines) and of the database
// pages (nameTrashDatabasePageLines), and of the pages, only those the lines
// are made from, only as they stand in the trash (readTrashListPageRows).
func readTrashLines(ctx context.Context, app core.App, principalID, workspaceID string) ([]trashLineEntry, trashLineKinds, error) {
	kinds := trashLineKinds{pages: map[string]bool{}, databasePages: map[string]bool{}}
	if _, err := authorizeWorkspaceReader(app, principalID, workspaceID); err != nil {
		return nil, kinds, err
	}
	// The database pages: none for a reader the list doesn't open to (a
	// guest), whose window shows none.
	rows := []databaseRowTrashItem{}
	for cursor := ""; ; {
		window, next, err := listDatabaseRowTrashWindow(ctx, app, principalID, workspaceID, cursor, trashListRowsRead, false)
		if isPermissionDenied(err) {
			rows = nil
			break
		}
		if err != nil {
			return nil, kinds, err
		}
		rows = append(rows, window...)
		if cursor = next; next == "" {
			break
		}
	}
	// The databases, those past their days into their 30 days first, as their list's read does.
	if err := holdExpiredDeletedDatabases(app, time.Now().UTC().UnixMilli()); err != nil {
		return nil, kinds, err
	}
	databases := []deletedDatabase{}
	for cursor := ""; ; {
		window, next, err := readDeletedDatabaseWindow(app, principalID, workspaceID, cursor)
		if err != nil {
			return nil, kinds, err
		}
		databases = append(databases, window...)
		if cursor = next; next == "" {
			break
		}
	}
	// The pages: those in the trash, under them and above them and the
	// database pages and databases (page_trash_list_pages.go).
	holders, held := []string{}, map[string]bool{}
	for _, row := range rows {
		if !held[row.ContainerPageID] {
			holders, held[row.ContainerPageID] = append(holders, row.ContainerPageID), true
		}
	}
	for _, item := range databases {
		if !held[item.PageID] {
			holders, held[item.PageID] = append(holders, item.PageID), true
		}
	}
	stored, err := readTrashListPageRows(ctx, app, principalID, workspaceID, holders)
	if err != nil {
		return nil, kinds, err
	}
	pages, err := trashListPages(app, stored)
	if err != nil {
		return nil, kinds, err
	}
	entries := trashLinesOf(workspaceID, pages, rows, databases)
	for _, entry := range entries {
		if entry.page {
			kinds.pages[entry.line.ID] = true
		}
	}
	// A deleted template is read with its name.
	for _, row := range rows {
		if !row.Template {
			kinds.databasePages[row.RowID] = true
		}
	}
	return entries, kinds, nil
}

// trashListPages are the pages as the trash's rule reads them: where each
// sits (a wiki's page under the page above it in the wiki), whether and when
// it went to the trash, its last edit; their titles as stored.
func trashListPages(app core.App, stored []storedBootstrapPage) ([]pageResponse, error) {
	ids := make([]string, 0, len(stored))
	for _, row := range stored {
		ids = append(ids, row.ID)
	}
	wikiMetadata, err := loadWikiPageMetadataSet(app, ids)
	if err != nil {
		return nil, err
	}
	pages := make([]pageResponse, 0, len(stored))
	for _, row := range stored {
		page := pageResponse{ID: row.ID, WorkspaceID: row.WorkspaceID, Title: row.Title, ParentID: row.ParentID,
			InTrash: row.InTrash, TrashedAt: optionalPageTrashTimestamp(row.TrashedAt), MovedDatabase: row.MovedDatabase,
			HoldsNothing: trashedPageHoldsNothing(app, row.ID, row.HoldsNothing),
			CreatedBy:    row.CreatedBy, LastEditedBy: row.LastEditedBy, UpdatedAt: row.UpdatedAt}
		if metadata, exists := wikiMetadata[row.ID]; exists {
			page = applyWikiMetadataToPageResponse(page, metadata)
		}
		pages = append(pages, page)
	}
	return pages, nil
}

// nameTrashPageLines gives the page lines an answer shows their titles as
// the reader's start-up read names them (appendBootstrapPages), their pages
// read whole for it; pages are the page lines alone, so a database page's
// line, whose id a wiki's page shares, keeps its own title.
func nameTrashPageLines(app core.App, principalID, workspaceID string, lines []pageTrashLine, pages map[string]bool) error {
	ids := []string{}
	for _, line := range lines {
		if pages[line.ID] {
			ids = append(ids, line.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	shown, err := readReaderBootstrapPageRowsAmong(app, bootstrapPageColumnsSQL, principalID, workspaceID, ids)
	if err != nil || len(shown) == 0 {
		return err
	}
	named := bootstrapResponse{}
	if err := appendBootstrapPages(app, principalID, &named, shown); err != nil {
		return err
	}
	titles := make(map[string]string, len(named.Pages))
	for _, page := range named.Pages {
		titles[page.ID] = page.Title
	}
	for index := range lines {
		if !pages[lines[index].ID] {
			continue
		}
		if title, known := titles[lines[index].ID]; known {
			lines[index].Title = title
		}
	}
	return nil
}

// nameTrashDatabasePageLines gives the database page lines an answer shows,
// read untitled (trashLineKinds), their titles. No other line of an answer
// shares such a line's id: a page read as a database page isn't a page line
// too (trashLinesOf), and a database's line is its block's.
func nameTrashDatabasePageLines(app core.App, readerID string, lines []pageTrashLine, untitled map[string]bool) error {
	ids := []string{}
	for _, line := range lines {
		if untitled[line.ID] {
			ids = append(ids, line.ID)
		}
	}
	titles, err := readDatabaseRowTrashTitles(app, ids)
	if err != nil {
		return err
	}
	names := newListedNames()
	for index := range lines {
		if title, named := titles[lines[index].ID]; named {
			lines[index].Title = title
			names.page(lines[index].ID, &lines[index].Title)
		}
	}
	names.asRead(app, readerID)
	return nil
}

// trashLinesOf applies the window's rule to what it reads: the pages the
// reader sees, the database pages and the databases in the workspace's
// trash.
func trashLinesOf(workspaceID string, pages []pageResponse, rows []databaseRowTrashItem, databases []deletedDatabase) []trashLineEntry {
	listedAsRow := make(map[string]bool, len(rows))
	for _, row := range rows {
		listedAsRow[row.RowID] = true
	}
	byID := make(map[string]pageResponse, len(pages))
	for _, page := range pages {
		byID[page.ID] = page
	}
	// What each line sits under, for how deep it is: a database page under
	// its database's page.
	parentOf := make(map[string]string, len(pages)+len(rows))
	for _, page := range pages {
		if !listedAsRow[page.ID] {
			parentOf[page.ID] = page.ParentID
		}
	}
	for _, row := range rows {
		parentOf[row.RowID] = row.ContainerPageID
	}
	depthOf := func(id string) int {
		depth, seen := 0, map[string]bool{}
		for above := parentOf[id]; above != "" && !seen[above]; above = parentOf[above] {
			seen[above] = true
			depth++
		}
		return depth
	}
	// The page in the trash a page went there with: itself or the nearest
	// page above it there (web pageTrashRoot).
	trashRoot := func(id string) (pageResponse, bool) {
		for seen := map[string]bool{}; id != "" && !seen[id]; {
			seen[id] = true
			page, known := byID[id]
			if !known {
				break
			}
			if page.InTrash {
				return page, true
			}
			id = page.ParentID
		}
		return pageResponse{}, false
	}
	entries := []trashLineEntry{}
	for _, page := range pages {
		if page.WorkspaceID != workspaceID || page.MovedDatabase || page.HoldsNothing || listedAsRow[page.ID] {
			continue
		}
		root, trashed := trashRoot(page.ID)
		if !trashed {
			continue
		}
		line := pageTrashLine{ID: page.ID, Kind: pageTrashLinePage, Title: page.Title,
			TrashedAt: trashLineTime(trashLineMillis(optionalText(root.TrashedAt))),
			ParentID:  page.ParentID, LastEditedBy: cmp.Or(page.LastEditedBy, page.CreatedBy)}
		at := optionalText(page.TrashedAt)
		if !page.InTrash {
			line.TrashedWithPageID, at = root.ID, cmp.Or(page.UpdatedAt, optionalText(root.TrashedAt))
		}
		entries = append(entries, trashLineEntry{line: line, moment: trashLineMillis(at), depth: depthOf(page.ID), page: true, root: root.ID})
	}
	for _, row := range rows {
		entries = append(entries, trashLineEntry{line: pageTrashLine{
			ID: row.RowID, Kind: pageTrashLineDatabasePage, Title: row.Title, TrashedAt: row.TrashedAt,
			ParentID: row.ContainerPageID, LastEditedBy: row.TrashedBy,
		}, moment: trashLineMillis(cmp.Or(row.EditedAt, row.TrashedAt)), depth: depthOf(row.RowID)})
	}
	// The pages in the order the window first puts them, the latest first and
	// then by ID; the databases after them, in their list's order.
	slices.SortStableFunc(entries, func(left, right trashLineEntry) int {
		return cmp.Or(cmp.Compare(right.moment, left.moment), strings.Compare(left.line.ID, right.line.ID))
	})
	for _, item := range databases {
		line := pageTrashLine{ID: item.BlockID, Kind: pageTrashLineDatabase, Title: item.Title,
			TrashedAt: trashLineTime(item.DeletedAt), ParentID: item.PageID}
		if root, trashed := trashRoot(item.PageID); item.InTrashedPage && trashed {
			line.TrashedWithPageID = root.ID
		}
		entries = append(entries, trashLineEntry{line: line, moment: cmp.Or(item.EditedAt, item.DeletedAt), depth: depthOf(item.PageID) + 1})
	}
	slices.SortStableFunc(entries, func(left, right trashLineEntry) int {
		return cmp.Or(cmp.Compare(right.moment, left.moment), cmp.Compare(left.depth, right.depth))
	})
	return entries
}

// trashLinesWindow is one answer's lines from the cursor on, and the cursor
// of the next when more follow: after the line the last answer ended with,
// or, when that line has left the trash since, after where it stood. A page
// line its reader may not bring back isn't theirs to see there, nor what went
// with it (page_trash_restore_access.go): that is asked of the lines the
// answer reaches alone, once for each page in the trash they went with.
func trashLinesWindow(app core.App, readerID string, entries []trashLineEntry, after timeIDCursor) ([]pageTrashLine, string, error) {
	start := 0
	if after.ID != "" {
		start = len(entries)
		for index, entry := range entries {
			if entry.line.ID == after.ID {
				start = index + 1
				break
			}
			if entry.moment < after.At {
				start = min(start, index)
			}
		}
	}
	memo, closed := withAccessMemo(app), map[string]string{}
	kept := make([]trashLineEntry, 0, pageTrashListWindow+1)
	for _, entry := range entries[start:] {
		if entry.page {
			shut, asked := closed[entry.root]
			if !asked {
				var err error
				if shut, err = pageRestoreClosedTo(memo, readerID, entry.root); err != nil {
					return nil, "", err
				}
				closed[entry.root] = shut
			}
			// One kept there by where it comes back to alone is listed, as the window lists it, its restore dim.
			if shut == pageRestoreClosedByAccess {
				continue
			}
		}
		if kept = append(kept, entry); len(kept) > pageTrashListWindow {
			break
		}
	}
	next := ""
	if len(kept) > pageTrashListWindow {
		kept = kept[:pageTrashListWindow]
		last := kept[len(kept)-1]
		next = encodeTimeIDCursor(last.moment, last.line.ID)
	}
	lines := make([]pageTrashLine, 0, len(kept))
	for _, entry := range kept {
		lines = append(lines, entry.line)
	}
	return lines, next, nil
}

// trashLineMillis is a stored time in milliseconds, to the nearest one, as
// the window reads it (web trashLineMoment): written with a "T" or, as a
// page's last edit is, a space; 0 when it isn't one.
func trashLineMillis(at string) int64 {
	at = strings.TrimSpace(at)
	if len(at) > 10 && at[10] == ' ' {
		at = at[:10] + "T" + at[11:]
	}
	parsed, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return 0
	}
	return parsed.Round(time.Millisecond).UnixMilli()
}

// trashLineTime writes a line's time as the trash's other lists do; none
// for 0.
func trashLineTime(millis int64) string {
	return databaseRowTrashTime(millis)
}

// optionalText is an optional text's value, "" for none.
func optionalText(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
