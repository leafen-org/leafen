package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A replacement changes its page once: its new text put in, the text it
// replaces taken out and the page let go are one write (writeRoomWhole),
// however long either is. Until then the new text stands in the import's own
// source alone and the page as it was; so whatever stops the replacement
// before — a refusal, a failure, a cancel, the server ending — leaves the
// page untouched, with nothing to put back, and whoever reads the page, or
// takes a copy, an export, a version or a search entry of it, has the one
// text or the other, never some of both.
//
// Written a turn at a time in the page itself, as an import into a new page
// is, a page duplicated meanwhile had some of each text, and one whose
// replacement failed part way had its own text back without its marks, links
// and mentions, its blocks made anew.
//
// It takes out what stood on the page as its hold began (page_replacing_refusal.go),
// but for the sub-pages the new text places itself, and leaves the blocks of
// sub-pages made or moved there since.

// workspaceMarkdownSwapOperations is how many blocks one change of a
// replacement's write puts in or takes out: as many as any change of a page.
const workspaceMarkdownSwapOperations = maxGraphMutationOperations

func (r *durableJobRunner) swapWorkspaceMarkdownReplace(
	ctx context.Context, job storedJob, payload workspaceImportJobPayload,
) error {
	if r.ygo == nil {
		return workspaceImportStateErrorAt("replace-page-owner")
	}
	source, err := loadStoredWorkspaceImportSource(r.app, job.ID)
	if err != nil {
		return refusedUnlessStorage(workspaceImportStateErrorAt("replace-source"), err)
	}
	if err := verifyWorkspaceImportSource(r.app.DataDir(), source); err != nil {
		return err
	}
	return r.ygo.writeRoomWhole(ctx, job.PageID, func(ctx context.Context, ygo *pocketBaseYgoPersistence, txApp core.App) error {
		current, err := loadStoredJob(txApp, job.ID, job.Owner)
		if err != nil || current.Status != durableJobStatusQueued {
			return err
		}
		currentPayload, err := decodeWorkspaceImportPayload(current)
		if err != nil {
			return err
		}
		if !currentPayload.ReplaceExistingPage || currentPayload.Phase != payload.Phase {
			return workspaceImportStateErrorAt("replace-swap-phase")
		}
		if currentPayload.CancelRequested {
			currentPayload.Phase = workspaceImportPhaseCleanup
			return r.updateWorkspaceImportPayload(
				txApp, current, currentPayload, current.Cursor, current.Processed, false,
			)
		}
		_, lease, err := authorizeWorkspaceMarkdownReplace(txApp, current)
		if err != nil {
			return err
		}
		swap := workspaceMarkdownSwap{ctx: ctx, app: txApp, ygo: ygo, job: current, lease: lease, written: map[string]struct{}{}}
		if err := swap.begunBefore(currentPayload.Phase); err != nil {
			return err
		}
		if err := swap.replace(source); err != nil {
			return err
		}
		return swap.finish(r, currentPayload)
	})
}

// workspaceMarkdownSwap is a replacement's one write under way.
type workspaceMarkdownSwap struct {
	ctx   context.Context
	app   core.App
	ygo   *pocketBaseYgoPersistence
	job   storedJob
	lease workspaceMarkdownReplaceLease
	// in says the new text stands on the page already (begunBefore).
	in bool
	// adds says the text is added to the page's end, taking nothing out
	// (workspace_import_append_whole.go), and from which of its pieces on.
	adds bool
	from int
	// written are the blocks the new text puts in the page, by their IDs,
	// its sub-pages' own among them.
	written map[string]struct{}
	// fields are its items that give the page its title, icon or cover or
	// hang its sub-pages on fields.
	fields  []workspaceImportStagedItem
	changes int
	// after is the page's last block as the new text begins to go in, which
	// its first block follows.
	after *string
	// items and operations are those gathered for the next change.
	items      []workspaceImportStagedItem
	operations []graphOperation
}

