package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// ⌘Z takes back the person's own accepting or rejecting of a suggestion: the
// page's words and blocks are as they were before it and the suggestion's
// thread is open again, both in one change, with its replies, reactions and
// files as they are. The request names the one that settled it (undoes),
// whose receipt keeps what it changed (page_suggestion_past.go); only the
// person who made that one can name it, while they may still settle the
// suggestion so. What others wrote since stays (page_suggestion_past_words.go).
// Where the page no longer has a place for what comes back, or the suggestion
// was settled again since, nothing changes.

// errSuggestionDecisionStays: the page changed since a suggestion was
// settled, so that settling can't be taken back.
var errSuggestionDecisionStays = &suggestionTextChanged{settled: true}

// suggestionTakeBack is a suggestion's settling being taken back.
type suggestionTakeBack struct {
	*suggestionPast
	authorization commentAuthorization
	row           storedComment
	body          suggestionThreadBody
	settled       suggestionSettling
	// reopened are the suggestions withdrawn with it that open again, and
	// since those of the others its words and blocks were in too that were
	// settled after it.
	reopened []storedComment
	since    []suggestionSettling
	// standing is whether any of its words or blocks are on the page again,
	// letters how many letters of its words are, and lost how many of its new
	// blocks aren't.
	standing      bool
	letters, lost int
}

func (p *pocketBaseYgoPersistence) takeBackSuggestionSettling(
	actorID string, surface suggestionSurface, commentID string, input suggestionResolveInput, hash string,
) (commentMutationResponse, error) {
	response := commentMutationResponse{}
	if replayed, err := p.replaySuggestionRequest(actorID, surface, input.RequestID, hash, &response); err != nil || replayed {
		return response, err
	}
	receipt, err := loadSuggestionSettleReceipt(p.app, actorID, surface.Room, commentID, input.Undoes)
	if err != nil {
		return response, err
	}
	begin := func(app core.App) (*suggestionTakeBack, error) {
		back := &suggestionTakeBack{suggestionPast: receipt.Past, settled: suggestionSettling{id: commentID, accept: receipt.Past.Accepted}}
		var err error
		if back.authorization, err = authorizeSuggestionBody(app, actorID, surface); err != nil {
			return nil, err
		}
		if err := refuseSuggestionBody(app, back.authorization, actorID); err != nil {
			return nil, err
		}
		return back, back.check(app, actorID, input.ExpectedRevision, receipt.Comment.Revision)
	}
	if receipt.Past.changesBlocks() {
		return p.takeBackSuggestedBlocks(actorID, surface, input, hash, begin)
	}
	err = p.runSuggestionWrite(surface, func(ctx context.Context, txApp core.App) error {
		if replay, err := readCommentReceipt(txApp, actorID, input.RequestID, hash, &response); err != nil || replay {
			response.Duplicate = replay
			return err
		}
		back, err := begin(txApp)
		if err != nil {
			return err
		}
		if err := back.words(ctx, txApp, actorID, surface.Room, input.RequestID); err != nil {
			return err
		}
		response, err = back.finish(txApp, actorID, surface.Room, input.RequestID, hash)
		return err
	})
	return response, err
}

// loadSuggestionSettleReceipt reads the receipt of a person's own accepting
// or rejecting of a suggestion on a page.
func loadSuggestionSettleReceipt(app core.App, actorID, pageID, commentID, requestID string) (suggestionSettleReceipt, error) {
	stored, receipt := "", suggestionSettleReceipt{}
	err := app.DB().NewQuery(`
		SELECT [[response_json]] FROM {{leafen_comment_receipts}}
		WHERE [[actor_id]]={:actorId} AND [[request_id]]={:requestId}
	`).Bind(dbx.Params{"actorId": actorID, "requestId": requestID}).Row(&stored)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return receipt, err
	}
	if err != nil || json.Unmarshal([]byte(stored), &receipt) != nil || receipt.Past == nil ||
		receipt.Comment.ID != commentID || receipt.Comment.PageID != pageID {
		return receipt, commentInvalid("undoes %q isn't a request of yours that accepted or rejected this suggestion", requestID)
	}
	return receipt, nil
}

