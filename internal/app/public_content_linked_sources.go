package app

import (
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A public page's linked database shows its source's views and rows to the
// visitor while the source's own database page is in what the address shows
// them — under the published page or the shared one, or, for a view link, a
// page its maker reads — as a signed-in reader's shows a source they may read
// (authorizeLinkedDatabaseReadScope). A source outside it, or in the trash,
// leaves the view unavailable to them.

// publicLinkedDatabaseReadScope is the linked sources the page's public read
// carries; shown says whether pages are in what the address shows.
func publicLinkedDatabaseReadScope(
	app core.App,
	authorization publicVisibilityAuthorization,
	pageID string,
	shown func(pageIDs []string) bool,
) (linkedDatabaseReadScope, error) {
	candidates, err := loadLinkedDatabaseReadCandidates(
		app, authorization.Workspace.GetString("owner"), authorization.WorkspaceID, pageID,
	)
	if err != nil {
		return linkedDatabaseReadScope{}, err
	}
	scope := linkedDatabaseReadScope{sourceContainerPages: map[string]string{}}
	pageShown := map[string]bool{pageID: true}
	for _, candidate := range candidates {
		if candidate.InTrash {
			continue
		}
		allowed, checked := pageShown[candidate.SourcePageID]
		if !checked {
			allowed = candidate.SourcePageID != "" && shown([]string{candidate.SourcePageID})
			pageShown[candidate.SourcePageID] = allowed
		}
		if allowed {
			scope.sourceContainerPages[candidate.SourceContainerID] = candidate.SourcePageID
		}
	}
	return scope, nil
}

// publicReaderShown says whether pages are in what a public read shows: a
// view link's are those its maker reads in its workspace, the others' those
// the address shows (publicContentPagesShown).
func publicReaderShown(
	app core.App,
	authorization publicVisibilityAuthorization,
	addressShows func(pageIDs []string) bool,
) func(pageIDs []string) bool {
	if authorization.ViewerID == "" {
		return addressShows
	}
	return func(pageIDs []string) bool {
		return !slices.ContainsFunc(pageIDs, func(pageID string) bool {
			authorized, err := authorizePageBody(app, authorization.ViewerID, pageID, permissionWorkspaceRead)
			return err != nil || authorized.Workspace.WorkspaceID != authorization.WorkspaceID
		})
	}
}

// loadPublicContentGraphWindow reads a window of the public page's graph with
// the linked sources its visitor reads.
func loadPublicContentGraphWindow(
	app core.App,
	input publicContentSnapshotRequest,
	viewSecret string,
	authorization publicVisibilityAuthorization,
	pageID, cursor string,
	now time.Time,
) (graphReadResponse, error) {
	shown := publicReaderShown(app, authorization, func(pageIDs []string) bool {
		return publicContentPagesShown(app, input, viewSecret, pageIDs, now)
	})
	linkedScope, err := publicLinkedDatabaseReadScope(app, authorization, pageID, shown)
	if err != nil {
		return graphReadResponse{}, err
	}
	// A database published alone carries its own blocks, sources, views and rows alone (public_database_root.go).
	linkedScope.only = authorization.databasesAlone(pageID)
	return loadContentGraphWindowWithLinkedScope(
		app, authorization.Workspace.GetString("owner"), pageID, linkedScope, cursor, maxPublicContentGraphItems,
	)
}
