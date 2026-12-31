package app

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// suggestionReplacementWords are the words each suggestion in a block
// suggests in (added) and away (away), which a replacement's facts hold
// apart.
type suggestionReplacementWords struct {
	added, away map[string]suggestionWords
	// marks are what a block's formatting suggestions suggest (suggestedMarksIn).
	marks map[string]map[string]any
}

func suggestionReplacementWordsOf(text *crdt.YText) suggestionReplacementWords {
	return suggestionReplacementWords{
		added: suggestionWordsOfKind(text, textSuggestionInsert), away: suggestionWordsOfKind(text, textSuggestionDelete),
		marks: suggestedMarksIn(text),
	}
}

// revise brings the facts of a suggestion (id) up to the words, formatting
// and lines it holds. A replacement whose new words are all taken out again is a deletion
// of its old ones.
func (facts *suggestionThreadFacts) revise(
	id string, texts map[string]suggestionWords, words suggestionReplacementWords, lines map[string]suggestionLines,
) {
	facts.hold(texts[id])
	if facts.Kind == textSuggestionReplace {
		facts.holdReplacement(words, id)
		if words.added[id].text == "" {
			facts.Kind = textSuggestionDelete
			facts.hold(words.away[id])
			facts.holdPart(suggestionPartReplaced, &facts.Replaced, suggestionWords{})
		}
	}
	if marks := words.marks[id]; facts.Kind == textSuggestionFormat && len(marks) > 0 {
		facts.Marks = marks
	}
	if blockLines, found := lines[id]; found {
		facts.holdLines(blockLines)
	}
}

// saveSuggestionThreads brings the threads of the suggestions an edit made,
// grew or changed up to their text, withdrawing a suggestion left with none,
// and returns the edit's own thread.
func saveSuggestionThreads(
	app core.App, authorization commentAuthorization, actorID string, input suggestionCreateInput,
	edit suggestionEdit, threads map[string]storedComment, texts map[string]suggestionWords,
	words suggestionReplacementWords, lines map[string]suggestionLines,
) (storedComment, error) {
	now := time.Now().UTC()
	revise := func(id string) (storedComment, error) {
		return reviseSuggestionThread(app, threads[id], texts, words, lines, now)
	}
	for _, id := range edit.Revised {
		row, err := revise(id)
		if err != nil {
			return storedComment{}, err
		}
		threads[id] = row
	}
	if len(edit.Revised) > 0 || edit.Grew {
		if err := advanceCommentPageRevision(app, authorization.Target.StoragePageID); err != nil {
			return storedComment{}, err
		}
	}
	switch {
	case !edit.Changed:
		return threads[edit.Revised[0]], nil
	case edit.Grew:
		return revise(edit.SuggestionID)
	}
	facts := newSuggestionFacts(edit.Kind, texts[input.ID])
	facts.Field = input.Field
	switch edit.Kind {
	case textSuggestionFormat:
		facts.Marks = input.Marks
	case textSuggestionReplace:
		facts.holdReplacement(words, input.ID)
	}
	body, err := json.Marshal(suggestionThreadBody{Rich: []any{}, Suggestion: facts})
	if err != nil {
		return storedComment{}, err
	}
	return insertCommentRow(app, authorization, authorization.Target, actorID, commentCreateInput{
		ID: input.ID, RequestID: input.RequestID, BlockID: input.BlockID, Body: body,
	}, now)
}

// reviseSuggestionThread brings a suggestion's thread up to the words it
// holds, withdrawing one left with none.
func reviseSuggestionThread(
	app core.App, row storedComment, texts map[string]suggestionWords,
	words suggestionReplacementWords, lines map[string]suggestionLines, now time.Time,
) (storedComment, error) {
	body, _ := pageSuggestionThread(row)
	body.Suggestion.revise(row.ID, texts, words, lines)
	// A suggestion of new blocks or a break stays open for them with no
	// text left: its lines are still listed (suggestionThreadTexts).
	if _, structural := lines[row.ID]; texts[row.ID].text == "" && !structural {
		body.Suggestion.State = suggestionStateWithdrawn
	}
	return rewriteSuggestionThread(app, row, body, now)
}

// suggestionThreadsNear loads the threads of the suggestions whose text
// touches a range of a block, those sharing its words suggested away
// (page_suggestion_shared.go) too, and of the suggestion that suggested the
// block: those an edit there can grow or change.
func suggestionThreadsNear(
	app core.App, target nativeCommentTarget, runs []suggestionTextRun, start, end int, blockSuggestion string,
) (map[string]storedComment, error) {
	threads := map[string]storedComment{}
	ids := []string{blockSuggestion}
	for _, run := range runs {
		if run.End >= start && run.Start <= end {
			ids = append(ids, run.suggestionIDsOf()...)
		}
	}
	for _, id := range ids {
		if _, loaded := threads[id]; id == "" || loaded {
			continue
		}
		row, err := loadCommentForTarget(app, target, id)
		if err != nil && !errors.Is(err, errCommentNotFound) {
			return nil, err
		}
		threads[id] = row
	}
	return threads, nil
}

