package app

import (
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A Leafen archive comes into an empty workspace, as it always has
// (workspace_import_archive_target_pages.go), or to a place in one that has
// pages: under a page, at the top of a teamspace or of the importer's private
// pages. With a place, what the import counts and what it goes over are the
// pages it made itself, never the workspace's: a rule that reads the
// workspace whole, as an empty one's may, would find pages it didn't bring —
// and the one that clears a restore's own history would clear theirs. What of
// an archive is the workspace's rather than a page's, its teamspaces and the
// names its emojis take among the workspace's own, doesn't come to a place.
//
// The pages are made as an empty workspace's are, at the top and seen by no
// one, and go to their place as they are published, in the same write: the
// page they go under may be moved, put in the trash or deleted meanwhile. One
// moved is followed; under one that can no longer hold them, or that isn't
// the importer's to add to any more, they go to the top of the importer's
// private pages, as every import's do (workspaceImportParentLost), and the
// import says so.

// workspaceImportArchivePlace is where an archive goes in a workspace that
// has pages. Neither set is the top of the importer's private pages.
type workspaceImportArchivePlace struct {
	ParentPageID string `json:"parentPageId,omitempty"`
	TeamspaceID  string `json:"teamspaceId,omitempty"`
}

func (place workspaceImportArchivePlace) input() workspaceImportInput {
	return workspaceImportInput{ParentPageID: place.ParentPageID, TeamspaceID: place.TeamspaceID}
}

// authorizeWorkspaceImportArchivePlace says whether the importer may put an
// archive there, as any import's page is asked.
func authorizeWorkspaceImportArchivePlace(app core.App, importerID, workspaceID string, place workspaceImportArchivePlace) error {
	if err := authorizeWorkspaceImportPlace(app, importerID, workspaceID, place.input()); err != nil {
		return err
	}
	return refuseImportToClosedPrivatePages(app, importerID, workspaceID, place.input())
}

// workspaceArchiveTargetHolds says whether the workspace holds as many pages
// as an import into an empty one has made. An import to a place is among
// pages it didn't make.
func workspaceArchiveTargetHolds(app core.App, workspaceID string, payload workspaceImportJobPayload, pagesOnly bool, made int) (bool, error) {
	if payload.ArchivePlace != nil {
		return true, nil
	}
	pages, err := workspaceArchiveTargetPages(app, workspaceID, pagesOnly)
	return pages == made, err
}

// workspaceArchiveTargetReady says whether an import may be staged: its place
// is the importer's to add to, or its workspace is empty and waits for it
// alone.
func workspaceArchiveTargetReady(app core.App, job storedJob, payload workspaceImportJobPayload) (bool, error) {
	if payload.ArchivePlace != nil {
		// Asked again as the pages are published, when it is what counts.
		return true, nil
	}
	empty, err := workspaceArchiveTargetHolds(app, job.WorkspaceID, payload, false, 0)
	if err != nil || !empty {
		return false, err
	}
	var leases int
	err = app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_workspace_archive_import_targets}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[job_id]] = {:jobId}
	`).Bind(dbx.Params{"workspaceId": job.WorkspaceID, "jobId": job.ID}).Row(&leases)
	return leases == 1, err
}

// workspaceArchiveBroughtPages is the pages an import brought after one, in
// their IDs' order, its databases' pages and those under them included, a
// window at a time: an empty workspace's every page but the server's own, or
// the pages made for a place and every page under them.
func workspaceArchiveBroughtPages(app core.App, job storedJob, payload workspaceImportJobPayload, after string, limit int) ([]string, error) {
	window := []string{}
	if payload.ArchivePlace == nil {
		err := app.DB().NewQuery(`SELECT [[page]].[[id]] FROM {{leafen_pages}} AS [[page]]
			WHERE [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[id]] > {:after} AND ` + workspaceArchiveTargetPageSQL("[[page]]") + `
			ORDER BY [[page]].[[id]] LIMIT {:limit}`).Bind(dbx.Params{
			"workspaceId": job.WorkspaceID, "after": after, "limit": limit,
		}).Column(&window)
		return window, err
	}
	params, err := workspaceArchivePlacedTreeParams(app, job)
	if err != nil {
		return nil, err
	}
	params["after"], params["limit"] = after, limit
	err = app.DB().NewQuery(pageTreeSQL + `
		SELECT [[page]].[[id]] FROM [[tree]] CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[tree]].[[id]]
		WHERE [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[id]] > {:after}
		ORDER BY [[page]].[[id]] LIMIT {:limit}`).Bind(params).Column(&window)
	return window, err
}

// workspaceArchivePlacedTreeParams binds pageTreeSQL to the pages an import
// made for a place, which no one else's are under before it publishes them.
func workspaceArchivePlacedTreeParams(app core.App, job storedJob) (dbx.Params, error) {
	made, err := loadWorkspaceArchiveImportPageIDs(app, job.ID, false)
	if err != nil {
		return nil, err
	}
	workspace, err := app.FindRecordById(workspacesCollection, job.WorkspaceID)
	if err != nil {
		return nil, err
	}
	return pageTreeParams(workspace.GetString("owner"), job.WorkspaceID, made, nil)
}

// clearWorkspaceArchiveBroughtHistory takes out what history was written of
// the pages an import brought since it was last cleared
// (workspace_import_archive_history_begins.go).
func clearWorkspaceArchiveBroughtHistory(app core.App, job storedJob, payload workspaceImportJobPayload) error {
	if payload.ArchivePlace == nil {
		_, err := app.DB().NewQuery(workspaceArchiveImportHistoryClearSQL(`[[page_id]] IN (SELECT [[page]].[[id]] FROM {{leafen_pages}} AS [[page]]
			WHERE [[page]].[[workspace]] = {:workspaceId} AND ` + workspaceArchiveTargetPageSQL("[[page]]") + `)`)).
			Bind(dbx.Params{"workspaceId": job.WorkspaceID}).Execute()
		return err
	}
	for after := ""; ; {
		window, err := workspaceArchiveBroughtPages(app, job, payload, after, workspaceArchiveImportHistoryPageWindow)
		if err != nil || len(window) == 0 {
			return err
		}
		if err := clearWorkspaceArchivePagesHistory(app, job.WorkspaceID, window); err != nil {
			return err
		}
		after = window[len(window)-1]
	}
}

// clearWorkspaceArchivePagesHistory takes out what history was written of
// these pages.
func clearWorkspaceArchivePagesHistory(app core.App, workspaceID string, pageIDs []string) error {
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(workspaceArchiveImportHistoryClearSQL(`[[page_id]] IN (SELECT [[value]] FROM json_each({:pages}))`)).
		Bind(dbx.Params{"workspaceId": workspaceID, "pages": string(encoded)}).Execute()
	return err
}

// placeWorkspaceArchiveRoots puts the top pages of an import to a place where
// they go, each at its parent's end and in its body, in the order they were
// in, with every page under them, and says of what couldn't go there.
func placeWorkspaceArchiveRoots(
	app core.App, job storedJob, authorization workspaceAuthorization, payload *workspaceImportJobPayload, roots []string,
) error {
	if payload.ArchivePlace == nil {
		return nil
	}
	asked := *payload.ArchivePlace
	place, parentID, lost := pagePlace{PrivateOwnerID: job.Owner}, "", false
	switch {
	case asked.ParentPageID != "":
		parent, err := authorizeWorkspaceImportParent(app, job.Owner, job.WorkspaceID, asked.ParentPageID)
		if err != nil && !workspaceImportParentLost(err) {
			return err
		}
		if lost = err != nil; !lost {
			place, parentID = pagePlaceOf(parent), parent.Id
		}
	case asked.TeamspaceID != "":
		err := authorizeWorkspaceImportTeamspace(app, job.Owner, job.WorkspaceID, asked.TeamspaceID)
		if err != nil && !isPermissionDenied(err) && !errors.Is(err, errTeamspaceNotFound) {
			return err
		}
		if lost = err != nil; !lost {
			place = pagePlace{TeamspaceID: asked.TeamspaceID}
		}
	}
	if place.PrivateOwnerID == job.Owner && parentID == "" {
		if err := refuseImportPageToClosedPrivatePages(app, job.Owner, job.WorkspaceID); err != nil {
			return err
		}
	}
	// A top page goes at the top, each after the one before it, and a
	// sub-page last.
	before := ""
	for _, pageID := range roots {
		position, err := newPageSiblingPosition(app, job.WorkspaceID, parentID, newPagePlace{After: before})
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_pages}} SET [[parent_id]] = {:parentId}, [[position]] = {:position} WHERE [[id]] = {:pageId}
		`).Bind(dbx.Params{"parentId": parentID, "position": position, "pageId": pageID}).Execute(); err != nil {
			return err
		}
		if err := movePageTreeToPlace(app, "", authorization.OwnerID, job.WorkspaceID, pageID, pagePlace{}, place); err != nil {
			return err
		}
		if parentID != "" {
			if err := placeChildPageBlock(
				app, authorization.OwnerID, job.WorkspaceID, parentID, pageID, job.Owner, pageBodyPlacement{Type: "end"},
			); err != nil {
				return err
			}
		}
		if lost {
			payload.LeftOut.add(workspaceImportLeftOut{PageID: pageID, ID: pageID, What: workspaceExportItemPage,
				Why: "The place it was to go can't take it any more, so it is a private page"})
		}
		before = pageID
	}
	return nil
}

// apartWorkspaceImportArchiveLine readies a line of an archive that goes to a
// place, and says whether it comes at all: a workspace's teamspace doesn't,
// and its pages no longer name one; an emoji keeps its name to itself, as
// those of a page's archive do, so none of the workspace's gives way.
func apartWorkspaceImportArchiveLine(entity workspaceImportArchiveEntity) bool {
	switch entity.Kind {
	case workspaceExportItemTeamspace:
		return false
	case workspaceExportItemPage:
		delete(entity.Value, "teamspaceId")
	case workspaceExportItemCustomEmoji:
		entity.Value["carried"] = true
	}
	return true
}
