package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Reverting changes from a page's history: from a version, that version's
// changes, or with connection every change the version's connection made to the
// page from it on, up to through when it names a time. What others changed afterwards
// stays, and the revert names what it kept: a change of the person's own, as the screen's.

const pageHistoryRevertPageBlock = "page"

var (
	errPageHistoryRevertInvalid   = errors.New(errorCodePageHistoryInvalid)
	errPageHistoryRevertNotUndone = errors.New("page history revert can't be undone")
	errPageHistoryRevertNoBlocks  = errors.New("page history revert changes no blocks")
)

// pageHistoryChangeProblem is why a page can't be brought back to a version,
// or have one's changes taken back, as asked.
func pageHistoryChangeProblem(requestID, databaseID string, baseRevision int) string {
	return firstNonempty(newIDProblem("requestId", requestID, 255), identifierFieldProblem("databaseId", databaseID, 255, false),
		expectedRevisionProblem("baseRevision", baseRevision, 1, "the page's revision as its history reads it"), queryPathProblem)
}

func revertPageHistoryVersionRoute(event *core.RequestEvent, ygo *pocketBaseYgoPersistence) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	versionID := strings.TrimSpace(event.Request.PathValue("versionId"))
	input := pageHistoryRevertRequest{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodePageHistoryInvalid, refusalMessage("Check the revert request.", bodyRefusalReason("revert", err)))
	}
	input.RequestID, input.Undoes = strings.TrimSpace(input.RequestID), strings.TrimSpace(input.Undoes)
	if input.DryRun {
		// It counts at the page as it is now, and says which that is.
		input.BaseRevision = max(input.BaseRevision, 1)
	}
	itemsProblem := pageHistoryRevertItemsProblem(input.Items)
	if pageID == "" || versionID == "" || input.RequestID == "" ||
		len([]rune(input.RequestID)) > 255 || input.BaseRevision < 1 || itemsProblem != "" {
		return apiError(event, http.StatusBadRequest, errorCodePageHistoryInvalid, refusalMessage("Check the revert request.",
			firstNonempty(itemsProblem, pageHistoryChangeProblem(input.RequestID, "", input.BaseRevision))))
	}
	storeRoomTypingBeforeRevert(event, pageID)
	revert := revertPageHistoryVersion
	if input.DryRun {
		revert = previewPageHistoryRevert
	}
	response, err := revert(event.Request.Context(), event.App, ygo, user.Id, pageID, versionID, input)
	var requestError *graphRequestError
	switch {
	case errors.As(err, &requestError) || isDLPPolicyDecisionError(err) || errors.Is(err, context.Canceled):
		return writeGraphError(event, err, "page-history-revert", errorCodePageHistoryFailed, "Couldn't revert the changes.")
	case errors.Is(err, errPageHistoryRevertInvalid):
		return apiError(event, http.StatusBadRequest, errorCodePageHistoryInvalid, "This version wasn't made through a connection.")
	case errors.Is(err, errAppRunTakenBack):
		return apiError(event, http.StatusConflict, errorCodeAppRunTakenBack, "This was undone already.")
	case errors.Is(err, errPageHistoryRevertNotUndone):
		return apiError(event, http.StatusBadRequest, errorCodePageHistoryInvalid, "undoes names no revert of this version you made that can be undone.")
	case errors.Is(err, errPageHistoryRevertTooFar):
		return apiError(event, http.StatusConflict, errorCodePageHistoryRevertTooFar,
			"These changes are too far back to revert one by one. Restore a version instead.")
	}
	// The page's title as its reverter reads it (page_name_mentions.go).
	pageResponseAsRead(event.App, user.Id, &response.Page)
	return writePageHistoryResult(event, response, err, "revert")
}

