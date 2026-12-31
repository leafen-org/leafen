package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Blocks are suggested away whole — from "/" "삭제", a block's "⋮⋮" "삭제"
// and Backspace over chosen blocks, on a page and in a database row's side
// peek: each
// block's own text that stands is suggested away, struck through, under one
// suggestion; its card lists each block's words ("삭제: “four line”", then
// "삭제: “tog line”"), none for an empty block, its words those the block
// shows, text suggested into it included ("삭제: “one line ”"). Accepting
// takes the blocks away with all inside them — a line with words suggested
// into it since stays, with those — and rejecting leaves them and
// their text as they were. A block with no text of its own — a table, a
// picture, a divider, a sub-page — goes among them, drawn over with gray and
// named by its kind on the card ("삭제: 표"): chosen with the lines round it
// and deleted, it stayed out of the suggestion with nothing said, and stood
// alone once that was accepted. A block suggested in is not suggested away
// (its own suggestion is rejected instead); an empty text line is, its card
// listing no words. Words chosen across blocks and deleted are a removal too,
// its first and last lines, chosen in part, staying without the words chosen
// in them (page_suggestion_removal_parts.go).

// textSuggestionRemove is a request to suggest blocks away.
const textSuggestionRemove = "remove"

// suggestionRemovalBlocks is the most blocks one removal suggests away.
const suggestionRemovalBlocks = 1000

// suggestionRemovalProblem is what a removal request is refused for, "" for none.
func suggestionRemovalProblem(input suggestionCreateInput) string {
	switch {
	case input.Offset != 0 || input.Length != 0 || len(input.Marks) != 0 || input.Text != "" ||
		input.NewBlockID != "" || input.BlockType != "" || input.FirstChild:
		return "kind \"remove\" sends blockId, blockIds and parts alone: no offset, length, marks, text, newBlockId, blockType or firstChild"
	case len(input.BlockIDs) >= suggestionRemovalBlocks:
		return fmt.Sprintf("a removal takes at most %d blocks", suggestionRemovalBlocks)
	}
	for _, id := range input.BlockIDs {
		if problem := commentBlockIdentifierProblem("blockIds", id); problem != "" {
			return problem + ": the blocks after blockId the removal takes"
		}
	}
	return suggestionRemovalPartsProblem(input)
}