// suggestionThreadTexts are the text each suggestion in a block holds, all
// of it for a suggestion of new blocks, and such a suggestion's text as its
// summary lists it (suggestionNewLines), from the block each one started in
// (anchorOf). A suggestion an edit revised (revised) is read too when the
// block holds none of its text any more: one of new blocks or a break still
// has its lines, empty as they may be.
func suggestionThreadTexts(
	app core.App, pageID string, document *crdt.Doc, root string, anchorOf func(string) string, revised []string,
) (map[string]suggestionWords, map[string]suggestionLines, error) {
	texts := suggestionTexts(document.GetText(root))
	lines := map[string]suggestionLines{}
	ids := slices.Collect(maps.Keys(texts))
	for _, id := range revised {
		if _, held := texts[id]; !held {
			ids = append(ids, id)
		}
	}
	for _, id := range ids {
		// Its blocks in the page's order, then the block after a break it
		// suggested in a block's text (structuralThreadBlocks).
		blocks, split := []string{}, []string{}
		if err := app.DB().NewQuery(`
			SELECT [[id]] FROM {{leafen_blocks}}
			WHERE [[page_id]]={:pageId} AND json_valid([[content]])
				AND json_extract([[content]], '$.suggestionId')={:suggestionId}
			ORDER BY [[parent_id]], [[position]], [[id]]
		`).Bind(dbx.Params{"pageId": pageID, "suggestionId": id}).Column(&blocks); err != nil {
			return nil, nil, err
		}
		if err := app.DB().NewQuery(`
			SELECT json_extract([[content]], '$.splitBlockId') FROM {{leafen_blocks}}
			WHERE [[page_id]]={:pageId} AND json_valid([[content]])
				AND json_extract([[content]], '$.splitSuggestionId')={:suggestionId}
		`).Bind(dbx.Params{"pageId": pageID, "suggestionId": id}).Column(&split); err != nil {
			return nil, nil, err
		}
		blocks = append(blocks, split...)
		if len(blocks) == 0 {
			continue
		}
		texts[id], lines[id] = suggestionNewLines(document, anchorOf(id), blocks, id)
	}
	return texts, lines, nil
}

// suggestionBlockLines is the text a suggestion of new blocks holds, all of
// it, and by its blocks in order — each one's suggested text, none for a
// block without — as its summary lists them (suggestionModel.ts): as much
// as a summary has left, at most left characters in all.
func suggestionBlockLines(document *crdt.Doc, blocks []string, suggestionID string, left int) (suggestionWords, []suggestionWords) {
	left = max(left, 0)
	text, lines := suggestionWords{}, make([]suggestionWords, 0, min(len(blocks), suggestionSummaryRunes))
	for _, blockID := range blocks {
		line := suggestionTexts(document.GetText(ygoBlockTextRootPrefix + blockID))[suggestionID]
		text = text.with(line)
		if len(lines) == cap(lines) {
			continue
		}
		line = line.cut(left)
		left -= line.letters()
		lines = append(lines, line)
	}
	return text, lines
}