func revertPageHistoryVersion(
	ctx context.Context, app core.App, ygo *pocketBaseYgoPersistence,
	actorID, pageID, versionID string, input pageHistoryRevertRequest,
) (pageHistoryRevertResponse, error) {
	response := pageHistoryRevertResponse{Kept: []pageHistoryRevertKept{}, Counts: pageHistoryRevertCounts{RowNames: []string{}}}
	undone, err := loadPageHistoryRevertUndone(app, actorID, pageID, versionID, input)
	if err != nil {
		return response, err
	}
	requestHash := pageHistoryRevertRequestHash(pageID, versionID, input, undone)
	// A repeated request answers as the first did, and goes on with one its
	// page's change left unfinished (page_history_revert_finish.go).
	if existing, err := loadPageHistoryRestoreReceipt(app, actorID, input.RequestID); err == nil {
		if existing.PageID == pageID && existing.RestoredVersionID == versionID &&
			existing.RequestHash == pageHistoryRevertUnfinished(requestHash) {
			return ygo.resumePageHistoryRevert(ctx, actorID, pageID, versionID, input, requestHash)
		}
		if existing.PageID != pageID || existing.RequestHash != requestHash || existing.RestoredVersionID != versionID {
			return response, errPageHistoryRequestReused
		}
		authorization, err := authorizePageHistoryRestore(app, actorID, pageID)
		if err != nil {
			return response, err
		}
		if response.Page, err = pageRecordResponseWithWiki(app, authorization.Page); err != nil {
			return response, err
		}
		response.Receipt = pageHistoryReceiptAt(input.RequestID, versionID, existing.Revision, true)
		return response, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return response, err
	}

	// Only the version that made the page, with nothing after it: the page
	// itself stays, and nothing else of it is there to revert.
	if undone == nil {
		if made, err := revertOnlyPageMaking(app, actorID, pageID, versionID, input, requestHash, &response); made || err != nil {
			return response, err
		}
	}

	// What an app's run did is taken back once (app_run_undos.go).
	release, err := revertingAppRuns(app, pageID, versionID, input)
	defer release()
	if err != nil {
		return response, err
	}

	var plan pageHistoryRevertPlan
	makePlan := func(txApp core.App) error {
		target, err := loadPageHistoryRevertTarget(txApp, pageID, versionID, input)
		if err != nil {
			return err
		}
		if frontier, err := pageHistorySnapshotFrontier(txApp, pageID); err != nil {
			return err
		} else if frontier != input.BaseRevision {
			return errPageHistoryRevisionChanged
		}
		plan, err = planPageHistoryRevertAt(txApp, pageID, target, input, undone)
		return err
	}
	finish := func(txApp core.App, authorization pageAuthorization) error {
		if err := revertPageHistoryFields(txApp, authorization, actorID, &plan); err != nil {
			return err
		}
		revision, err := pageHistorySnapshotFrontier(txApp, pageID)
		if err != nil {
			return err
		}
		// Unfinished until the steps after it are done.
		if err := storePageHistoryRevertReceipt(txApp, actorID, authorization.Workspace.WorkspaceID, pageID, versionID,
			input.RequestID, pageHistoryRevertUnfinished(requestHash), revision); err != nil {
			return err
		}
		page, err := txApp.FindRecordById(pagesCollection, pageID)
		if err != nil {
			return err
		}
		response.Page, err = pageRecordResponseWithWiki(txApp, page)
		return err
	}

	explicitStarts := map[string]struct{}{}
	// Blocks it brings back keep their making (page_history_restore_returning_blocks.go).
	returning := map[string]pageBlockMaker{}
	_, err = ygo.applyStoredContentGraphMutationContext(ctx, actorID, pageID, graphMutationInput{
		MutationID: "page-history-revert:" + pageHistoryRevertRequestDigest(requestHash)[:32],
	}, contentGraphMutationHooks{
		PrepareInput: func(txApp core.App, authorization pageAuthorization, _ *crdt.Doc, change graphMutationInput) (graphMutationInput, error) {
			if err := makePlan(txApp); err != nil {
				return change, err
			}
			operations, texts, starts := pageHistoryRevertOperations(&plan)
			if len(operations) == 0 {
				return change, errPageHistoryRevertNoBlocks
			}
			var err error
			if returning, err = pageHistoryRevertReturningMakers(txApp, authorization.Workspace.WorkspaceID, pageID, operations); err != nil {
				return change, err
			}
			for id := range starts {
				explicitStarts[id] = struct{}{}
			}
			change.Operations, change.TextUpdates = operations, texts
			return change, nil
		},
		ExplicitStartBlockIDs: explicitStarts,
		ReplaceExistingText:   true,
		EnforcePageLock:       true,
		AfterApply:            keepingPageHistoryReturningMakers(pageID, &returning, settlingReturnedBlockTrash(actorID, finish)),
	})
	if errors.Is(err, errPageHistoryRevertNoBlocks) {
		err = app.RunInTransaction(func(txApp core.App) error {
			authorization, err := authorizePageHistoryRestore(txApp, actorID, pageID)
			if err != nil {
				return err
			}
			if locked, err := pageLockedFor(txApp, authorization.Page, actorID); err != nil {
				return err
			} else if locked {
				return errPageHistoryPageLocked
			}
			if err := makePlan(txApp); err != nil {
				return err
			}
			// Blocks it would change are kept, as the change carrying them found.
			pageHistoryRevertOperations(&plan)
			return finish(txApp, authorization)
		})
	}
	if err != nil {
		return pageHistoryRevertResponse{}, err
	}
	// Its databases' rows and a database page's own values, then its receipt.
	return ygo.finishPageHistoryRevert(ctx, actorID, pageID, versionID, input.RequestID, requestHash, &plan, response)
}