// suggestionRemovalBlockIDs are the blocks a removal request names, blockId
// first, each once.
func suggestionRemovalBlockIDs(input suggestionCreateInput) []string {
	ids, seen := []string{input.BlockID}, map[string]struct{}{input.BlockID: {}}
	for _, id := range input.BlockIDs {
		if _, again := seen[id]; !again {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	return ids
}

// suggestionRemovalLines are each block's words as a removal's card lists
// them, as much as a summary holds in all.
func suggestionRemovalLines(texts []suggestionWords) (suggestionWords, []suggestionWords) {
	left, whole, lines := suggestionSummaryRunes, suggestionWords{}, make([]suggestionWords, 0, len(texts))
	for _, text := range texts {
		line := text.cut(left)
		left -= line.letters()
		whole, lines = whole.with(line), append(lines, line)
	}
	return whole, lines
}

// createRemovalSuggestion suggests the named blocks away, one suggestion
// for them all, and answers with its thread.
func (p *pocketBaseYgoPersistence) createRemovalSuggestion(
	actorID string, surface suggestionSurface, input suggestionCreateInput, hash string,
) (commentMutationResponse, error) {
	response := commentMutationResponse{}
	err := p.runSuggestionWrite(surface, func(ctx context.Context, txApp core.App) error {
		authorization, err := authorizeSuggestionBody(txApp, actorID, surface)
		if err != nil {
			return err
		}
		if replay, err := readCommentReceipt(txApp, actorID, input.RequestID, hash, &response); err != nil || replay {
			response.Duplicate = replay
			return err
		}
		if err := refuseSuggestionBody(txApp, authorization, actorID); err != nil {
			return err
		}
		removal := &suggestionRemoval{app: txApp, authorization: authorization, actorID: actorID, id: input.ID}
		for _, id := range suggestionRemovalBlockIDs(input) {
			if err := removal.take(id, suggestionRemovalPartOf(input, id)); err != nil {
				return err
			}
		}
		if removal.document, err = loadPageTextDocument(txApp, surface.Room); err != nil {
			return err
		}
		if err := removal.read(); err != nil {
			return err
		}
		update, changes := transactPageText(removal.document, removal.mark)
		if !removal.changes() {
			return commentInvalid("the removal changes nothing: the words its parts take are suggested in or away already")
		}
		if err := storePageSuggestionText(ctx, txApp, authorization, actorID, input.RequestID, update, changes); err != nil {
			return err
		}
		revised, err := removal.reviseOwn()
		if err != nil {
			return err
		}
		facts, blockID := removal.facts()
		if blockID == "" {
			// Only the person's own suggested words were chosen: they are out of their suggestion.
			return answerSuggestionThread(txApp, authorization, actorID, revised, input.RequestID, hash, &response)
		}
		body, err := json.Marshal(suggestionThreadBody{Rich: []any{}, Suggestion: facts})
		if err != nil {
			return err
		}
		thread, err := insertCommentRow(txApp, authorization, authorization.Target, actorID, commentCreateInput{
			ID: input.ID, RequestID: input.RequestID, BlockID: blockID, Body: body,
		}, time.Now().UTC())
		if err != nil {
			return err
		}
		record, err := renderComment(thread)
		if err != nil {
			return err
		}
		if err := attachCommentDetail(txApp, actorID, &record); err != nil {
			return err
		}
		response.Comment = record
		return insertCommentReceipt(
			txApp, actorID, thread.WorkspaceID, authorization.Target.StoragePageID, input.RequestID, hash, "create", response,
		)
	})
	return response, err
}

// markSuggestionRemoval suggests away the text of a block that stands, as a
// delete suggestion of the removal's; text already suggested stays as it is.
func markSuggestionRemoval(text *crdt.YText, transaction *crdt.Transaction, runs []suggestionTextRun, suggestionID string) {
	for index := len(runs) - 1; index >= 0; index-- {
		run := runs[index]
		if kind, id := run.suggestion(); kind == "" && id == "" {
			text.Format(transaction, run.Start, run.End-run.Start, crdt.Attributes{
				"suggestion": textSuggestionDelete, "suggestionId": suggestionID,
			})
		}
	}
}

// suggestionRemovedBlocks are the facts of a suggestion that suggests blocks
// away, or words across them, none for a suggestion of another kind.
func (p *pocketBaseYgoPersistence) suggestionRemovedBlocks(actorID string, surface suggestionSurface, commentID string) (suggestionThreadFacts, error) {
	removed := suggestionThreadFacts{}
	err := runReadSnapshot(context.Background(), p.app, func(txApp core.App) error {
		authorization, err := authorizeSuggestionBody(txApp, actorID, surface)
		if err != nil {
			return err
		}
		row, err := loadCommentForTarget(txApp, authorization.Target, commentID)
		if errors.Is(err, errCommentNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if body, isSuggestion := pageSuggestionThread(row); isSuggestion && body.Suggestion.removal() {
			removed = body.Suggestion
		}
		return nil
	})
	return removed, err
}

// resolveRemovalSuggestion accepts a removal, taking its blocks away with
// all inside them and the words of its parts, or rejects it, leaving the
// blocks and their text as they were. One whose blocks are all gone, or that
// takes words alone, settles its text alone.
func (p *pocketBaseYgoPersistence) resolveRemovalSuggestion(
	actorID string, surface suggestionSurface, commentID string, removed suggestionThreadFacts, input suggestionResolveInput, hash string, accept bool,
) (commentMutationResponse, error) {
	if accept {
		response, err := p.acceptRemovalSuggestion(actorID, surface, commentID, removed, input, hash)
		if !errors.Is(err, errNoSuggestedBlocks) {
			return response, err
		}
	}
	response := commentMutationResponse{}
	err := p.runSuggestionWrite(surface, func(ctx context.Context, txApp core.App) error {
		authorization, err := authorizeSuggestionBody(txApp, actorID, surface)
		if err != nil {
			return err
		}
		if replay, err := readCommentReceipt(txApp, actorID, input.RequestID, hash, &response); err != nil || replay {
			response.Duplicate = replay
			return err
		}
		if err := refuseSuggestionBody(txApp, authorization, actorID); err != nil {
			return err
		}
		row, body, err := checkSuggestionSettle(txApp, authorization, actorID, commentID, input.ExpectedRevision, accept)
		if err != nil {
			return err
		}
		document, err := loadPageTextDocument(txApp, surface.Room)
		if err != nil {
			return err
		}
		past, blocks := &suggestionPast{Accepted: accept}, slices.Concat(removed.Removed, removed.Struck)
		past.keepText(document, blocks...)
		runs := make([][]suggestionTextRun, len(blocks))
		for index, id := range blocks {
			runs[index] = suggestionTextRuns(document.GetText(ygoBlockTextRootPrefix + id))
		}
		update, changes := transactPageText(document, func(transaction *crdt.Transaction) {
			for index, id := range blocks {
				settleSuggestion(transaction, transaction.GetText(ygoBlockTextRootPrefix+id), runs[index], commentID, accept)
			}
		})
		if err := storePageSuggestionText(ctx, txApp, authorization, actorID, input.RequestID, update, changes); err != nil {
			return err
		}
		response, err = finishSuggestionSettle(txApp, authorization, actorID, row, body, input.RequestID, hash, past)
		return err
	})
	return response, err
}

// acceptRemovalSuggestion takes a removal's blocks that are still there
// away, with all inside them, and its parts' words, as one change to the
// page's content.
func (p *pocketBaseYgoPersistence) acceptRemovalSuggestion(
	actorID string, surface suggestionSurface, commentID string, removed suggestionThreadFacts, input suggestionResolveInput, hash string,
) (commentMutationResponse, error) {
	pageID := surface.Room
	response := commentMutationResponse{}
	if replayed, err := p.replaySuggestionRequest(actorID, surface, input.RequestID, hash, &response); err != nil || replayed {
		return response, err
	}
	authorization := commentAuthorization{}
	row, body, past := storedComment{}, suggestionThreadBody{}, &suggestionPast{}
	struck := []string{}
	hooks := contentGraphMutationHooks{
		// The person who accepts deletes the blocks: a sub-page among them, or inside one, goes to the trash as it
		// does with its line deleted. It stayed in the sidebar, on no page.
		PersonChange: true,
		Authorize: func(txApp core.App) (pageAuthorization, error) {
			var err error
			if authorization, err = authorizeSuggestionBody(txApp, actorID, surface); err != nil {
				return pageAuthorization{}, err
			}
			if err := refuseSuggestionBody(txApp, authorization, actorID); err != nil {
				return pageAuthorization{}, err
			}
			return authorization.Page, nil
		},
		PrepareInput: func(txApp core.App, page pageAuthorization, doc *crdt.Doc, next graphMutationInput) (graphMutationInput, error) {
			var err error
			if row, body, err = checkSuggestionSettle(txApp, authorization, actorID, commentID, input.ExpectedRevision, true); err != nil {
				return next, err
			}
			metadata, err := structuralMetadata(doc)
			if err != nil {
				return next, err
			}
			written, err := suggestionWrittenSince(txApp, authorization.Target, pageID, row, removed.Removed)
			if err != nil {
				return next, err
			}
			taken := removed
			taken.Removed, taken.Struck = []string{}, slices.Concat(removed.Struck, written)
			for _, id := range removed.Removed {
				if _, there := metadata[id]; there && !slices.Contains(written, id) {
					taken.Removed = append(taken.Removed, id)
					next.Operations = append(next.Operations, graphOperation{
						Kind: graphOperationKindDeleteBlock, Deletion: &graphBlockDelete{BlockID: id},
					})
				}
			}
			if len(next.Operations) == 0 {
				return next, errNoSuggestedBlocks
			}
			struck = suggestionStruckLeft(metadata, taken)
			past = &suggestionPast{Accepted: true}
			if err := past.keep(txApp, pageID, doc, metadata, next.Operations, struck...); err != nil {
				return next, err
			}
			return next, past.keepPages(txApp, page, metadata)
		},
		// The words go before the blocks do, whose removal then clears their own in the same change.
		BeforeApplyOperations: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc, _ []graphOperation) error {
			if len(struck) == 0 {
				return nil
			}
			_, err := settleBlockSuggestionTexts(txApp, pageID, actorID, struck, commentID, true)
			return err
		},
		AfterApply: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) error {
			var err error
			response, err = finishSuggestionSettle(txApp, authorization, actorID, row, body, input.RequestID, hash, past)
			return err
		},
	}
	if _, err := p.applyContentGraphMutationContext(surface.requestContext(), actorID, pageID, graphMutationInput{MutationID: suggestionMutationID(hash)}, hooks); err != nil || response.Comment.ID != "" {
		return response, err
	}
	_, err := p.replaySuggestionRequest(actorID, surface, input.RequestID, hash, &response)
	return response, err
}

// suggestionWrittenSince are the lines of a removal's blocks holding words
// another suggestion put in since: words typed on where the caret stood after
// Backspace took the lines, or someone else's. Such a line stays with them
// once the removal is accepted, its own words gone; taken whole, it took the
// new words with it and nobody was told.
func suggestionWrittenSince(app core.App, target nativeCommentTarget, pageID string, removal storedComment, blocks []string) ([]string, error) {
	document, err := loadPageTextDocument(app, pageID)
	if err != nil {
		return nil, err
	}
	written := []string{}
	for _, blockID := range blocks {
		for _, run := range suggestionTextRuns(document.GetText(ygoBlockTextRootPrefix + blockID)) {
			by, _ := run.Attributes["suggestionId"].(string)
			if run.Attributes["suggestion"] != textSuggestionInsert || by == "" || by == removal.ID {
				continue
			}
			row, err := loadCommentForTarget(app, target, by)
			if err != nil && !errors.Is(err, errCommentNotFound) {
				return nil, err
			}
			if err == nil && !row.Resolved && row.CreatedAt > removal.CreatedAt {
				written = append(written, blockID)
				break
			}
		}
	}
	return written, nil
}

// suggestionStruckLeft are the lines a removal takes words from alone that
// stay once its blocks are gone: one moved into such a block since goes with it.
func suggestionStruckLeft(metadata map[string]structuralBlockMetadata, facts suggestionThreadFacts) []string {
	left := []string{}
	for _, id := range facts.Struck {
		at, there := metadata[id]
		gone := !there
		for within := at.ParentID; within != "" && !gone; within = metadata[within].ParentID {
			gone = slices.Contains(facts.Removed, within)
		}
		if !gone {
			left = append(left, id)
		}
	}
	return left
}