// check loads the suggestion's thread, settled as the receipt says and not
// touched since, for a person who may settle it so.
func (back *suggestionTakeBack) check(app core.App, actorID string, expected, settledAt int) error {
	var err error
	if back.row, err = loadCommentForTarget(app, back.authorization.Target, back.settled.id); err != nil {
		return err
	}
	isSuggestion := false
	if back.body, isSuggestion = pageSuggestionThread(back.row); !isSuggestion {
		return commentInvalid("comment %q isn't an edit suggestion", back.settled.id)
	}
	if err := permitSuggestionSettle(back.authorization, back.row, actorID, back.settled.accept); err != nil {
		return err
	}
	state := suggestionStateRejected
	if back.settled.accept {
		state = suggestionStateAccepted
	}
	if back.row.Revision != expected || back.row.Revision != settledAt || back.body.Suggestion.State != state {
		return errCommentRevisionConflict
	}
	return back.others(app)
}

// others reads what became of the other suggestions its words and blocks were
// in: one withdrawn with it opens again, and one settled since settles on
// what comes back too.
func (back *suggestionTakeBack) others(app core.App) error {
	withdrawn, ids := map[string]int{}, map[string]struct{}{}
	for _, thread := range back.Withdrawn {
		withdrawn[thread.ID] = thread.Revision
		ids[thread.ID] = struct{}{}
	}
	texts := make([][]crdt.Delta, 0, len(back.Texts)+len(back.Gone))
	marks := make([]suggestionBlockMarks, 0, len(back.Gone)+2*len(back.Marks))
	for _, text := range back.Texts {
		texts = append(texts, text.Text)
	}
	for _, block := range back.Gone {
		texts = append(texts, block.Text)
		marks = append(marks, block.marks())
	}
	for _, block := range back.Marks {
		marks = append(marks, block.Before, block.After)
	}
	for _, text := range texts {
		for _, piece := range text {
			for _, id := range (suggestionTextRun{Attributes: piece.Attributes}).suggestionIDsOf() {
				ids[id] = struct{}{}
			}
		}
	}
	for _, one := range marks {
		ids[one.Suggested], ids[one.Split] = struct{}{}, struct{}{}
	}
	delete(ids, "")
	delete(ids, back.settled.id)
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		row, err := loadCommentForTarget(app, back.authorization.Target, id)
		if errors.Is(err, errCommentNotFound) {
			back.since = append(back.since, suggestionSettling{id: id})
			continue
		} else if err != nil {
			return err
		}
		body, _ := pageSuggestionThread(row)
		revision, along := withdrawn[id]
		switch {
		case along && row.Revision == revision && body.Suggestion.State == suggestionStateWithdrawn:
			back.reopened = append(back.reopened, row)
		case row.Resolved || body.Suggestion.State != "":
			back.since = append(back.since, suggestionSettling{id: id, accept: body.Suggestion.State == suggestionStateAccepted})
		}
	}
	return nil
}

// words puts the words of a suggestion that settled words alone back: a
// block's, or a table cell's.
func (back *suggestionTakeBack) words(ctx context.Context, app core.App, actorID, room, requestID string) error {
	types := map[string]string{}
	for _, text := range back.Texts {
		var blockType string
		err := app.DB().NewQuery(`SELECT [[type]] FROM {{leafen_blocks}} WHERE [[id]]={:id} AND [[page_id]]={:pageId}`).
			Bind(dbx.Params{"id": text.BlockID, "pageId": room}).Row(&blockType)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		types[text.BlockID] = blockType
	}
	if len(back.Texts) == 1 && back.Texts[0].Cell > 0 {
		return back.cellWords(ctx, app, actorID, room, requestID, back.Texts[0])
	}
	for id, blockType := range types {
		// A removal turned down holds its blocks, words or none.
		back.standing = back.standing || blockType != "" && slices.Contains(back.body.Suggestion.Removed, id)
	}
	document, err := loadPageTextDocument(app, room)
	if err != nil {
		return err
	}
	changes, err := back.wordChanges(app, document, func(id string) bool {
		_, holds := graphTextBlockTypes[types[id]]
		return holds
	})
	if err != nil {
		return err
	}
	update, made := transactPageText(document, applySuggestionWordChanges(changes))
	return storePageSuggestionText(ctx, app, back.authorization, actorID, requestID, update, made)
}

