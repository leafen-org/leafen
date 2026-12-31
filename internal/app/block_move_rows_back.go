package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Blocks a move put into a database as its rows go back where they stood as
// one job too (its ⌘Z, the notice's "실행 취소"): a move from the page
// holding the database naming its data source and the rows, with the change
// that makes each what it was where it stood (`arrivalChange`) — its place,
// a line made a page that line again (restorePageConversion), a page made
// around a block gone once the block is out of it. The job takes each row
// out of the database as a page under the page it goes back to
// (convertDatabaseRowToPage), puts each where it stood, brings the blocks out
// of the pages made around them by moves of their own, turns the lines back
// and lets the pages made around blocks go, all before it is answered done;
// the checkbox the to-dos made goes with them for good. Before, the editor
// sent each of those as a request of its own, and left between them a line
// stayed a page or a row stayed in the database.

// maxBlockMoveRowsBackOperations bounds a way back's arrival change: a
// block's place and its line or its page's end.
const maxBlockMoveRowsBackOperations = 2

// blockMoveRowsBackAsked says whether a move takes blocks back out of a
// database's rows: it names the data source, and where each lands.
func blockMoveRowsBackAsked(input blockMoveInput) bool {
	return input.DataSourceID != "" && input.ArrivalChange != ""
}

// admitBlockMoveOrRowsBack admits a move, or one taking rows back.
func admitBlockMoveOrRowsBack(app core.App, actorID, sourcePageID, blockID string, input blockMoveInput) (blockMoveAdmission, error) {
	if !blockMoveRowsBackAsked(input) {
		return admitBlockMove(app, actorID, sourcePageID, blockID, input)
	}
	return admitBlockMoveRowsBack(app, actorID, sourcePageID, blockID, input)
}

// blockMoveRowsBackArrival reads a way back's arrival change: for each row
// it takes, at most its place, and its line again or its page's end.
func blockMoveRowsBackArrival(input blockMoveInput, roots []string) ([]graphOperation, error) {
	operations := []graphOperation{}
	if json.Unmarshal([]byte(input.ArrivalChange), &operations) != nil || len(operations) == 0 ||
		len(operations) > maxBlockMoveRowsBackOperations*len(roots) {
		return nil, blockMoveRefused("%s", blockMoveRowsBackShape)
	}
	taken, placed, made := blockMoveIDSet(roots), map[string]bool{}, map[string]bool{}
	for index, operation := range operations {
		id := ""
		switch {
		case operation.Kind == graphOperationKindMoveBlock && operation.Move != nil:
			id = nativeIDWithDashes(operation.Move.BlockID)
			if placed[id] {
				return nil, blockMoveRefused("%s", blockMoveRowsBackShape)
			}
			placed[id] = true
		case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil && operation.Block.Type != graphBlockTypeChildPage:
			id = nativeIDWithDashes(operation.Block.ID)
			operations[index].Block.RestorePageConversion = true
		case operation.Kind == graphOperationKindDeleteBlock && operation.Deletion != nil:
			id = nativeIDWithDashes(operation.Deletion.BlockID)
		}
		if !taken[id] {
			return nil, blockMoveRefused("%s", blockMoveRowsBackShape)
		}
		if operation.Kind != graphOperationKindMoveBlock {
			if made[id] {
				return nil, blockMoveRefused("%s", blockMoveRowsBackShape)
			}
			made[id] = true
		}
	}
	return operations, nil
}

