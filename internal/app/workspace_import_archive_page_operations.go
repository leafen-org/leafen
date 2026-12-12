package app

import "fmt"

// applyWorkspaceArchivePageOperations applies one page's part of a chunk of
// an archive's changes, in as many turns as it takes, its after-apply with
// the last. A database page's body coming in is no change to the page: it
// keeps who last changed it and when, as its archive carried them
// (workspace_import_archive_row_stamps.go).
func (r *durableJobRunner) applyWorkspaceArchivePageOperations(
	job storedJob, payload workspaceImportJobPayload, pageID string, items []workspaceImportStagedItem,
) error {
	operations, err := workspaceImportGraphOperations(workspaceImportFormatNativeArchiveV2, items)
	if err != nil {
		return err
	}
	mutationID := fmt.Sprintf("workspace-archive-import-%s-%d-%s", job.ID, payload.ChunkIndex, pageID)
	explicitStarts := map[string]struct{}{}
	for _, item := range items {
		if item.Start && item.Operation != nil && item.Operation.Block != nil {
			explicitStarts[item.Operation.Block.ID] = struct{}{}
		}
	}
	if err := keepWorkspaceImportArchivePeopleNames(r.app, job.WorkspaceID, operations); err != nil {
		return err
	}
	batches := workspaceImportGraphOperationBatches(operations, workspaceImportMutationTurnItems)
	return keepWorkspaceImportRowStamps(r.app, pageID, func() error {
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
			}
			if batchIndex == len(batches)-1 {
				hooks.AfterApply = workspaceImportArchiveAfterApply(job, pageID, items)
			}
			if _, err := r.ygo.applyStoredContentGraphMutation(job.Owner, pageID, graphMutationInput{
				MutationID: batchMutationID, Operations: batch,
			}, hooks); err != nil {
				return workspaceImportFailureAt(err, "archive-apply-graph")
			}
		}
		return nil
	})
}