// cellWords puts a table cell's words back.
func (back *suggestionTakeBack) cellWords(
	ctx context.Context, app core.App, actorID, room, requestID string, text suggestionPastText,
) error {
	cells := &commentCaptionMarks{pageID: room}
	spans, found, err := suggestionCellSpans(app, cells, text.BlockID, text.Cell)
	if err != nil {
		return err
	} else if !found {
		return errSuggestionDecisionStays
	}
	document := suggestionCellDocument(spans)
	pieces, err := back.pieces(app, document.GetText(suggestionCellRoot).ToDelta(), suggestionPastLetters(text.Text, back.settled, back.since))
	if err != nil {
		return err
	}
	change := suggestionPiecesChange(pieces, 0, 0)
	document.Transact(func(transaction *crdt.Transaction) {
		transaction.GetText(suggestionCellRoot).ApplyDelta(transaction, change)
	})
	return writeSuggestionCell(ctx, app, cells, back.authorization, actorID, requestID, text.BlockID, text.Cell, document.GetText(suggestionCellRoot))
}

// pieces are a text's as they come back. What comes back is checked as words
// written there are.
func (back *suggestionTakeBack) pieces(app core.App, now []crdt.Delta, past []suggestionPastLetter) ([]suggestionPieceBack, error) {
	pieces, err := suggestionWordsBack(now, past)
	if err != nil {
		return nil, err
	}
	held := suggestionLettersHeld(pieces, back.settled.id)
	back.letters, back.standing = back.letters+held, back.standing || held > 0
	written := []any{}
	for _, item := range suggestionPiecesChange(pieces, 0, 0) {
		if item.Op == crdt.DeltaOpInsert && item.Insert != nil {
			written = append(written, item.Insert, item.Attributes)
		}
	}
	return pieces, enforceOrganizationDLPContent(app, back.authorization.Page.Workspace.Organization.OrganizationID, written...)
}

// suggestionWordChange is a change to a block's text.
type suggestionWordChange struct {
	blockID string
	change  []crdt.Delta
}

func applySuggestionWordChanges(changes []suggestionWordChange) func(*crdt.Transaction) {
	return func(transaction *crdt.Transaction) {
		for _, one := range changes {
			transaction.GetText(ygoBlockTextRootPrefix+one.blockID).ApplyDelta(transaction, one.change)
		}
	}
}

// wordChanges are the changes that put the words of the page's blocks back,
// those of the blocks that hold words (holds): in the blocks its settling
// left, parted where it joined two, and in the blocks that come back.
func (back *suggestionTakeBack) wordChanges(app core.App, document *crdt.Doc, holds func(string) bool) ([]suggestionWordChange, error) {
	changes := []suggestionWordChange{}
	now := func(id string) []crdt.Delta { return document.GetText(ygoBlockTextRootPrefix + id).ToDelta() }
	texts := map[string][]crdt.Delta{}
	for _, text := range back.Texts {
		texts[text.BlockID] = text.Text
		if back.Joined != nil && (text.BlockID == back.Joined.FirstID || text.BlockID == back.Joined.SecondID) || !holds(text.BlockID) {
			continue
		}
		pieces, err := back.pieces(app, now(text.BlockID), suggestionPastLetters(text.Text, back.settled, back.since))
		if err != nil {
			return nil, err
		}
		changes = append(changes, suggestionWordChange{text.BlockID, suggestionPiecesChange(pieces, 0, 0)})
	}
	for _, block := range back.Gone {
		if back.Joined != nil && block.ID == back.Joined.gone() || !holds(block.ID) {
			continue
		}
		// It holds no words now: all it held come back, but those of a
		// suggestion settled since.
		past := suggestionPastLetters(block.Text, back.settled, back.since)
		for index := range past {
			past[index].gone = true
		}
		pieces, err := back.pieces(app, nil, past)
		if err != nil {
			return nil, err
		}
		changes = append(changes, suggestionWordChange{block.ID, suggestionPiecesText(pieces)})
	}
	if back.Joined == nil || !holds(back.Joined.KeptID) || !holds(back.Joined.gone()) {
		return changes, nil
	}
	past := suggestionPastLetters(texts[back.Joined.FirstID], back.settled, back.since)
	past = append(past, suggestionPastLetter{turn: true})
	past = append(past, suggestionPastLetters(texts[back.Joined.SecondID], back.settled, back.since)...)
	pieces, err := back.pieces(app, now(back.Joined.KeptID), past)
	if err != nil {
		return nil, err
	}
	turn := slices.IndexFunc(pieces, func(piece suggestionPieceBack) bool { return piece.turn })
	first, second := pieces[:turn], pieces[turn+1:]
	if back.Joined.KeptID == back.Joined.FirstID {
		return append(changes,
			suggestionWordChange{back.Joined.FirstID, suggestionPiecesChange(first, 0, suggestionPiecesKept(second))},
			suggestionWordChange{back.Joined.SecondID, suggestionPiecesText(second)}), nil
	}
	return append(changes,
		suggestionWordChange{back.Joined.SecondID, suggestionPiecesChange(second, suggestionPiecesKept(first), 0)},
		suggestionWordChange{back.Joined.FirstID, suggestionPiecesText(first)}), nil
}