// admitBlockMoveRowsBack admits a move taking rows of a database on its page
// back to a page as blocks: the rows live in that data source, each one that
// may leave it under that page (blockMoveRowsBackChecked), both pages the
// person's to change as they stand.
func admitBlockMoveRowsBack(app core.App, actorID, sourcePageID, blockID string, input blockMoveInput) (blockMoveAdmission, error) {
	roots := append([]string{blockID}, input.FollowingBlockIDs...)
	if operation, ok := normalizeBlockMoveOperation(input.Operation); !ok || operation != blockMoveOperationMove || input.DepartureChange != "" {
		return blockMoveAdmission{}, blockMoveRefused("%s", firstNonempty(blockMoveOperationProblem(input), "departureChange doesn't go with rows going back to a page as blocks"))
	}
	input.Operation = blockMoveOperationMove
	arrival, err := blockMoveRowsBackArrival(input, roots)
	if err != nil {
		return blockMoveAdmission{}, err
	}
	requestHash := blockMoveRequestHash(sourcePageID, blockID+"\x00rows-back", input)
	result := blockMoveAdmission{}
	err = app.RunInTransaction(func(txApp core.App) error {
		if existing, err := loadStoredJobByRequest(txApp, actorID, input.RequestID); err == nil {
			if existing.Kind != blockMoveJobKind || existing.RequestHash != requestHash {
				return errBlockMoveRequestIDReused
			}
			job, err := loadBlockMoveJobByID(txApp, existing.ID, actorID)
			result = blockMoveAdmission{Job: job, Duplicate: true}
			return err
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		source, destination, err := authorizeBlockMovePages(txApp, actorID, sourcePageID, input.DestinationPageID, permissionWorkspaceWrite, false)
		if err != nil {
			return err
		}
		holder := ""
		if err := txApp.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": input.DataSourceID}).Row(&holder); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if holder != sourcePageID || source.Workspace.WorkspaceID != destination.Workspace.WorkspaceID || isFullPageDatabase(destination.Page) {
			return errBlockMoveConflict
		}
		rows := &blockMoveRows{DataSourceID: input.DataSourceID, CheckedPropertyID: input.CheckedPropertyID, Back: true}
		if rows.Blocks, err = blockMoveRowsBackChecked(txApp, actorID, roots, input); err != nil {
			return err
		}
		payload := map[string]any{"rows": rows, "arrival": arrival}
		if len(roots) > 1 {
			payload["roots"] = roots
		}
		job, err := insertBlockMoveRowsBackJob(txApp, actorID, source.Workspace, sourcePageID, blockID, roots, input, requestHash, payload)
		result = blockMoveAdmission{Job: job, Admitted: true}
		return err
	})
	return result, err
}

