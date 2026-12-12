package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move of a source between pages, or its undoing, changes the sources of
// the databases on both pages as a change made on the page itself does, and a
// full-page database among them goes by the name and icon such a change gives
// it (alignFullPageDatabaseName): left with one source, that source's, the
// name it went by kept on its block; given another, the name it kept of its
// own, none for one made without a name. A page the mover may no longer
// change keeps its title and icon.

// alignMovedDatabasePage returns a page's share of a move as a full-page
// database's page aligns it, and the title its page takes once it is
// applied, nil for none.
func alignMovedDatabasePage(
	app core.App, ownerID, actorID, pageID string, operations []graphOperation,
) ([]graphOperation, *string, error) {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if storageFailure(err) {
		return operations, nil, err
	}
	if err != nil || !isFullPageDatabase(page) {
		return operations, nil, nil
	}
	authorization, err := moverPageAuthorization(app, actorID, pageID)
	if isPermissionDenied(err) {
		return operations, nil, nil
	}
	if err != nil {
		return operations, nil, err
	}
	aligned, err := alignFullPageDatabaseName(
		context.Background(), app, ownerID, authorization, actorID, graphMutationInput{Operations: operations},
	)
	if err != nil {
		return operations, nil, err
	}
	if aligned.PageTitle == nil || *aligned.PageTitle == page.GetString("title") {
		return aligned.Operations, nil, nil
	}
	return aligned.Operations, aligned.PageTitle, nil
}

// titleMovedDatabasePage gives a page the title its share of a move left it
// (alignMovedDatabasePage).
func titleMovedDatabasePage(app core.App, actorID, pageID string, title *string) error {
	if title == nil {
		return nil
	}
	authorization, err := moverPageAuthorization(app, actorID, pageID)
	if isPermissionDenied(err) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = applyContentGraphPageTitle(app, authorization, actorID, graphMutationInput{PageTitle: title})
	return err
}

// moverPageAuthorization is the mover's role on a page the move holds while
// it runs, judged as the page stands without that hold.
func moverPageAuthorization(app core.App, actorID, pageID string) (pageAuthorization, error) {
	scope, err := blockMovePagesAsTheyStand(app, actorID, pageID)
	if err != nil {
		return pageAuthorization{}, err
	}
	return authorizePage(scope, actorID, pageID, permissionWorkspaceWrite)
}