func revertOnlyPageMaking(
	app core.App, actorID, pageID, versionID string, input pageHistoryRevertRequest, requestHash string,
	response *pageHistoryRevertResponse,
) (bool, error) {
	target, err := loadPageHistoryVersion(app, pageID, versionID)
	if err != nil || (input.Connection && target.ConnectionID == "") {
		// The revert itself answers a version that isn't there or wasn't a
		// connection's; one the database failed to read goes up as such.
		return false, refusedUnlessStorage(nil, err)
	}
	start, err := pageHistoryStartCursor(app, pageID)
	if err != nil {
		return false, err
	}
	frontier, err := pageHistorySnapshotFrontier(app, pageID)
	if err != nil {
		return false, err
	}
	if target.VersionCursor > start || frontier > start {
		return false, nil
	}
	if frontier != input.BaseRevision {
		return true, errPageHistoryRevisionChanged
	}
	authorization, err := authorizePageHistoryRestore(app, actorID, pageID)
	if err != nil {
		return true, err
	}
	if response.Page, err = pageRecordResponseWithWiki(app, authorization.Page); err != nil {
		return true, err
	}
	if err := storePageHistoryRevertReceipt(app, actorID, authorization.Workspace.WorkspaceID, pageID, versionID,
		input.RequestID, requestHash, frontier); err != nil {
		return true, err
	}
	response.Kept = append(response.Kept, pageHistoryRevertKept{BlockID: pageID, Reason: pageHistoryRevertPageBlock})
	response.Receipt = pageHistoryReceiptAt(input.RequestID, versionID, frontier, false)
	return true, nil
}

