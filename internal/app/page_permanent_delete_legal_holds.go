package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A permanent deletion takes a page with every page under it — its
// sub-pages, the database pages of the databases on it and the pages under
// those, at every depth (page_permanent_delete_database_pages.go) — so an
// active legal hold on any of them refuses it before it starts, as one on
// the page does: the page stays where it was, in the trash or its 30 days,
// and the refusal says a legal hold keeps it. Asked only of the page, a hold
// on a page under it refused the deletion's job a step later, after the page
// had left its 30 days behind the job's fence, and the job asked again every
// few seconds with the same answer: the page was gone from the owner's list
// and read as not found (2026-12-02). A hold placed while a deletion is still
// finding or judging its pages ends it the same way (endRefusedPagePermanentDelete).

// pageTreeLegalHoldScan is how many held pages one read names at most: one
// is enough to refuse, and the organization judges those it is given.
const pageTreeLegalHoldScan = 100

// workspaceLegalHoldActive reports whether an active legal hold of the
// workspace's organization may keep its pages, as the organization module
// judges them; without the module a page's own ask refuses every deletion
// while any hold is active.
func workspaceLegalHoldActive(app core.App, workspaceID string) (bool, error) {
	if organizationPolicy.PermanentDeleteHold == nil {
		return false, nil
	}
	return legalHoldActiveOverWorkspace(app, workspaceID)
}

// legalHoldActiveOverWorkspace reports whether the workspace's organization
// has a legal hold active, the organization module there or not, or a page in
// it is kept by another's (legal_hold_moved_pages.go).
func legalHoldActiveOverWorkspace(app core.App, workspaceID string) (bool, error) {
	if !tableKnown(app, organizationLegalHoldsTable) {
		return false, nil
	}
	moved := ""
	if tableKnown(app, legalHoldMovedPagesTable) {
		moved = ` OR ` + legalHoldMovedPageInWorkspaceSQL("{:workspaceId}")
	}
	var active bool
	err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_organization_legal_holds}} AS [[hold]]
			JOIN {{leafen_workspaces}} AS [[workspace]] ON [[workspace]].[[organization]] = [[hold]].[[organization_id]]
			WHERE [[workspace]].[[id]] = {:workspaceId} AND [[hold]].[[status]] = 'active')` + moved).
		Bind(dbx.Params{"workspaceId": workspaceID}).Row(&active)
	return active, err
}

// pageTreeKeptByLegalHold names the pages of the tree a permanent deletion of
// the page takes that an active legal hold keeps, the page itself among them;
// none while no hold may keep any.
func pageTreeKeptByLegalHold(app core.App, workspaceID, pageID string) (legalHoldDeletionTarget, error) {
	target := legalHoldDeletionTarget{WorkspaceID: workspaceID}
	if active, err := workspaceLegalHoldActive(app, workspaceID); err != nil || !active {
		return target, err
	}
	held := []string{}
	// Each step looks the pages up by the page above them and the rows by
	// the page they are on (+ keeps the workspace out), as the deletion's
	// own discovery does, and each page it reaches is then looked up by its
	// ID (CROSS JOIN keeps that order: joined the other way, SQLite read
	// every page on the server in ID order for the ORDER BY, for each walk —
	// for each line of the 30 days' list, 2026-12-03).
	if err := app.DB().NewQuery(`
		` + legalHoldPageTreeSQL("SELECT {:pageId}", "{:workspaceId}") + `
		SELECT [[page]].[[id]] FROM [[held_tree]]
		CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[held_tree]].[[id]]
		WHERE CASE WHEN [[page]].[[id]] = {:pageId} THEN ` + legalHoldRetainsPageSQL("{:pageId}", "{:workspaceId}") + `
			ELSE ` + legalHoldRetainsPageItselfSQL("[[page]].[[id]]", "{:workspaceId}") + ` END
		ORDER BY [[page]].[[id]] LIMIT {:limit}
	`).Bind(dbx.Params{"pageId": pageID, "workspaceId": workspaceID, "limit": pageTreeLegalHoldScan}).Column(&held); err != nil {
		return target, err
	}
	target.PageIDs = held
	return target, nil
}

// endRefusedPagePermanentDelete ends a deletion a legal hold refused before
// any page went — still finding or judging its pages — as an emptying of the
// trash so refused ends (endRefusedPageTrashEmpty): its fences lift, so the
// page is back in the trash where its owner sees it, and nothing is left for
// the deletion runner to ask again every few seconds. One under way keeps
// the refusal per page; another error is passed on as it is.
func endRefusedPagePermanentDelete(app core.App, jobID string, refusal error) error {
	if !errors.Is(refusal, errLegalHoldPreventsPermanentDelete) {
		return refusal
	}
	err := app.RunInTransaction(func(txApp core.App) error {
		job, err := loadPagePermanentDeleteJobByID(txApp, jobID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		var cleaned int
		if err := txApp.DB().NewQuery(`
			SELECT COUNT(*) FROM {{leafen_page_permanent_delete_items}} WHERE [[job_id]] = {:jobId} AND [[cleaned]] = 1
		`).Bind(dbx.Params{"jobId": job.ID}).Row(&cleaned); err != nil {
			return err
		}
		if job.Status != pagePermanentDeleteStatusPending || cleaned > 0 ||
			job.Phase != pagePermanentDeletePhaseDiscovering && job.Phase != pagePermanentDeletePhaseAuthorizing {
			return nil
		}
		for _, statement := range []string{
			`UPDATE {{leafen_pages}} SET [[deletion_job_id]] = ''
				WHERE [[workspace]] = {:workspaceId} AND ` + partialIndexKey(`[[deletion_job_id]]`, `={:jobId}`),
			`DELETE FROM {{leafen_page_permanent_delete_items}} WHERE [[job_id]] = {:jobId}`,
			`DELETE FROM {{leafen_page_permanent_delete_jobs}} WHERE [[id]] = {:jobId}`,
		} {
			if _, err := txApp.DB().NewQuery(statement).Bind(dbx.Params{
				"workspaceId": job.WorkspaceID, "jobId": job.ID,
			}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return errors.Join(refusal, err)
	}
	return refusal
}
