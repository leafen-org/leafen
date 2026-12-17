package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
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

// readReaderBootstrapPageRowsAmong reads, of some pages of one workspace,
// those the start-up read gives a reader, as they are stored, the way the
// read of changed pages finds them (bootstrapPageChanges): theirs and their
// teamspaces' pages by the same rule, then those shared with them. columns
// are what is read of each: the start-up read's (bootstrapPageColumnsSQL),
// or fewer for a read that only places the pages.
func readReaderBootstrapPageRowsAmong(app core.App, columns, principalID, workspaceID string, ids []string) ([]storedBootstrapPage, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	seen := []storedBootstrapPage{}
	if err := app.DB().NewQuery(`
		SELECT ` + columns + `
		FROM {{leafen_pages}} [[page]]
		CROSS JOIN {{leafen_workspaces}} [[workspace]]
		LEFT JOIN {{leafen_page_favorites}} [[favorite_state]]
			ON [[favorite_state]].[[page_id]] = [[page]].[[id]]
			AND [[favorite_state]].[[principal_id]] = {:principalId}
		WHERE [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND +[[page]].[[workspace]] = {:workspaceId}
			AND [[workspace]].[[id]] = [[page]].[[workspace]]
			AND [[workspace]].[[deletion_job_id]] = ''
			AND [[page]].[[owner]] = [[workspace]].[[owner]]
			AND +[[page]].[[notion_import_staging]] = FALSE
			AND ` + bootstrapPageSeenSQL("[[page]]", "{:principalId}") + `
			AND ` + pageNotHeldForDeletionSQL("[[page]]", "{:workspaceId}") + `
			AND ` + bootstrapPageCompleteSQL + `
		ORDER BY [[page]].[[created]], [[page]].[[id]]
	`).Bind(dbx.Params{"principalId": principalID, "workspaceId": workspaceID, "ids": string(encoded)}).All(&seen); err != nil {
		return nil, err
	}
	visible, err := withoutHiddenBootstrapPages(app, principalID, seen)
	if err != nil {
		return nil, err
	}
	read := make(map[string]bool, len(seen))
	for _, row := range seen {
		read[row.ID] = true
	}
	others := make([]string, 0, len(ids))
	for _, id := range ids {
		if !read[id] {
			others = append(others, id)
		}
	}
	shared, err := loadSharedPagesAmong(app, columns, principalID, others)
	if err != nil {
		return nil, err
	}
	for _, row := range shared {
		if row.WorkspaceID == workspaceID {
			visible = append(visible, row)
		}
	}
	return visible, nil
}
