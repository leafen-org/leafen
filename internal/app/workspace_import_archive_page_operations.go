package app

import (
	"database/sql"
	"errors"
	"fmt"
)

// applyWorkspaceArchivePageOperations applies one page's part of a chunk of
// an archive's changes, in as many turns as it takes, its after-apply with
// the last. A database page's body coming in is no change to the page: it
// keeps who last changed it and when, as its archive carried them
// (workspace_import_archive_row_stamps.go).
//
// Changes the content graph refuses go in one at a time, each as it was or
// in the nearest shape it takes, and the places that didn't come in as they
// were are returned (workspace_import_archive_left_out.go).
func (r *durableJobRunner) applyWorkspaceArchivePageOperations(
	job storedJob, payload workspaceImportJobPayload, pageID string, items []workspaceImportStagedItem,
) ([]workspaceImportLeftOut, error) {
	operations, err := workspaceImportGraphOperations(workspaceImportFormatNativeArchiveV2, items)
	if err != nil {
		return nil, err
	}
	mutationID := fmt.Sprintf("workspace-archive-import-%s-%d-%s", job.ID, payload.ChunkIndex, pageID)
	explicitStarts := map[string]struct{}{}
	for _, item := range items {
		if item.Start && item.Operation != nil && item.Operation.Block != nil {
			explicitStarts[item.Operation.Block.ID] = struct{}{}
		}
	}
	if err := keepWorkspaceImportArchivePeopleNames(r.app, job.WorkspaceID, operations); err != nil {
		return nil, err
	}
	batches := workspaceImportGraphOperationBatches(operations, workspaceImportMutationTurnItems)
	var left []workspaceImportLeftOut
	buttons := &importedButtonsLeft{pageID: pageID}
	settings := &importedSettings{jobID: job.ID, stepsLeft: buttons.note}
	err = keepWorkspaceImportRowStamps(r.app, pageID, func() error {
		for batchIndex, batch := range batches {
			batchMutationID := mutationID
			if len(batches) > 1 {
				batchMutationID = fmt.Sprintf("%s-%d", mutationID, batchIndex)
			}
			hooks := contentGraphMutationHooks{
				Authorize:             workspaceImportGraphAuthorization(job, pageID),
				AllowTrashedPage:      true,
				ExplicitStartBlockIDs: explicitStarts,
				SuppressNotifications: true,
				FileRestore:           true,
				// The archive has both sides of its two-way relations.
				RelationPairsAsWritten: true,
				ImportedSettings:       settings,
			}
			if batchIndex == len(batches)-1 {
				hooks.AfterApply = workspaceImportArchiveAfterApply(job, pageID, items)
			}
			if _, err := r.ygo.applyImportedContentGraphMutation(r.writes(), job.Owner, pageID, graphMutationInput{
				MutationID: batchMutationID, Operations: batch,
			}, hooks); err != nil {
				if workspaceImportGraphRefusal(err) == "" {
					return workspaceImportFailureAt(err, "archive-apply-graph")
				}
				rest := []graphOperation{}
				for _, later := range batches[batchIndex:] {
					rest = append(rest, later...)
				}
				left, err = r.applyWorkspaceArchiveOperationsApart(job, pageID, mutationID, rest, items, hooks)
				return err
			}
		}
		return nil
	})
	// What stands in a template that didn't come in stays out with it.
	if err != nil && !storageFailure(err) {
		if _, pageErr := r.app.FindRecordById(pagesCollection, pageID); errors.Is(pageErr, sql.ErrNoRows) {
			return []workspaceImportLeftOut{{ID: pageID, What: workspaceExportItemTemplate}}, nil
		}
	}
	if err != nil {
		return left, err
	}
	waiting, err := buttons.named(r.app, operations)
	return append(left, waiting...), err
}
