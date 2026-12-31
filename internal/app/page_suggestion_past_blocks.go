package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// The blocks an accepted or rejected suggestion took away or moved go back
// where they were as that is taken back (page_suggestion_take_back.go), as a
// version's reverted changes put theirs back (pageHistoryRevertOperations):
// each after the block before it, or where that is gone before the one after
// it, with its sub-pages' lines and its databases while those are still this
// page's and out of the trash.

func (block suggestionPastBlock) marks() suggestionBlockMarks {
	content := map[string]any{}
	_ = json.Unmarshal(block.Content, &content)
	return suggestionBlockMarksOf(content)
}

// without are the marks without those of the suggestions settled since.
func (marks suggestionBlockMarks) without(since []suggestionSettling) suggestionBlockMarks {
	for _, one := range since {
		if marks.Suggested == one.id {
			marks.Suggested, marks.Alone = "", false
		}
		if marks.Split == one.id {
			marks.Split, marks.SplitBlockID = "", ""
		}
	}
	return marks
}

// takeBackSuggestedBlocks takes back the settling of a suggestion that
// changed the page's blocks, as one change to its content.
func (p *pocketBaseYgoPersistence) takeBackSuggestedBlocks(
	actorID string, surface suggestionSurface, input suggestionResolveInput, hash string,
	begin func(core.App) (*suggestionTakeBack, error),
) (commentMutationResponse, error) {
	pageID := surface.Room
	response := commentMutationResponse{}
	var back *suggestionTakeBack
	marks, returning, starts := map[string]suggestionBlockMarks{}, map[string]pageBlockMaker{}, map[string]struct{}{}
	standing := map[string]structuralBlockMetadata{}
	hooks := contentGraphMutationHooks{
		// A sub-page whose line comes back comes out of the trash with it.
		PersonChange: true, ExplicitStartBlockIDs: starts,
		Authorize: func(txApp core.App) (pageAuthorization, error) {
			var err error
			if back, err = begin(txApp); err != nil {
				return pageAuthorization{}, err
			}
			return back.authorization.Page, nil
		},
		PrepareInput: func(txApp core.App, page pageAuthorization, doc *crdt.Doc, next graphMutationInput) (graphMutationInput, error) {
			metadata, err := structuralMetadata(doc)
			if err != nil {
				return next, err
			}
			plan, err := back.blocks(txApp, page, doc, metadata)
			if err != nil {
				return next, err
			}
			operations, _, first := pageHistoryRevertOperations(plan)
			clear(starts)
			maps.Copy(starts, first)
			clear(standing)
			for _, operation := range operations {
				if operation.Kind == graphOperationKindUpsertBlock {
					standing[operation.Block.ID] = structuralBlockMetadata{Type: operation.Block.Type}
				}
			}
			if operations, err = back.marks(metadata, standing, marks, operations); err != nil {
				return next, err
			}
			for id, entry := range metadata {
				standing[id] = entry
			}
			if returning, err = pageHistoryRevertReturningMakers(txApp, page.Workspace.WorkspaceID, pageID, operations); err != nil {
				return next, err
			}
			next.Operations = append(next.Operations, operations...)
			return next, nil
		},
		ApplyAdditionalText: func(txApp core.App, _ pageAuthorization) (string, error) {
			var refused error
			update, err := changeSuggestionSplitText(txApp, pageID, actorID, func(document *crdt.Doc) func(*crdt.Transaction) {
				var changes []suggestionWordChange
				changes, refused = back.wordChanges(txApp, document, func(id string) bool {
					_, holds := graphTextBlockTypes[standing[id].Type]
					return holds
				})
				return applySuggestionWordChanges(changes)
			})
			if refused != nil {
				return "", refused
			}
			return update, err
		},
	}
	hooks.AfterApply = func(txApp core.App, page pageAuthorization, doc *crdt.Doc) error {
		for _, id := range slices.Sorted(maps.Keys(marks)) {
			if err := setSuggestionBlockMarks(txApp, doc, page.Workspace.OwnerID, pageID, id, marks[id]); err != nil {
				return err
			}
		}
		finish := func(app core.App, _ pageAuthorization) error {
			var err error
			response, err = back.finish(app, actorID, pageID, input.RequestID, hash)
			return err
		}
		return keepingPageHistoryReturningMakers(pageID, &returning, settlingReturnedBlockTrash(actorID, finish))(txApp, page, doc)
	}
	mutation := graphMutationInput{MutationID: suggestionMutationID(hash)}
	_, err := p.applyStoredContentGraphMutationContext(surface.requestContext(), actorID, pageID, mutation, hooks)
	if err != nil || response.Comment.ID != "" {
		return response, err
	}
	_, err = p.replaySuggestionRequest(actorID, surface, input.RequestID, hash, &response)
	return response, err
}

