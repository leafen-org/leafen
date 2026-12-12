package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// readerBootstrapPagesWindow is how many pages each read takes.
const readerBootstrapPagesWindow = 500

// readReaderBootstrapPages reads every page the app's start-up read gives a
// reader, in each workspace they're in — their own and their teamspaces'
// pages, then those shared with them — by the same reads GET /bootstrap
// takes a window at a time (bootstrap.go), with which pages are shared with
// them and which of those everyone in the workspace opens. It is for a reader
// without the screen, who takes the whole list at once: an agent's sidebar
// sections (sidebar_section_pages.go).
func readReaderBootstrapPages(ctx context.Context, app core.App, principalID string) (bootstrapResponse, error) {
	response := bootstrapResponse{}
	err := walkReaderBootstrapPages(ctx, app, principalID, func(txApp core.App, rows []storedBootstrapPage, sharedWithReader bool) error {
		if err := appendBootstrapPages(txApp, principalID, &response, rows); err != nil {
			return err
		}
		if sharedWithReader {
			return appendBootstrapSharedPageIDs(txApp, principalID, &response, rows)
		}
		shared, err := sharedPrivatePageIDs(txApp, rows)
		response.SharedPageIDs = append(response.SharedPageIDs, shared...)
		return err
	})
	return response, err
}

// readReaderBootstrapPageRows reads the pages of one workspace the start-up
// read gives a reader, as they are stored: without what the read works out
// for each page the sidebar draws (its title as read, its templates and
// anchors), which a list that orders them all and shows a window of them
// works out for that window alone (the trash's lines, page_trash_list.go).
func readReaderBootstrapPageRows(ctx context.Context, app core.App, principalID, workspaceID string) ([]storedBootstrapPage, error) {
	kept := []storedBootstrapPage{}
	err := walkReaderBootstrapPages(ctx, app, principalID, func(_ core.App, rows []storedBootstrapPage, _ bool) error {
		for _, row := range rows {
			if row.WorkspaceID == workspaceID {
				kept = append(kept, row)
			}
		}
		return nil
	})
	return kept, err
}

// walkReaderBootstrapPages hands visit the pages the start-up read gives a
// reader, window by window in one read snapshot: those they see in their
// workspaces and teamspaces, then those shared with them (sharedWithReader).
func walkReaderBootstrapPages(
	ctx context.Context, app core.App, principalID string,
	visit func(txApp core.App, rows []storedBootstrapPage, sharedWithReader bool) error,
) error {
	cursor := bootstrapCursor{PrincipalID: principalID, WorkspacesDone: true}
	return runReadSnapshot(ctx, app, func(txApp core.App) error {
		for !cursor.PagesDone {
			rows, workspaceCreated, done, err := loadBootstrapPages(txApp, principalID, cursor, readerBootstrapPagesWindow)
			if err != nil {
				return err
			}
			visible, err := withoutHiddenBootstrapPages(txApp, principalID, rows)
			if err != nil {
				return err
			}
			if err := visit(txApp, visible, false); err != nil {
				return err
			}
			cursor.PagesDone = done || len(rows) == 0
			if len(rows) > 0 {
				last := rows[len(rows)-1]
				cursor.PageWorkspaceCreated, cursor.PageWorkspace = workspaceCreated[last.WorkspaceID], last.WorkspaceID
				cursor.PageTeamspace, cursor.PageCreated, cursor.PageID = last.TeamspaceID, last.Created, last.ID
			}
		}
		for !cursor.SharedDone {
			rows, done, err := loadBootstrapSharedPages(txApp, principalID, cursor, readerBootstrapPagesWindow)
			if err != nil {
				return err
			}
			if err := visit(txApp, rows, true); err != nil {
				return err
			}
			cursor.SharedDone = done || len(rows) == 0
			if len(rows) > 0 {
				cursor.SharedCreated, cursor.SharedPageID = rows[len(rows)-1].Created, rows[len(rows)-1].ID
			}
		}
		return nil
	})
}
