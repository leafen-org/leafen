package app

import (
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An export holds each page's body against the page itself. A page's blocks
// come window after window, all of them before the next page's; as its last
// is in, the blocks read are held against those the page has at the moment
// the export reads (workspace_export_moment.go). A page that has more than
// were read lost some to the export, which fails.

// workspaceExportPageBlocks are blocks of one page that came one after
// another in a window.
type workspaceExportPageBlocks struct {
	Kind, PageID string
	Count        int
}

// workspaceExportOpenPage is the page whose blocks the export is reading.
type workspaceExportOpenPage struct {
	Kind   string `json:"kind"`
	PageID string `json:"pageId"`
	Read   int    `json:"read"`
}

// takeWindowPages counts a window's blocks to their pages and settles each
// page whose last is in.
func (taken *workspaceExportTaken) takeWindowPages(
	app core.App, authorization workspaceAuthorization, job storedJob, payload workspaceExportJobPayload,
	chunk workspaceExportInventoryChunk, done bool,
) error {
	if payload.Scope.Kind == workspaceExportScopeBlockSubtree {
		// It takes some of its page's blocks.
		return nil
	}
	// A page whose text is still coming in is read once all of it is there.
	pageIDs := make([]string, 0, len(chunk.Blocks))
	for _, blocks := range chunk.Blocks {
		pageIDs = append(pageIDs, blocks.PageID)
	}
	if err := refuseWhileTextComesIn(app, pageIDs...); err != nil {
		if errors.Is(err, errTextStillComingIn) {
			return newWorkspaceExportFailureWithCause(errorCodeWorkspaceExportSourceChanged, err)
		}
		return err
	}
	for _, blocks := range chunk.Blocks {
		if page := taken.Page; page != nil && page.PageID == blocks.PageID && page.Kind == blocks.Kind {
			page.Read += blocks.Count
			continue
		}
		if err := taken.settlePage(app, authorization, job, payload); err != nil {
			return err
		}
		taken.Page = &workspaceExportOpenPage{Kind: blocks.Kind, PageID: blocks.PageID, Read: blocks.Count}
	}
	if done || !chunk.EndsInBlocks {
		return taken.settlePage(app, authorization, job, payload)
	}
	return nil
}

// settlePage holds the page being read against the blocks read of it.
func (taken *workspaceExportTaken) settlePage(
	app core.App, authorization workspaceAuthorization, job storedJob, payload workspaceExportJobPayload,
) error {
	page := taken.Page
	taken.Page = nil
	if page == nil {
		return nil
	}
	held, err := workspaceExportPageHolds(app, authorization, page)
	if err != nil || held == page.Read {
		return err
	}
	if workspaceExportDatabaseArchive(payload) {
		// Of the page holding a database, its archive takes the database's block.
		root := false
		if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_workspace_export_scope_pages}}
			WHERE [[job_id]] = {:jobId} AND [[page_id]] = {:pageId} AND [[is_root]])`).
			Bind(dbx.Params{"jobId": job.ID, "pageId": page.PageID}).Row(&root); err != nil || root {
			return err
		}
	}
	return newWorkspaceExportFailureWithCause(errorCodeWorkspaceExportArtifactInvalid,
		fmt.Errorf("the export read %d of the %d blocks of page %s", page.Read, held, page.PageID))
}

// workspaceExportPageHolds is how many blocks a page holds.
func workspaceExportPageHolds(app core.App, authorization workspaceAuthorization, page *workspaceExportOpenPage) (int, error) {
	held, owned := 0, ""
	if page.Kind == workspaceExportItemBlock {
		owned = " AND [[owner]] = {:ownerId}"
	}
	// Its page finds them, not its workspace (+), whose every block SQLite else reads.
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_blocks}}
		WHERE [[page_id]] = {:pageId} AND +[[workspace_id]] = {:workspaceId}` + owned).
		Bind(dbx.Params{
			"pageId": page.PageID, "workspaceId": authorization.WorkspaceID, "ownerId": authorization.OwnerID,
		}).Row(&held)
	return held, err
}