// begunBefore takes up a replacement an earlier release began, which wrote in
// the page itself a turn at a time and was on its way as the server was
// updated: one whose new text is all in goes on from there, and what one had
// put in so far is taken out to be put in with the rest.
func (swap *workspaceMarkdownSwap) begunBefore(phase string) error {
	switch phase {
	case workspaceImportPhaseReplaceDelete:
		swap.in = true
		return nil
	case workspaceImportPhaseApply:
	default:
		return nil
	}
	blocks, err := swap.standing()
	if err != nil {
		return err
	}
	owned := workspaceMarkdownReplaceBlocks(swap.job.ID)
	for taken := range slices.Chunk(workspaceMarkdownBlocksInward(blocks, func(block workspaceMarkdownStandingBlock) bool {
		return owned.owns(block.ID)
	}), workspaceMarkdownSwapOperations) {
		if err := swap.change(workspaceMarkdownTakesOut(taken), nil); err != nil {
			return err
		}
	}
	return nil
}

// change is one change of the write, of the page's operations.
func (swap *workspaceMarkdownSwap) change(operations []graphOperation, items []workspaceImportStagedItem) error {
	writes, name := workspaceMarkdownReplaceMutationHooks, "workspace-import-replace-swap-"+swap.job.ID
	if swap.adds {
		name = fmt.Sprintf("workspace-import-add-%s-%d", swap.job.ID, swap.from)
		writes = func(job storedJob, operations []graphOperation) (contentGraphMutationHooks, error) {
			return workspaceMarkdownAppendMutationHooks(job, job.PageID, operations)
		}
		if swap.from > 0 {
			anchored, err := workspaceMarkdownAddAnchors(swap.app, swap.job, operations)
			if err != nil {
				return err
			}
			operations = anchored
		}
	}
	hooks, err := writes(swap.job, operations)
	if err != nil {
		return err
	}
	if len(items) > 0 {
		hooks.AfterApply = workspaceImportMarkdownTextApply(swap.job.PageID, items)
	}
	hooks.SuppressNotifications = true
	// Its blocks go in after the page's last, each after the one before,
	// without the places of all of them read again (content_graph_append_projection.go).
	hooks.StructuralAppend = true
	swap.changes++
	_, err = swap.ygo.applyContentGraphMutationContext(swap.ctx, swap.job.Owner, swap.job.PageID, graphMutationInput{
		MutationID: fmt.Sprintf("%s-%d", name, swap.changes),
		Operations: operations,
	}, hooks)
	return err
}

// workspaceMarkdownPart is a stretch of the new text as staged, from its
// offset and chunk on: of at most items blocks and bytes of staged text, but
// for its first chunk, or of all there is where items is 0. Taken, it is
// where the text goes on, how many blocks it put in and whether it was the
// last.
type workspaceMarkdownPart struct {
	offset, bytes int64
	chunk, items  int
	last          bool
}

// replace puts the new text in the page, after what stands there, and takes
// out the text it replaces: in one change where one holds both, so that its
// history has a version of neither alone.
func (swap *workspaceMarkdownSwap) replace(source storedWorkspaceImportSource) error {
	after, err := swap.lastStanding()
	if err != nil {
		return err
	}
	swap.after = after
	if _, err := swap.gather(source, workspaceMarkdownPart{}); err != nil {
		return err
	}
	replaced, err := swap.replaced()
	if err != nil {
		return err
	}
	for taken := range slices.Chunk(replaced, workspaceMarkdownSwapOperations) {
		if len(swap.operations)+len(taken) > workspaceMarkdownSwapOperations {
			if err := swap.flush(); err != nil {
				return err
			}
		}
		swap.operations = append(swap.operations, workspaceMarkdownTakesOut(taken)...)
		if err := swap.flush(); err != nil {
			return err
		}
	}
	return swap.flush()
}