// rewriteSuggestionThread saves a suggestion thread root's facts, resolving
// the thread once the suggestion is settled or withdrawn.
func rewriteSuggestionThread(
	app core.App, row storedComment, body suggestionThreadBody, now time.Time,
) (storedComment, error) {
	body.Suggestion.keepMentions(app, row)
	encoded, err := json.Marshal(body)
	if err != nil || len(encoded) > commentBodyBytes {
		return storedComment{}, failedBecause(errCommentFailed, err)
	}
	expected := row.Revision
	row.BodyJSON, row.Resolved = string(encoded), body.Suggestion.State != ""
	row.Revision++
	row.UpdatedAt = now.Format(time.RFC3339Nano)
	result, err := app.DB().NewQuery(`
		UPDATE {{leafen_comments}} SET [[body_json]]={:body},[[resolved]]={:resolved},
			[[revision]]={:revision},[[updated_at]]={:updated}
		WHERE [[id]]={:id} AND [[revision]]={:expected}
	`).Bind(dbx.Params{
		"body": row.BodyJSON, "resolved": row.Resolved, "revision": row.Revision,
		"updated": row.UpdatedAt, "id": row.ID, "expected": expected,
	}).Execute()
	if err != nil {
		return storedComment{}, err
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return storedComment{}, refusedUnlessStorage(errCommentRevisionConflict, err)
	}
	if err := noteCommentNotices(app, row); err != nil {
		return storedComment{}, err
	}
	// A new suggestion's notification, not yet delivered, grows with it.
	if body.Suggestion.State == "" {
		projection, err := commentNotificationBodyProjection(json.RawMessage(row.BodyJSON))
		if err != nil {
			return storedComment{}, err
		}
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_notification_events}} SET [[preview]]={:preview},[[updated_at]]={:updated}
			WHERE [[source_kind]]='comment' AND [[source_id]]={:id} AND [[status]]='pending'
		`).Bind(dbx.Params{"preview": projection.Preview, "updated": row.UpdatedAt, "id": row.ID}).Execute(); err != nil {
			return storedComment{}, err
		}
	}
	return row, nil
}

// runPageTextWrite runs a change to a page's collaborative text in a
// transaction, in turn with the page's other text writers.
func (p *pocketBaseYgoPersistence) runPageTextWrite(room string, write func(context.Context, core.App) error) error {
	return p.runPageTextWriteFor(context.Background(), room, write)
}

// runSuggestionWrite runs a suggestion's change to its body's text as
// runPageTextWrite does, the versions it records naming the connection the
// request came through (suggestionSurface.request).
func (p *pocketBaseYgoPersistence) runSuggestionWrite(surface suggestionSurface, write func(context.Context, core.App) error) error {
	return p.runPageTextWriteFor(surface.requestContext(), surface.Room, write)
}

// runPageTextWriteFor runs a change to a page's collaborative text for a
// request: a change a connection makes names it in the page's history, as
// the page's structural writes do (ygo_persistence.go).
func (p *pocketBaseYgoPersistence) runPageTextWriteFor(parent context.Context, room string, write func(context.Context, core.App) error) error {
	ctx, cancel, startedBeforeShutdown, err := p.operationContext(parent, room)
	if err != nil {
		return err
	}
	defer cancel()
	stripe := p.stripe(room)
	stripe.Lock()
	defer stripe.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	stop := p.operationStop(startedBeforeShutdown)
	return p.runOperationTransaction(parent, stop, func(txApp core.App) error {
		defer namePageHistoryConnection(txApp, parent)()
		return write(ctx, txApp)
	})
}

// loadPageTextDocument reads a page's collaborative text to change it, as
// its open room holds it. A room stores what it takes a moment later (its
// writes are coalesced), so what the room holds and the store lacks is stored
// first: a change planned from this document depends only on stored text.
func loadPageTextDocument(app core.App, pageID string) (*crdt.Doc, error) {
	if err := refuseReadSnapshotWrite(app, "a page's text read to change it"); err != nil {
		return nil, err
	}
	document, taken, err := pageTextDocumentWithRoom(app, pageID)
	if err != nil {
		return nil, err
	}
	if len(taken) > 0 {
		if _, err := appendYgoUpdateIfChanged(app, pageID, taken); err != nil {
			return nil, err
		}
	}
	return document, nil
}

// readPageTextDocument reads a page's collaborative text as its open room
// holds it, to read only: what the room holds and the store lacks is in the
// document and stays unstored, so it reads in a read snapshot too.
func readPageTextDocument(app core.App, pageID string) (*crdt.Doc, error) {
	document, _, err := readPageText(app, pageID)
	return document, err
}

// readPageText is readPageTextDocument, and whether the page has any text. An
// agent and the public API answer with it: read as stored, a page lacked what
// was typed in it in the seconds before, and written back whole as it was
// read, it lost those words (2026-12-24). It stores nothing and waits for
// nothing. What a change is planned on is read as stored instead, its rooms'
// typing stored first (storeRoomTypingBeforeWrite).
//
// The room may hold the text of a block change this read's snapshot began
// before — the end of a line gone to a line the snapshot doesn't have — and is
// then left out: the text is the stored one of the snapshot's own moment
// (pageWordsMoment).
func readPageText(app core.App, pageID string) (*crdt.Doc, bool, error) {
	document, found, err := loadYgoDoc(app, pageID)
	if err != nil {
		return nil, false, err
	}
	room := openPageTextRoom(app, pageID)
	if room == nil {
		return document, found, nil
	}
	update, moment := pageWordsOfRoomSince(pageID, room, document.StateVector())
	if moment.held > 0 {
		revision := 0
		if err := app.DB().NewQuery(`
			SELECT COALESCE(MAX([[change]].[[cursor]]), 0) FROM {{leafen_pages}} AS [[page]]
			CROSS JOIN {{leafen_graph_mutations}} AS [[change]]
				ON [[change]].[[owner]] = [[page]].[[owner]] AND [[change]].[[page_id]] = [[page]].[[id]]
			WHERE [[page]].[[id]] = {:pageId}
		`).Bind(dbx.Params{"pageId": pageID}).Row(&revision); err != nil {
			return nil, false, err
		}
		if moment.held > revision {
			return document, found, nil
		}
	}
	if err := crdt.ApplyUpdateV1(document, update, nil); err != nil {
		return nil, false, err
	}
	return document, true, nil
}

// pageTextDocumentWithRoom is a page's collaborative text as stored, with
// what its open room holds besides, and that as an update (none when no room
// is open or it holds nothing more).
func pageTextDocumentWithRoom(app core.App, pageID string) (*crdt.Doc, []byte, error) {
	document, err := loadStoredPageTextDocument(app, pageID)
	if err != nil {
		return nil, nil, err
	}
	room := openPageTextRoom(app, pageID)
	if room == nil {
		return document, nil, nil
	}
	var taken crdt.UpdateDetails
	unsubscribe := document.OnUpdateDetails(func(value crdt.UpdateDetails) { taken = value })
	err = crdt.ApplyUpdateV1(document, crdt.EncodeStateAsUpdateV1(room, document.StateVector()), nil)
	unsubscribe()
	if err != nil {
		return nil, nil, err
	}
	return document, taken.Update, nil
}

// openPageTextRoom is a page's collaborative text as its open room holds it,
// or nil when no room is open for the page.
func openPageTextRoom(app core.App, pageID string) *crdt.Doc {
	authorization, ok := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization)
	if !ok || authorization.server == nil {
		return nil
	}
	return authorization.server.GetDoc(pageID)
}

// loadStoredPageTextDocument reads a page's collaborative text as stored.
func loadStoredPageTextDocument(app core.App, pageID string) (*crdt.Doc, error) {
	document, _, err := loadYgoDoc(app, pageID)
	return document, err
}

// transactPageText makes a change to a page's collaborative text, returning
// it as an update with the text changes it made.
func transactPageText(document *crdt.Doc, change func(*crdt.Transaction)) ([]byte, []crdt.TextChange) {
	var details crdt.UpdateDetails
	unsubscribe := document.OnUpdateDetails(func(value crdt.UpdateDetails) { details = value })
	document.Transact(change)
	unsubscribe()
	return details.Update, details.TextChanges
}

// storePageSuggestionText stores a suggestion's change to a page's text as
// the page's other text changes are stored: after the page's history
// baseline, in its history, in its open room once committed, and as the
// person's edit. A database page's is stored as its body's socket changes
// are: in its open room, moving its body revision on.
func storePageSuggestionText(
	ctx context.Context, app core.App, authorization commentAuthorization, actorID, requestID string,
	update []byte, changes []crdt.TextChange,
) error {
	if len(update) == 0 {
		return nil
	}
	if len(update) > maxYgoUpdateBytes {
		return graphInputError(errorCodeGraphChangeTooLarge, "The suggestion is too large for one change (64 MB). Make it in parts.")
	}
	pageID, workspace := authorization.Target.ID, authorization.Page.Workspace
	if authorization.Target.Kind == commentTargetDatabaseRow {
		if err := ensurePageHistoryBaseline(app, pageID); err != nil {
			return err
		}
		if err := appendYgoUpdate(app, pageID, update); err != nil {
			return err
		}
		publishStoredYgoUpdateAfterCommit(app, pageID, update)
		if err := recordPageHistoryCollaborationUpdate(app, pageID, actorID, update, changes); err != nil {
			return err
		}
		return noteDatabaseRowBodyChange(app, pageID, actorID, changes)
	}
	if err := ensurePageHistoryBaseline(app, pageID); err != nil {
		return err
	}
	if err := appendYgoUpdate(app, pageID, update); err != nil {
		return err
	}
	publishStoredYgoUpdateAfterCommit(app, pageID, update)
	if err := recordPageHistoryCollaborationUpdate(app, pageID, actorID, update, changes); err != nil {
		return err
	}
	if err := setPageLastEditorByID(ctx, app, pageID, actorID); err != nil {
		return err
	}
	if err := recordNotionAdminLegalHoldPageInteraction(app, pageEditedInteraction(
		"suggestion", pageID+"\x00"+actorID+"\x00"+requestID, workspace.Organization.OrganizationID,
		workspace.WorkspaceID, pageID, actorID, time.Now().UTC().UnixMilli(),
	)); err != nil {
		return err
	}
	return markSearchDirtyByPageID(app, pageID)
}
