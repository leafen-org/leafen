package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A suggested block is taken back alone by its suggester's undo in suggesting
// mode, as ⌘Z there takes back the line Enter suggested ("zeta" typed on
// the new line goes with one ⌘Z, the line with the next). A "withdraw"
// naming the block (newBlockId) removes
// it while it holds no words and no blocks — the words typed into it are
// taken back first, as they were suggested after it — and the suggestion it
// was part of goes on with what else it holds, or is withdrawn with nothing
// left. Rejecting takes the whole suggestion away instead (page_suggestion_blocks.go).

// withdrawBlockSuggestion takes the person's own suggested block back.
func (p *pocketBaseYgoPersistence) withdrawBlockSuggestion(
	actorID string, surface suggestionSurface, input suggestionCreateInput, hash string,
) (commentMutationResponse, error) {
	pageID := surface.Room
	response := commentMutationResponse{}
	if replayed, err := p.replaySuggestionRequest(actorID, surface, input.RequestID, hash, &response); err != nil || replayed {
		return response, err
	}
	authorization := commentAuthorization{}
	threadID := ""
	hooks := contentGraphMutationHooks{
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
		PrepareInput: func(txApp core.App, _ pageAuthorization, doc *crdt.Doc, next graphMutationInput) (graphMutationInput, error) {
			metadata, err := structuralMetadata(doc)
			if err != nil {
				return next, err
			}
			entry, found := metadata[input.NewBlockID]
			if !found {
				return next, errCommentBlockScope
			}
			threadID, _ = entry.Content[graphBlockSuggestionKey].(string)
			own, err := ownOpenSuggestion(txApp, authorization.Target, actorID, threadID, textSuggestionInsert)
			if err != nil {
				return next, err
			}
			if !own {
				return next, commentInvalid("newBlockId %q isn't a block of your own open suggestion: a withdraw removes only your own suggested block", input.NewBlockID)
			}
			children, err := structuralOrder(doc, input.NewBlockID)
			if err != nil {
				return next, err
			}
			document, err := loadPageTextDocument(txApp, pageID)
			if err != nil {
				return next, err
			}
			if len(children) > 0 || document.GetText(ygoBlockTextRootPrefix+input.NewBlockID).Len() > 0 {
				return next, commentInvalid("the suggested block %q still holds words or blocks: withdraw those first", input.NewBlockID)
			}
			next.Operations = []graphOperation{{Kind: graphOperationKindDeleteBlock, Deletion: &graphBlockDelete{BlockID: input.NewBlockID}}}
			return next, nil
		},
		AfterApply: func(txApp core.App, _ pageAuthorization, doc *crdt.Doc) error {
			thread, err := reviseBlockSuggestionThread(txApp, authorization, threadID, doc)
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
		},
	}
	if _, err := p.applyContentGraphMutationContext(surface.requestContext(), actorID, pageID, graphMutationInput{MutationID: suggestionMutationID(hash)}, hooks); err != nil || response.Comment.ID != "" {
		return response, err
	}
	_, err := p.replaySuggestionRequest(actorID, surface, input.RequestID, hash, &response)
	return response, err
}

// reviseBlockSuggestionThread brings a suggestion of new blocks up to the
// blocks and text it still holds, withdrawn when it holds none.
func reviseBlockSuggestionThread(
	app core.App, authorization commentAuthorization, threadID string, doc *crdt.Doc,
) (storedComment, error) {
	row, err := loadCommentForTarget(app, authorization.Target, threadID)
	if err != nil {
		return storedComment{}, err
	}
	ids, err := structuralThreadBlocks(doc, threadID)
	if err != nil {
		return storedComment{}, err
	}
	document, err := loadPageTextDocument(app, authorization.Target.ID)
	if err != nil {
		return storedComment{}, err
	}
	text, lines := suggestionNewLines(document, row.BlockID, ids, threadID)
	body, _ := pageSuggestionThread(row)
	body.Suggestion.Text, body.Suggestion.Blocks = suggestionSummary(text), len(ids)
	body.Suggestion.Head, body.Suggestion.Lines = lines.Head, lines.Lines
	if len(ids) == 0 && text == "" {
		body.Suggestion.State = suggestionStateWithdrawn
	}
	if row, err = rewriteSuggestionThread(app, row, body, time.Now().UTC()); err != nil {
		return storedComment{}, err
	}
	return row, advanceCommentPageRevision(app, authorization.Target.StoragePageID)
}