// put puts a part of the text at the page's end.
func (swap *workspaceMarkdownSwap) put(source storedWorkspaceImportSource, part workspaceMarkdownPart) (workspaceMarkdownPart, error) {
	taken, err := swap.gather(source, part)
	if err != nil {
		return taken, err
	}
	return taken, swap.flush()
}

// flush makes the change of what was gathered.
func (swap *workspaceMarkdownSwap) flush() error {
	if len(swap.operations) == 0 {
		return nil
	}
	err := swap.change(swap.operations, swap.items)
	swap.items, swap.operations = swap.items[:0], swap.operations[:0]
	return err
}

// gather reads a part of the text and gathers the operations that put it in,
// a change made each time they are as many as one holds.
func (swap *workspaceMarkdownSwap) gather(source storedWorkspaceImportSource, part workspaceMarkdownPart) (workspaceMarkdownPart, error) {
	taken := workspaceMarkdownPart{offset: part.offset, chunk: part.chunk}
	for !taken.last {
		chunk, next, err := loadWorkspaceImportStagedChunk(swap.app.DataDir(), source, taken.offset, taken.chunk)
		if err != nil {
			return taken, err
		}
		if part.items > 0 && taken.items > 0 && (taken.items+len(chunk.Items) > part.items || next-part.offset > part.bytes) {
			return taken, nil
		}
		put, err := workspaceImportGraphOperations(workspaceImportFormatMarkdown, chunk.Items)
		if err != nil {
			return taken, err
		}
		for _, operation := range put {
			// The first goes after the page's last block, unless it is that one.
			// Text added finds its place itself (workspaceMarkdownAppendMutationHooks).
			if block := operation.Block; !swap.adds && block != nil && block.ParentID == nil && block.AfterID == nil {
				if swap.after != nil && *swap.after != block.ID {
					block.AfterID = swap.after
				}
				swap.after = nil
			}
		}
		if len(swap.operations)+len(put) > workspaceMarkdownSwapOperations {
			if err := swap.flush(); err != nil {
				return taken, err
			}
		}
		for _, item := range chunk.Items {
			if item.ID != "" {
				swap.written[item.ID] = struct{}{}
			}
			if workspaceImportItemsHangPages([]workspaceImportStagedItem{item}) {
				swap.fields = append(swap.fields, item)
			}
		}
		if !swap.in {
			swap.items, swap.operations = append(swap.items, chunk.Items...), append(swap.operations, put...)
		}
		taken.offset, taken.last = next, chunk.Last
		taken.chunk, taken.items = taken.chunk+1, taken.items+len(chunk.Items)
	}
	return taken, nil
}

// workspaceMarkdownStandingBlock is a block on the page.
type workspaceMarkdownStandingBlock struct {
	ID       string `db:"id"`
	ParentID string `db:"parent_id"`
	Type     string `db:"type"`
	Created  int64  `db:"created"`
}

// standing are the page's blocks as they stand, in their order.
func (swap *workspaceMarkdownSwap) standing() ([]workspaceMarkdownStandingBlock, error) {
	blocks := []workspaceMarkdownStandingBlock{}
	err := swap.app.DB().NewQuery(`
		SELECT [[id]], [[parent_id]], [[type]], [[created]] FROM {{leafen_blocks}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId}
		ORDER BY [[parent_id]], [[position]], [[id]]
	`).Bind(dbx.Params{"owner": swap.lease.Owner, "pageId": swap.job.PageID}).All(&blocks)
	return blocks, err
}

