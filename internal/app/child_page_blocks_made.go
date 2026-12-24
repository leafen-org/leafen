package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// placeMadeChildPageBlocks puts the blocks of pages one call made under a
// page at the end of its body, in the order they were made, as one change of
// that body. Each page's block put there by itself (placeMadeChildPageBlock)
// had the body read, changed, and kept with a version of its own as many
// times as pages were made — a third of what making a hundred of them took,
// and more the more sub-pages the page had already — while the one write
// connection was held.
func placeMadeChildPageBlocks(app core.App, ownerID, workspaceID, parentPageID, actorID string, pageIDs []string) error {
	if parentPageID == "" || len(pageIDs) == 0 {
		return nil
	}
	batch, err := loadStructuralMutationBatch(app, parentPageID, map[string]*structuralMutationBatch{})
	if err != nil {
		return err
	}
	spot, err := endOfChildPageContainer(batch.doc, "")
	if err != nil {
		return err
	}
	after, starts := spot.After, map[string]struct{}{}
	operations := make([]graphOperation, 0, len(pageIDs))
	for _, pageID := range pageIDs {
		if after == nil {
			starts[pageID] = struct{}{}
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: &graphBlock{
			ID: pageID, AfterID: after, Type: graphBlockTypeChildPage, Content: childPageBlockContent(pageID),
		}})
		after = &pageID
	}
	history, err := changeServerBlocks(app, batch, ownerID, workspaceID, parentPageID, actorID, operations, starts)
	if err != nil {
		return err
	}
	if err := saveServerStructuralBatch(
		app, ownerID, parentPageID, actorID, "child-page-block:"+pageIDs[0], batch, history,
	); err != nil {
		return err
	}
	return notePageContentEdited(context.Background(), app, parentPageID, actorID)
}