// insertBlockMoveRowsBackJob keeps a way back as a move job, its rows its
// items, waiting its turn as moves do (block_move_turns.go).
func insertBlockMoveRowsBackJob(
	app core.App, actorID string, workspace workspaceAuthorization, sourcePageID, blockID string, roots []string,
	input blockMoveInput, requestHash string, payload map[string]any,
) (storedBlockMoveJob, error) {
	payloadJSON, err := jobPayload(app, payload)
	if err != nil {
		return storedBlockMoveJob{}, err
	}
	now := time.Now().UTC().UnixMilli()
	job := storedBlockMoveJob{
		ID: core.GenerateDefaultRandomId(), ActorID: actorID, OwnerID: workspace.OwnerID, WorkspaceID: workspace.WorkspaceID,
		SourcePageID: sourcePageID, DestinationPageID: input.DestinationPageID, RootBlockID: blockID, TargetRootBlockID: blockID,
		Operation: blockMoveOperationMove, RequestHash: requestHash, Status: durableJobStatusQueued,
		Phase: blockMovePhaseDiscovering, Revision: 1, DiscoveredCount: len(roots), CreatedAt: now, UpdatedAt: now,
	}
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_jobs}}
			([[id]],[[owner]],[[workspace_id]],[[request_id]],[[request_hash]],[[kind]],[[page_id]],
			 [[status]],[[error_code]],[[diagnostic_reference]],[[not_before]],[[created]],[[updated]],
			 [[payload_json]],[[cursor]],[[processed_items]],[[total_items]],[[attempt]],[[max_attempts]],
			 [[chunk_count]],[[captured_bytes]])
		VALUES
			({:id},{:owner},{:workspaceId},{:requestId},{:requestHash},{:kind},{:pageId},
			 'queued','','',{:now},{:now},{:now},{:payloadJSON},'',0,1,0,{:maxAttempts},0,0)
	`).Bind(dbx.Params{
		"id": job.ID, "owner": actorID, "workspaceId": workspace.WorkspaceID, "requestId": input.RequestID,
		"requestHash": requestHash, "kind": blockMoveJobKind, "pageId": sourcePageID, "now": now,
		"payloadJSON": string(payloadJSON), "maxAttempts": blockMoveDefaultRetries,
	}).Execute(); err != nil {
		return job, err
	}
	if _, err := app.DB().Insert(blockMoveJobsTable, dbx.Params{
		"job_id": job.ID, "actor_id": actorID, "owner_id": workspace.OwnerID, "workspace_id": workspace.WorkspaceID,
		"source_owner_id": "", "source_workspace_id": "", "source_page_id": sourcePageID,
		"destination_page_id": input.DestinationPageID, "root_block_id": blockID, "target_root_block_id": blockID,
		"operation": job.Operation, "request_hash": requestHash, "phase": job.Phase, "revision": 1,
		"discovered_count": len(roots), "moved_count": 0, "error_code": "", "created_at": now, "updated_at": now, "completed_at": 0,
	}).Execute(); err != nil {
		return job, err
	}
	for _, root := range roots {
		if _, err := app.DB().Insert(blockMoveItemsTable, dbx.Params{
			"job_id": job.ID, "block_id": root, "target_block_id": root, "parent_id": "", "position": "",
			"depth": 0, "created_at": now, "updated_at": now,
		}).Execute(); err != nil {
			return job, err
		}
	}
	return job, nil
}

// landBlockMoveRowsBack takes a way back's rows out of the database and makes
// them what they were where they stood, step by step from the one it got to
// (BackStep), each step's change made once: the rows out as pages, their
// places, the blocks out of the pages made around them, the lines and the
// pages' end, the checkbox. Whether it waits, a block's way out of the page
// made around it still under way.
func (p *pocketBaseYgoPersistence) landBlockMoveRowsBack(ctx context.Context, job storedBlockMoveJob, placement blockMovePlacement) (bool, error) {
	step := func(next int) error {
		return updateNativeCopyPayload(p.app, job.ID, func(value map[string]any) error {
			value["backStep"] = next
			return nil
		})
	}
	if placement.BackStep < 1 {
		if err := p.takeBlockMoveRowsOut(ctx, job, placement); err != nil {
			return false, err
		}
		if err := step(1); err != nil {
			return false, err
		}
	}
	places := []graphOperation{}
	for _, operation := range placement.Arrival {
		if operation.Kind == graphOperationKindMoveBlock {
			places = append(places, operation)
		}
	}
	if placement.BackStep < 2 {
		if err := p.applyBlockMoveRowsBackChange(ctx, job, placement, "place", places); err != nil {
			return false, err
		}
		if err := step(2); err != nil {
			return false, err
		}
	}
	if placement.BackStep < 3 {
		if waits, err := p.bringBlocksOutOfMadePages(ctx, job, placement); err != nil || waits {
			return waits, err
		}
		if err := step(3); err != nil {
			return false, err
		}
	}
	if placement.BackStep < 4 {
		ends := slices.DeleteFunc(slices.Clone(placement.Arrival), func(operation graphOperation) bool {
			return operation.Kind == graphOperationKindMoveBlock
		})
		if err := p.applyBlockMoveRowsBackChange(ctx, job, placement, "lines", ends); err != nil {
			return false, err
		}
		if err := step(4); err != nil {
			return false, err
		}
	}
	return false, p.letMoveCheckboxGo(ctx, job, *placement.Rows)
}

// takeBlockMoveRowsOut takes each row still in the database out of it as a
// page under the page it goes back to, from the one it got to (rowsDone).
func (p *pocketBaseYgoPersistence) takeBlockMoveRowsOut(ctx context.Context, job storedBlockMoveJob, placement blockMovePlacement) error {
	for index := placement.RowsDone; index < len(placement.Rows.Blocks); index++ {
		root := placement.Rows.Blocks[index].BlockID
		page, err := p.app.FindRecordById(pagesCollection, root)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil && page.GetString("data_source_id") == placement.Rows.DataSourceID {
			digest := sha256.Sum256([]byte("block-move-row-back\x00" + job.ID + "\x00" + root))
			if _, err := p.convertDatabaseRowToPage(ctx, databaseRowToPageRequest{
				PrincipalID: job.ActorID, RowID: root, ContainerPageID: job.SourcePageID, ParentID: job.DestinationPageID,
				MutationID:  databaseRowPageActionIdentity("to-page", job.ActorID, root, "block-move:"+job.ID),
				RequestHash: hex.EncodeToString(digest[:]), Lock: pageLockEnforced,
			}); err != nil {
				if storageFailure(err) || ctx.Err() != nil {
					return err
				}
				p.app.Logger().Warn("leafen block move row not taken back", "job", job.ID, "row", root, "error", err)
			}
		}
		// Noted as many at a time as go in together (block_move_rows_together.go): one taken out already is passed by again.
		if done := index + 1; done%blockMoveRowsTogether == 0 || done == len(placement.Rows.Blocks) {
			if err := noteBlockMoveRowsDone(p.app, job.ID, done); err != nil {
				return err
			}
		}
	}
	return nil
}

// applyBlockMoveRowsBackChange makes a way back's change of the page the
// blocks go back to with what of it still stands: each block's own
// (blockMoveArrivalStanding), and a page made around a block let go while it
// is still that page's block there.
func (p *pocketBaseYgoPersistence) applyBlockMoveRowsBackChange(
	ctx context.Context, job storedBlockMoveJob, placement blockMovePlacement, name string, operations []graphOperation,
) error {
	if len(operations) == 0 {
		return nil
	}
	err := p.applyBlockMoveLandingChange(ctx, job, job.DestinationPageID, "rows-back:"+name,
		func(_ core.App, doc *crdt.Doc) ([]graphOperation, error) {
			view, standing := newStructuralMetadataView(doc), []graphOperation{}
			landings, err := blockMoveLandingsOf(doc, operations)
			if err != nil {
				return nil, err
			}
			for _, root := range placement.rootsOf(job) {
				kept, err := blockMoveArrivalStanding(doc, root, landings[root])
				if err != nil {
					return nil, err
				}
				standing = append(standing, slices.DeleteFunc(kept, func(operation graphOperation) bool {
					return operation.Kind == graphOperationKindDeleteBlock
				})...)
			}
			for _, operation := range operations {
				if operation.Kind != graphOperationKindDeleteBlock {
					continue
				}
				id := nativeIDWithDashes(operation.Deletion.BlockID)
				if block, there, err := view.get(id); err != nil || there && isChildPageBlock(id, block) {
					if err != nil {
						return nil, err
					}
					standing = append(standing, graphOperation{Kind: graphOperationKindDeleteBlock, Deletion: &graphBlockDelete{BlockID: id}})
				}
			}
			return standing, nil
		})
	if err != nil && !storageFailure(err) && ctx.Err() == nil {
		p.app.Logger().Warn("leafen block move rows back change not made", "job", job.ID, "step", name, "error", err)
		return nil
	}
	return err
}

// bringBlocksOutOfMadePages moves the blocks in each page made around a block
// — one the way back lets go of — out of it, by a move of their own, to just
// after that page's block, and waits till each has; whether it still waits.
func (p *pocketBaseYgoPersistence) bringBlocksOutOfMadePages(ctx context.Context, job storedBlockMoveJob, placement blockMovePlacement) (bool, error) {
	destination, _, err := loadYgoStructuralDoc(p.app, job.DestinationPageID)
	if err != nil {
		return false, err
	}
	view, waits := newStructuralMetadataView(destination), false
	for _, operation := range placement.Arrival {
		if operation.Kind != graphOperationKindDeleteBlock {
			continue
		}
		made := nativeIDWithDashes(operation.Deletion.BlockID)
		if jobID, begun := placement.Bodies[made]; begun {
			moved, err := loadBlockMoveJobByID(p.app, jobID, "")
			if err == nil && moved.Status == durableJobStatusQueued {
				waits = true
			}
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return false, err
			}
			continue
		}
		entry, there, err := view.get(made)
		if err != nil {
			return false, err
		}
		body, _, err := loadYgoStructuralDoc(p.app, made)
		if err != nil {
			return false, err
		}
		blocks, err := structuralOrder(body, "")
		if err != nil || !there || len(blocks) == 0 {
			if err != nil {
				return false, err
			}
			continue
		}
		var parentID *string
		if entry.ParentID != "" {
			parentID = &entry.ParentID
		}
		places, after := []graphOperation{}, made
		for _, id := range blocks {
			previous := after
			places = append(places, graphOperation{Kind: graphOperationKindMoveBlock, Move: &graphBlockMove{BlockID: id, ParentID: parentID, AfterID: &previous}})
			after = id
		}
		arrival, err := json.Marshal(places)
		if err != nil {
			return false, err
		}
		admission, err := admitBlockMove(p.app, job.ActorID, made, blocks[0], blockMoveInput{
			RequestID: "rows-back-body:" + job.ID + ":" + made, DestinationPageID: job.DestinationPageID,
			Operation: blockMoveOperationMove, FollowingBlockIDs: blocks[1:], ArrivalChange: string(arrival),
		})
		if err != nil {
			if storageFailure(err) || ctx.Err() != nil {
				return false, err
			}
			p.app.Logger().Warn("leafen block move body not taken out", "job", job.ID, "page", made, "error", err)
			continue
		}
		if err := updateNativeCopyPayload(p.app, job.ID, func(value map[string]any) error {
			bodies, _ := value["bodies"].(map[string]any)
			if bodies == nil {
				bodies = map[string]any{}
			}
			bodies[made] = admission.Job.ID
			value["bodies"] = bodies
			return nil
		}); err != nil {
			return false, err
		}
		waits = true
		if runner, ok := p.app.Store().Get(durableJobRunnerStoreKey).(*durableJobRunner); ok {
			runner.notify()
		}
	}
	return waits, nil
}

// letMoveCheckboxGo deletes for good the checkbox the move's to-dos made in
// the database, if they made it and it is still there — not into the
// database's deleted properties; one they found stays.
func (p *pocketBaseYgoPersistence) letMoveCheckboxGo(ctx context.Context, job storedBlockMoveJob, rows blockMoveRows) error {
	if rows.CheckedPropertyID == "" {
		return nil
	}
	var present int
	if err := p.app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_database_properties}} WHERE [[id]]={:id} AND [[data_source_id]]={:source}
	`).Bind(dbx.Params{"id": rows.CheckedPropertyID, "source": rows.DataSourceID}).Row(&present); err != nil || present == 0 {
		return err
	}
	pageID, propertyID := job.SourcePageID, rows.CheckedPropertyID
	// Into the database's deleted properties first, as the property's own deletion goes, then for good.
	if err := p.applyBlockMoveLandingChange(ctx, job, pageID, "checkbox",
		func(txApp core.App, _ *crdt.Doc) ([]graphOperation, error) {
			target, err := loadDatabasePropertyTrashTarget(txApp, pageID, propertyID)
			if err != nil || target.DeletedAt != 0 {
				return nil, ignoreNoRows(err)
			}
			return []graphOperation{{Kind: graphOperationKindDeleteProperty, PropertyDeletion: &graphDatabaseDelete{ID: propertyID}}}, nil
		}); err != nil {
		return blockMoveCheckboxKept(p.app, ctx, job, err)
	}
	// One with nothing in it left with its deletion.
	if err := p.app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_properties}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": propertyID}).Row(&present); err != nil || present == 0 {
		return err
	}
	digest := sha256.Sum256([]byte("block-move-checkbox\x00" + job.ID + "\x00" + propertyID))
	_, err := p.applyContentGraphMutationContext(ctx, job.ActorID, pageID, graphMutationInput{MutationID: "block-move-checkbox:" + job.ID},
		contentGraphMutationHooks{
			Authorize: func(txApp core.App) (pageAuthorization, error) {
				return authorizeDatabasePropertyDeletion(txApp, job.ActorID, pageID, propertyID)
			},
			ResolveRequestHash: func(core.App, pageAuthorization, *crdt.Doc) (string, error) {
				return hex.EncodeToString(digest[:]), nil
			},
			Prepare: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				target, err := databasePropertyDeletionTarget(txApp, pageID, propertyID)
				if err != nil || target.Deleting != 0 {
					return contentGraphMutationPreparation{Deferred: true}, err
				}
				operations, err := withDatabaseViewsOffProperties(txApp, pageID, []string{propertyID}, nil)
				return contentGraphMutationPreparation{Operations: operations}, err
			},
			AfterApply: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) error {
				return deleteDatabasePropertyPermanently(txApp, pageID, propertyID, job.ActorID)
			},
		})
	return blockMoveCheckboxKept(p.app, ctx, job, err)
}

// blockMoveCheckboxKept answers the checkbox's end refused: tried again on a
// storage failure; otherwise the checkbox stays, and the way back is done.
func blockMoveCheckboxKept(app core.App, ctx context.Context, job storedBlockMoveJob, err error) error {
	if err != nil && !storageFailure(err) && ctx.Err() == nil {
		app.Logger().Warn("leafen block move checkbox not let go", "job", job.ID, "error", err)
		return nil
	}
	return err
}