// lastStanding is the page's last block, which the new text goes after; nil
// for none.
func (swap *workspaceMarkdownSwap) lastStanding() (*string, error) {
	last := []string{}
	err := swap.app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_blocks}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[parent_id]] = ''
		ORDER BY [[position]] DESC, [[id]] DESC LIMIT 1
	`).Bind(dbx.Params{"owner": swap.lease.Owner, "pageId": swap.job.PageID}).Column(&last)
	if err != nil || len(last) == 0 {
		return nil, err
	}
	return &last[0], nil
}

// workspaceMarkdownBlocksInward are the blocks taken says, the last first and
// each after those inside it, so that taking one out takes out none with it.
func workspaceMarkdownBlocksInward(
	blocks []workspaceMarkdownStandingBlock, taken func(workspaceMarkdownStandingBlock) bool,
) []string {
	standing, inside := make(map[string]struct{}, len(blocks)), map[string][]workspaceMarkdownStandingBlock{}
	for _, block := range blocks {
		standing[block.ID] = struct{}{}
	}
	for _, block := range blocks {
		parentID := block.ParentID
		if _, found := standing[parentID]; !found {
			parentID = ""
		}
		inside[parentID] = append(inside[parentID], block)
	}
	// Outward and in order first, then the other way round.
	outward := make([]string, 0, len(blocks))
	open := slices.Clone(inside[""])
	slices.Reverse(open)
	for len(open) > 0 {
		block := open[len(open)-1]
		open = open[:len(open)-1]
		if taken(block) {
			outward = append(outward, block.ID)
		}
		for _, child := range slices.Backward(inside[block.ID]) {
			open = append(open, child)
		}
	}
	slices.Reverse(outward)
	return outward
}

// replaced are the blocks of the text the new one replaces.
func (swap *workspaceMarkdownSwap) replaced() ([]string, error) {
	blocks, err := swap.standing()
	if err != nil {
		return nil, err
	}
	return workspaceMarkdownBlocksInward(blocks, func(block workspaceMarkdownStandingBlock) bool {
		if _, written := swap.written[block.ID]; written {
			return false
		}
		return block.Type != graphBlockTypeChildPage || block.Created < swap.lease.Created
	}), nil
}

// workspaceMarkdownTakesOut are the operations that take these blocks out.
func workspaceMarkdownTakesOut(ids []string) []graphOperation {
	operations := make([]graphOperation, 0, len(ids))
	for _, id := range ids {
		operations = append(operations, graphOperation{
			Kind: graphOperationKindDeleteBlock, Deletion: &graphBlockDelete{BlockID: id},
		})
	}
	return operations
}

// finish lets the page go, where it was held, gives it what the new text's
// fields say of it, which a held page wouldn't take, and says the import made.
func (swap *workspaceMarkdownSwap) finish(r *durableJobRunner, payload workspaceImportJobPayload) error {
	if _, err := swap.app.DB().NewQuery(`
		DELETE FROM {{leafen_workspace_import_replace_snapshots}} WHERE [[job_id]] = {:jobId};
		DELETE FROM {{leafen_workspace_import_replace_leases}} WHERE [[job_id]] = {:jobId};
	`).Bind(dbx.Params{"jobId": swap.job.ID}).Execute(); err != nil {
		return err
	}
	if err := hangWorkspaceImportSubPages(swap.app, swap.job.Owner, swap.job.PageID, swap.fields); err != nil {
		return err
	}
	payload.Phase, payload.SourceVerified, payload.ReadyToPublish = workspaceImportPhasePublishCleanup, true, true
	payload.TerminalErrorCode, payload.TerminalErrorDetail = "", ""
	payload.AddsSince = 0
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	now := r.clock.now().UnixMilli()
	_, err = swap.app.DB().NewQuery(`
		UPDATE {{leafen_jobs}}
		SET [[payload_json]] = {:payload}, [[error_code]] = '', [[diagnostic_reference]] = '',
			[[processed_items]] = [[total_items]], [[chunk_count]] = [[chunk_count]] + 1,
			[[not_before]] = {:notBefore}, [[updated]] = {:updated}
		WHERE [[id]] = {:id} AND [[owner]] = {:owner} AND [[status]] = 'queued'
	`).Bind(dbx.Params{
		"id": swap.job.ID, "owner": swap.job.Owner, "payload": string(encoded),
		"notBefore": now + workspaceImportTurnDelay.Milliseconds(), "updated": now,
	}).Execute()
	return err
}