// finish opens the suggestion's thread again, with what it holds on the page
// now, and those withdrawn with it, and answers the request.
func (back *suggestionTakeBack) finish(app core.App, actorID, room, requestID, hash string) (commentMutationResponse, error) {
	if !back.standing {
		return commentMutationResponse{}, errSuggestionDecisionStays
	}
	for _, row := range back.reopened {
		body, _ := pageSuggestionThread(row)
		body.Suggestion.State = ""
		if _, err := rewriteSuggestionThread(app, row, body, time.Now().UTC()); err != nil {
			return commentMutationResponse{}, err
		}
	}
	body := back.body
	body.Suggestion.State, body.Suggestion.Settled = "", nil
	if err := back.revise(app, room, &body.Suggestion); err != nil {
		return commentMutationResponse{}, err
	}
	return answerSuggestionSettle(app, back.authorization, actorID, back.row, body, requestID, hash, nil)
}

// revise brings the facts of a suggestion up to the words it holds now, where
// others took some of them away since it was settled. A removal's list what it
// was made for.
func (back *suggestionTakeBack) revise(app core.App, room string, facts *suggestionThreadFacts) error {
	before := 0
	held := func(text []crdt.Delta) {
		for _, letter := range suggestionLetters(text) {
			before += suggestionLettersHeld([]suggestionPieceBack{{suggestionLetter: letter}}, back.row.ID)
		}
	}
	for _, text := range back.Texts {
		held(text.Text)
	}
	for _, block := range back.Gone {
		if back.Joined == nil || block.ID != back.Joined.gone() {
			held(block.Text)
		}
	}
	if before == back.letters && back.lost == 0 || len(facts.Removed) > 0 || back.row.BlockID == "" {
		return nil
	}
	if cell, _ := suggestionCellOf(facts.Field); cell > 0 {
		spans, _, err := suggestionCellSpans(app, &commentCaptionMarks{pageID: room, readOnly: true}, back.row.BlockID, cell)
		if err != nil {
			return err
		}
		text := suggestionCellDocument(spans).GetText(suggestionCellRoot)
		facts.revise(back.row.ID, suggestionTexts(text), suggestionReplacementWordsOf(text), nil)
		return nil
	}
	document, err := readPageTextDocument(app, room)
	if err != nil {
		return err
	}
	root := ygoBlockTextRootPrefix + back.row.BlockID
	texts, lines, err := suggestionThreadTexts(app, room, document, root,
		func(string) string { return back.row.BlockID }, []string{back.row.ID})
	if err != nil {
		return err
	}
	facts.revise(back.row.ID, texts, suggestionReplacementWordsOf(document.GetText(root)), lines)
	facts.Blocks = max(facts.Blocks-back.lost, 0)
	return nil
}