// blocks plans the blocks that come back or go back where they were, beside
// the page's blocks now.
func (back *suggestionTakeBack) blocks(
	app core.App, page pageAuthorization, doc *crdt.Doc, metadata map[string]structuralBlockMetadata,
) (*pageHistoryRevertPlan, error) {
	plan := &pageHistoryRevertPlan{
		Blocks: map[string]pageHistoryRevertBlock{}, Current: map[string]pageHistoryRevertBlock{},
		Moved: map[string]bool{}, Linked: map[string]bool{}, SubPages: map[string]bool{}, Views: map[string][]graphDatabaseView{},
	}
	siblings := &structuralSiblings{doc: doc}
	for id, entry := range metadata {
		after, _, err := siblings.around(entry.ParentID, id)
		if err != nil {
			return nil, err
		}
		plan.Current[id] = pageHistoryRevertBlock{Present: true, ParentID: entry.ParentID, AfterID: after, Type: entry.Type}
	}
	nexts := map[string]string{}
	for _, block := range back.Gone {
		nexts[block.ID] = block.NextID
	}
	for _, move := range back.Moved {
		nexts[move.BlockID] = move.NextID
	}
	// after is the block a block goes after where the one before it is gone:
	// the one before the first of those after it still there.
	after := func(parentID, before, next string) (string, error) {
		if _, coming := nexts[before]; before == "" || coming || plan.Current[before].Present {
			return before, nil
		}
		for steps := 0; steps <= len(nexts); steps++ {
			if later, coming := nexts[next]; coming {
				next = later
				continue
			}
			break
		}
		if now := plan.Current[next]; now.Present && now.ParentID == parentID {
			earlier, _, err := siblings.around(parentID, next)
			return earlier, err
		}
		return before, nil
	}
	left := map[string]bool{}
	for _, block := range back.Gone {
		if _, there := metadata[block.ID]; there {
			// Someone brought it back already.
			return nil, errSuggestionDecisionStays
		}
		suggested := block.marks().Suggested
		stands := !left[block.ParentID] && !slices.ContainsFunc(back.since, func(one suggestionSettling) bool {
			return one.id == suggested && !one.accept
		})
		if stands {
			var err error
			if stands, err = back.stands(app, page, plan, block); err != nil {
				return nil, err
			}
		}
		if !stands {
			left[block.ID] = true
			if suggested == back.settled.id {
				back.lost++
			}
			continue
		}
		if _, held := plan.Blocks[block.ParentID]; block.ParentID != "" && !held && !plan.Current[block.ParentID].Present {
			return nil, errSuggestionDecisionStays
		}
		place, err := after(block.ParentID, block.AfterID, block.NextID)
		if err != nil {
			return nil, err
		}
		plan.Blocks[block.ID] = pageHistoryRevertBlock{
			Present: true, ParentID: block.ParentID, AfterID: place, Type: block.Type, Content: block.Content,
		}
		back.standing = back.standing || slices.Contains(back.body.Suggestion.Removed, block.ID)
	}
	for _, move := range back.Moved {
		entry, there := metadata[move.BlockID]
		_, returns := plan.Blocks[move.ParentID]
		if !there || entry.ParentID != move.ToParentID || !returns && move.ParentID != "" && !plan.Current[move.ParentID].Present {
			continue
		}
		place, err := after(move.ParentID, move.AfterID, move.NextID)
		if err != nil {
			return nil, err
		}
		content, err := json.Marshal(entry.Content)
		if err != nil {
			return nil, err
		}
		plan.Blocks[move.BlockID] = pageHistoryRevertBlock{
			Present: true, ParentID: move.ParentID, AfterID: place, Type: entry.Type, Content: content,
		}
		plan.Moved[move.BlockID] = true
	}
	return plan, nil
}