// pageHistoryRevertOperations turns a plan into the content change that
// carries it out: the blocks it removes, then the ones it brings back,
// moves or changes, parents before their children, each after the block
// it followed. It leaves out, as kept, a block that would take away a block
// someone else added, and pages and databases, which come and go with their
// own pages.
func pageHistoryRevertOperations(plan *pageHistoryRevertPlan) ([]graphOperation, []graphTextUpdate, map[string]struct{}) {
	current := plan.Current
	keep := func(id, reason string) {
		plan.Kept = append(plan.Kept, pageHistoryRevertKept{BlockID: id, Reason: reason})
		delete(plan.Blocks, id)
	}
	ids := make([]string, 0, len(plan.Blocks))
	for id := range plan.Blocks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	remove := map[string]bool{}
	for _, id := range ids {
		target, now := plan.Blocks[id], current[id]
		if target.Present == now.Present {
			// Changed and changed back by the reverted versions.
			if target.key == now.key && !plan.Moved[id] {
				delete(plan.Blocks, id)
			}
			continue
		}
		switch blockType := target.Type + now.Type; blockType {
		case graphBlockTypeChildPage:
			if !plan.SubPages[id] {
				keep(id, pageHistoryRevertPageBlock)
				continue
			}
		case graphBlockTypeInlineDatabase, graphBlockTypeChildDatabase:
			// A linked database comes and goes as a block, with its views
			// (page_history_revert_linked_views.go).
			if !plan.Linked[id] {
				keep(id, pageHistoryRevertDatabase)
				continue
			}
		}
		if !target.Present {
			remove[id] = true
		}
	}
	children := map[string][]string{}
	for id, block := range current {
		children[block.ParentID] = append(children[block.ParentID], id)
	}
	var holdsStaying func(string) bool
	holdsStaying = func(id string) bool {
		for _, child := range children[id] {
			if !remove[child] || holdsStaying(child) {
				return true
			}
		}
		return false
	}
	for changed := true; changed; {
		changed = false
		for _, id := range ids {
			if remove[id] && holdsStaying(id) {
				delete(remove, id)
				keep(id, pageHistoryRevertHoldsLaterBlock)
				changed = true
			}
		}
	}

	operations := []graphOperation{}
	for _, id := range ids {
		if remove[id] && !remove[current[id].ParentID] {
			operations = append(operations, graphOperation{
				Kind: graphOperationKindDeleteBlock, Deletion: &graphBlockDelete{BlockID: id},
			})
		}
	}
	placed := map[string]bool{}
	for id, block := range current {
		if block.Present && !remove[id] {
			placed[id] = true
		}
	}
	// A block brought back or moved waits for its parent and the block it
	// followed, when those come back too.
	pending := []string{}
	for _, id := range ids {
		target, found := plan.Blocks[id]
		if !found || !target.Present {
			continue
		}
		now := current[id]
		if !now.Present || now.ParentID != target.ParentID || plan.Moved[id] {
			pending = append(pending, id)
			placed[id] = false
		}
	}
	waits := func(id string) bool {
		target := plan.Blocks[id]
		return slices.Contains(pending, target.ParentID) || slices.Contains(pending, target.AfterID)
	}
	// anchor is the block a block goes after: the one it followed, or the
	// nearest one before that still there.
	anchor := func(id string) string {
		target := plan.Blocks[id]
		after := target.AfterID
		for steps := 0; after != "" && steps < len(current)+len(plan.Blocks); steps++ {
			if placed[after] && finalRevertParent(plan, after) == target.ParentID {
				return after
			}
			if earlier, found := plan.Blocks[after]; found {
				after = earlier.AfterID
			} else {
				after = current[after].AfterID
			}
		}
		return ""
	}
	starts := map[string]struct{}{}
	place := func(id string) {
		target := plan.Blocks[id]
		block := pageHistoryRevertGraphBlock(id, target)
		if after := anchor(id); after != "" {
			block.AfterID = &after
		} else {
			starts[id] = struct{}{}
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: block})
		placed[id] = true
	}
	for len(pending) > 0 {
		next := pending[:0:0]
		for _, id := range pending {
			if waits(id) {
				next = append(next, id)
			}
		}
		if len(next) == len(pending) {
			next = next[1:]
		}
		for _, id := range pending {
			if !slices.Contains(next, id) {
				place(id)
			}
		}
		pending = next
	}
	texts := []graphTextUpdate{}
	written := map[string]bool{}
	for _, operation := range operations {
		if operation.Block != nil {
			written[operation.Block.ID] = true
		}
	}
	for _, id := range ids {
		target, found := plan.Blocks[id]
		if !found || !target.Present {
			continue
		}
		if !written[id] {
			operations = append(operations, graphOperation{
				Kind: graphOperationKindUpsertBlock, Block: pageHistoryRevertGraphBlock(id, target),
			})
		}
		if _, text := graphTextBlockTypes[target.Type]; !text {
			continue
		}
		before, _ := json.Marshal(target.Spans)
		now, _ := json.Marshal(current[id].Spans)
		if string(before) != string(now) || !current[id].Present {
			texts = append(texts, graphTextUpdate{BlockID: id, Spans: target.Spans})
		}
	}
	return append(operations, pageHistoryRevertLinkedViews(plan, operations)...), texts, starts
}

func pageHistoryRevertGraphBlock(id string, target pageHistoryRevertBlock) *graphBlock {
	var parent *string
	if target.ParentID != "" {
		parentID := target.ParentID
		parent = &parentID
	}
	return &graphBlock{
		ID: id, ParentID: parent, Position: "a0", Type: target.Type,
		Content: append(json.RawMessage(nil), target.Content...),
	}
}

// revertPageHistoryFields takes a page's fields back as the plan says. A
// database page's property values are its database's: they go back through
// it after the page's own change (revertDatabaseRowPageValues), its title
// with its title property's value.
func revertPageHistoryFields(
	app core.App, authorization pageAuthorization, actorID string, plan *pageHistoryRevertPlan,
) error {
	page := authorization.Page
	row := isDatabaseRowPageRecord(page)
	takePageHistoryRevertRowValues(plan, row)
	if len(plan.Fields) == 0 {
		return nil
	}
	state, err := pageHistoryPageStateFor(app, page)
	if err != nil {
		return err
	}
	fields, err := pageHistoryRevertFields(state)
	if err != nil {
		return err
	}
	for name, value := range plan.Fields {
		if len(value) == 0 {
			delete(fields, name)
		} else {
			fields[name] = value
		}
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	reverted := pageHistoryPageState{}
	if err := json.Unmarshal(encoded, &reverted); err != nil {
		return err
	}
	reverted.Values = state.Values
	if row {
		err = restoreDatabaseRowPageHistoryState(app, page.Id, actorID, reverted)
	} else {
		err = restorePageHistoryPageState(app, authorization, actorID, reverted)
	}
	if err != nil {
		return err
	}
	return recordPageHistoryMetadataMutation(app, page.Id, actorID)
}