// stands is whether a block that went can be on the page again: a sub-page's
// line while the page is still this one's and out of the trash, or there by
// the settling taken back (Pages) and not deleted for good since; a database
// while the rows it held are no other's, whatever became of those it links
// (database_kept_links.go), which may come back with it or be in the trash.
// The plan brings either back whole.
func (back *suggestionTakeBack) stands(
	app core.App, page pageAuthorization, plan *pageHistoryRevertPlan, block suggestionPastBlock,
) (bool, error) {
	switch block.Type {
	case graphBlockTypeChildPage:
		content := map[string]any{}
		if err := json.Unmarshal(block.Content, &content); err != nil {
			return false, err
		}
		plan.SubPages[block.ID] = true
		if !isChildPageBlock(block.ID, structuralBlockMetadata{Type: block.Type, Content: content}) {
			return true, nil
		}
		var failure error
		inside := workspacePageOrNone(app, page.Workspace.OwnerID, page.Workspace.WorkspaceID, block.ID, &failure)
		return inside != nil && inside.GetString("parent_id") == page.Page.Id &&
			(!inside.GetBool("in_trash") || slices.Contains(back.Pages, block.ID) && inside.GetString("deletion_job_id") == ""), failure
	case graphBlockTypeInlineDatabase:
		content, err := parseDatabaseContainerBlockContent(block.Content)
		if err != nil {
			return false, nil
		}
		stands, err := databaseBlockCanReturn(app, page.Workspace.OwnerID, page.Workspace.WorkspaceID, page.Page.Id, block.ID, content, databasesRewritten{linksThen: true})
		if err != nil || !stands {
			return false, err
		}
		for _, view := range back.Views {
			if view.ContainerID == block.ID {
				plan.Views[block.ID] = append(plan.Views[block.ID], view)
			}
		}
		plan.Linked[block.ID] = true
		return true, keepUnheldPageHistoryViews(app, plan, block.ID)
	}
	return true, nil
}

// marks fills in the suggestions marked on the blocks that come back (coming)
// and on those that stayed (held), and answers the operations with one for
// each of the latter that has none, for the page's change to name it.
func (back *suggestionTakeBack) marks(
	held, coming map[string]structuralBlockMetadata, marks map[string]suggestionBlockMarks, operations []graphOperation,
) ([]graphOperation, error) {
	clear(marks)
	mark := func(id string, one suggestionBlockMarks) {
		if one.Split != "" {
			_, stays := held[one.SplitBlockID]
			if _, comes := coming[one.SplitBlockID]; !stays && !comes {
				one.Split, one.SplitBlockID = "", ""
			}
		}
		marks[id] = one
		back.standing = back.standing || one.Suggested == back.settled.id || one.Split == back.settled.id
	}
	for _, block := range back.Gone {
		if _, comes := coming[block.ID]; comes {
			mark(block.ID, block.marks().without(back.since))
		}
	}
	for _, block := range back.Marks {
		entry, there := held[block.BlockID]
		if !there {
			if block.Before.Suggested == back.settled.id {
				back.lost++
			}
			continue
		}
		if suggestionBlockMarksOf(entry.Content) != block.After.without(back.since) {
			return nil, errSuggestionDecisionStays
		}
		mark(block.BlockID, block.Before.without(back.since))
		if _, named := coming[block.BlockID]; named {
			continue
		}
		as, err := suggestionSplitJoinBlock(block.BlockID, entry.ParentID, nil, entry)
		if err != nil {
			return nil, err
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: as})
	}
	if len(operations) == 0 {
		return nil, errSuggestionDecisionStays
	}
	return operations, nil
}
