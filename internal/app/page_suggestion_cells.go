package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A simple table's cell takes suggested edits as a block's text does: "zz"
// typed at a cell's end while suggesting stands blue in the cell with a
// card "추가: “zz”" beside it, two letters Backspace took stand struck with
// "삭제: “ho”", accepting and rejecting settle them in the cell, and the
// public API reads the cells as they stand. A cell's words are its row's
// content, not the page's collaborative text, so a suggestion there is made
// on a text read from the cell's runs with the steps a block's text takes
// (page_suggestion_text.go), and the runs they leave are written back into
// the row as the server writes a thread's mark there
// (comment_caption_anchors.go). The thread is the row's, its facts naming
// the cell (Field) as a comment on a cell's words names it in its quote
// (comment_table_cell_anchors.go). Words typed over a cell's words go in
// after them struck, where a block's text takes them before ("delta" typed
// over a cell's "bravo" reads struck "bravo" then "delta", the caret after
// it, while "sierra" over a paragraph's "romeo" on the same page reads
// "sierra" then struck "romeo").

// suggestionCellRoot names a cell's text read to suggest in it.
const suggestionCellRoot = "cell"

// suggestionCellOf reads a suggestion's field: 0 for a block's own text, a
// table row's cell from 1, and false for anything else.
func suggestionCellOf(field string) (int, bool) {
	if field == "" {
		return 0, true
	}
	caption, cell, named := commentQuoteFieldPlace(field)
	return cell, named && !caption && cell > 0
}

// suggestionCellProblem is what a suggestion's field asks that it can't
// take, or "".
func suggestionCellProblem(input suggestionCreateInput) string {
	cell, named := suggestionCellOf(input.Field)
	switch {
	case !named:
		return `field is "cell:<n>", a table row's cell counting from 0, or left out for the block's own text`
	case cell > 0 && (input.NewBlockID != "" || input.Kind != textSuggestionInsert && input.Kind != textSuggestionDelete &&
		input.Kind != textSuggestionReplace && input.Kind != textSuggestionFormat && input.Kind != textSuggestionWithdraw):
		return "a table cell takes suggestions of its words: insert, delete, replace, format, or withdraw over offset and length"
	}
	return ""
}

// validGraphCellSuggestionMark checks a cell span's suggestion as a block's
// text keeps one: its kind and thread, a formatting suggestion's formatting
// before it as an object, and the threads that share its words suggested
// away (validGraphCellSuggestionSharers); none is valid too.
func validGraphCellSuggestionMark(span graphTextSpan) bool {
	if span.Suggestion == "" && span.SuggestionID == "" && span.SuggestionBefore == "" && span.SuggestionAlso == "" {
		return true
	}
	before := map[string]any{}
	switch {
	case span.Suggestion != textSuggestionInsert && span.Suggestion != textSuggestionDelete && span.Suggestion != textSuggestionFormat,
		!validCommentIdentifier(span.SuggestionID), !validGraphCellSuggestionSharers(span):
		return false
	case span.SuggestionBefore != "":
		return span.Suggestion == textSuggestionFormat && json.Unmarshal([]byte(span.SuggestionBefore), &before) == nil
	}
	return true
}

// validGraphCellSuggestionSharers checks the other threads a cell span's
// words suggested away are shared with (page_suggestion_shared.go): words
// suggested away only, each thread once, apart from the span's own, one
// space between them.
func validGraphCellSuggestionSharers(span graphTextSpan) bool {
	sharers := strings.Fields(span.SuggestionAlso)
	if span.SuggestionAlso == "" {
		return true
	} else if span.Suggestion != textSuggestionDelete || strings.Join(sharers, " ") != span.SuggestionAlso {
		return false
	}
	for index, id := range sharers {
		if !validCommentIdentifier(id) || id == span.SuggestionID || slices.Contains(sharers[:index], id) {
			return false
		}
	}
	return true
}

// suggestionCellSpans are a table row's spans in one cell (from 1), with
// whether the page holds the row and the row that cell.
func suggestionCellSpans(app core.App, cells *commentCaptionMarks, rowID string, cell int) ([]graphTextSpan, bool, error) {
	runs, entry, found, err := cells.fieldRuns(app, rowID, cell)
	if err != nil || !found || entry.Type != graphBlockTypeTableRow {
		return nil, false, err
	}
	if listed, _ := entry.Content["cells"].([]any); cell > len(listed) {
		return nil, false, nil
	}
	spans := []graphTextSpan{}
	if encoded, err := json.Marshal(runs); err != nil || json.Unmarshal(encoded, &spans) != nil {
		return nil, false, failedBecause(errCommentFailed, err)
	}
	return spans, true, nil
}

// suggestionCellDocument is a text of a cell's spans to suggest in.
func suggestionCellDocument(spans []graphTextSpan) *crdt.Doc {
	document := crdt.New()
	document.Transact(func(transaction *crdt.Transaction) {
		insertGraphTextSpans(transaction, transaction.GetText(suggestionCellRoot), spans, nil)
	})
	return document
}

// writeSuggestionCell writes a cell's text back into its row, the person's
// edit of the page as a block's suggested text is (storePageSuggestionText).
func writeSuggestionCell(
	ctx context.Context, app core.App, cells *commentCaptionMarks, authorization commentAuthorization,
	actorID, requestID, rowID string, cell int, text *crdt.YText,
) error {
	runs := []any{}
	if encoded, err := json.Marshal(graphTextSpansFromYText(text)); err != nil || json.Unmarshal(encoded, &runs) != nil {
		return failedBecause(errCommentFailed, err)
	}
	if err := cells.write(app, authorization, actorID, "suggestion:"+requestID, []commentCaptionChange{{
		blockID: rowID, cell: cell, runs: func([]map[string]any) ([]any, bool) { return runs, true },
	}}); err != nil {
		return err
	}
	if authorization.Target.Kind == commentTargetDatabaseRow {
		return nil
	}
	pageID, workspace := authorization.Target.ID, authorization.Page.Workspace
	if err := setPageLastEditorByID(ctx, app, pageID, actorID); err != nil {
		return err
	}
	return recordNotionAdminLegalHoldPageInteraction(app, pageEditedInteraction(
		"suggestion", pageID+"\x00"+actorID+"\x00"+requestID, workspace.Organization.OrganizationID,
		workspace.WorkspaceID, pageID, actorID, time.Now().UTC().UnixMilli(),
	))
}

// checkSuggestionCellRow checks that a suggestion's block is a table row on its page.
func checkSuggestionCellRow(app core.App, authorization commentAuthorization, blockID string) error {
	var blockType string
	err := app.DB().NewQuery(`
		SELECT [[type]] FROM {{leafen_blocks}}
		WHERE [[id]]={:id} AND [[workspace_id]]={:workspaceId} AND [[page_id]]={:pageId}
	`).Bind(dbx.Params{
		"id": blockID, "workspaceId": authorization.Page.Workspace.WorkspaceID, "pageId": authorization.Target.ID,
	}).Row(&blockType)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return errCommentBlockScope
	case err != nil:
		return err
	case blockType != graphBlockTypeTableRow:
		return commentInvalid("field names a table cell: blockId is a table row")
	}
	return nil
}

// createCellSuggestion suggests an edit of a table row's cell (from 1): its
// words as the cell holds them now are expectedText, and the person's own
// open suggestion there of the kind grows, as in a block's text.
func (p *pocketBaseYgoPersistence) createCellSuggestion(
	actorID string, surface suggestionSurface, input suggestionCreateInput, cell int, marks crdt.Attributes, hash string,
) (commentMutationResponse, error) {
	inserting := input.Kind == textSuggestionInsert || input.Kind == textSuggestionReplace
	start, end := input.Offset, input.Offset+input.Length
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
		if err := checkSuggestionCellRow(txApp, authorization, input.BlockID); err != nil {
			return err
		}
		if inserting {
			if err := enforceOrganizationDLPContent(
				txApp, authorization.Page.Workspace.Organization.OrganizationID, input.Text,
			); err != nil {
				return err
			}
		}
		cells := &commentCaptionMarks{pageID: surface.Room}
		spans, found, err := suggestionCellSpans(txApp, cells, input.BlockID, cell)
		if err != nil {
			return err
		} else if !found {
			return commentInvalid("the table row has no cell %d (field counts from 0)", cell-1)
		}
		document := suggestionCellDocument(spans)
		read := suggestionTextRead(document.GetText(suggestionCellRoot), input.ExpectedText, readerCloser(txApp, actorID))
		if current := read.text(); current != input.ExpectedText {
			return &suggestionTextChanged{current: current, cell: true}
		}
		start, end := read.at[start], read.at[end]
		runs := suggestionTextRuns(document.GetText(suggestionCellRoot))
		// An insert goes on with a replacement whose new words are still to come (page_suggestion_cell_kept.go).
		goingOn := ""
		if input.Kind == textSuggestionInsert {
			goingOn = cellReplacementGoingOn(runs, start)
		}
		threads, err := suggestionThreadsNear(txApp, authorization.Target, runs, start, end, goingOn)
		if err != nil {
			return err
		}
		// The person's own open suggestion of the kind in this cell grows.
		own := func(id, kind string) bool {
			body, isSuggestion := pageSuggestionThread(threads[id])
			kindOf := body.Suggestion.Kind == kind || kind == textSuggestionInsert && body.Suggestion.Kind == textSuggestionReplace
			return isSuggestion && kindOf && body.Suggestion.State == "" && !threads[id].Resolved &&
				threads[id].AuthorID == actorID && threads[id].BlockID == input.BlockID && body.Suggestion.Field == input.Field
		}
		edit := suggestionEdit{}
		document.Transact(func(transaction *crdt.Transaction) {
			text := transaction.GetText(suggestionCellRoot)
			switch input.Kind {
			case textSuggestionInsert:
				edit = suggestInsert(transaction, text, runs, start, input.Text, marks, input.ID, goingOn, own)
			case textSuggestionDelete:
				edit = suggestDelete(transaction, text, runs, start, end, input.ID, own)
			case textSuggestionReplace:
				// One character typed (not pasted) over words holding it keeps the first (page_suggestion_cell_kept.go).
				if keptStart, keptEnd, kept := suggestionKeptCharacter(runs, start, end, input.Text); kept && !input.Pasted {
					edit = suggestKeptReplace(transaction, text, runs, start, end, keptStart, keptEnd, input.ID, own)
				} else {
					edit = suggestReplace(transaction, text, runs, start, end, input.Text, marks, input.ID, "", own, true)
				}
			case textSuggestionWithdraw:
				edit = withdrawSuggested(transaction, text, runs, start, end, own)
			default:
				edit = suggestFormat(transaction, text, runs, start, end, marks, input.ID, own)
			}
		})
		if !edit.Changed && len(edit.Revised) == 0 {
			return commentInvalid("the suggestion changes nothing: the text at offset and length is already as it suggests")
		}
		text := document.GetText(suggestionCellRoot)
		if err := writeSuggestionCell(ctx, txApp, cells, authorization, actorID, input.RequestID, input.BlockID, cell, text); err != nil {
			return err
		}
		thread, err := saveSuggestionThreads(
			txApp, authorization, actorID, input, edit, threads, suggestionTexts(text), suggestionReplacementWordsOf(text), nil,
		)
		if err != nil {
			return err
		}
		return answerSuggestionThread(txApp, authorization, actorID, thread.ID, input.RequestID, hash, &response)
	})
	return response, err
}

// settleSuggestionWords accepts or rejects a suggestion's words where they
// stand: in its block's text, or in the table cell its facts name; another
// suggestion left with no words there is withdrawn (page_suggestion_emptied.go).
// What it changes is kept (past).
func settleSuggestionWords(
	ctx context.Context, app core.App, authorization commentAuthorization, actorID, requestID, room string,
	row storedComment, body suggestionThreadBody, past *suggestionPast,
) error {
	if row.BlockID == "" {
		return nil
	}
	if cell, _ := suggestionCellOf(body.Suggestion.Field); cell > 0 {
		cells := &commentCaptionMarks{pageID: room}
		spans, found, err := suggestionCellSpans(app, cells, row.BlockID, cell)
		if err != nil || !found {
			return err
		}
		document := suggestionCellDocument(spans)
		runs := suggestionTextRuns(document.GetText(suggestionCellRoot))
		past.Texts = []suggestionPastText{{BlockID: row.BlockID, Cell: cell, Text: document.GetText(suggestionCellRoot).ToDelta()}}
		document.Transact(func(transaction *crdt.Transaction) {
			settleSuggestion(transaction, transaction.GetText(suggestionCellRoot), runs, row.ID, past.Accepted)
		})
		text := document.GetText(suggestionCellRoot)
		if err := writeSuggestionCell(ctx, app, cells, authorization, actorID, requestID, row.BlockID, cell, text); err != nil {
			return err
		}
		past.Withdrawn, err = withdrawEmptiedSuggestions(app, authorization, room, row, body.Suggestion.Field,
			suggestionsSharingWords(runs, row.ID), suggestionTexts(text))
		return err
	}
	document, err := loadPageTextDocument(app, room)
	if err != nil {
		return err
	}
	root := ygoBlockTextRootPrefix + row.BlockID
	runs := suggestionTextRuns(document.GetText(root))
	past.keepText(document, row.BlockID)
	update, changes := transactPageText(document, func(transaction *crdt.Transaction) {
		settleSuggestion(transaction, transaction.GetText(root), runs, row.ID, past.Accepted)
	})
	if err := storePageSuggestionText(ctx, app, authorization, actorID, requestID, update, changes); err != nil {
		return err
	}
	past.Withdrawn, err = withdrawEmptiedSuggestions(app, authorization, room, row, body.Suggestion.Field,
		suggestionsSharingWords(runs, row.ID), suggestionTexts(document.GetText(root)))
	return err
}

// cellSpans are the words of the block a suggested edit is in as it reads
// them: its text, or the table cell its threads are in.
func (edit mcpSuggestedEdit) cellSpans(app core.App, document *crdt.Doc, blockID string) []graphTextSpan {
	if edit.cell > 0 && blockID == edit.blockID {
		// dropped read: an edit's cell unread reads as having no words, as a block's missing text does
		spans, _, _ := suggestionCellSpans(app, &commentCaptionMarks{pageID: edit.pageID, readOnly: true}, blockID, edit.cell)
		return spans
	}
	return graphTextSpansFromYText(document.GetText(ygoBlockTextRootPrefix + blockID))
}

// suggestionThreadCell is the table cell (from 1) a suggestion thread's
// facts name, 0 for none.
func suggestionThreadCell(bodyJSON []byte) int {
	body := suggestionThreadBody{}
	if json.Unmarshal(bodyJSON, &body) != nil {
		return 0
	}
	cell, _ := suggestionCellOf(body.Suggestion.Field)
	return cell
}

// mcpSuggestionCellPlace is old_text's place in a table row's cell, found as
// a comment's selection there is (mcp_tool_comment_selection_cells.go): the
// cell's words read as a paragraph's line, which old_text doesn't start as
// a block's line does.
func mcpSuggestionCellPlace(app core.App, pageID string, found mcpSelectionTextPlace) mcpSuggestionPlace {
	edit := mcpSuggestedEdit{pageID: pageID, blockID: found.blockID, cell: found.cell}
	text := suggestionCellDocument(edit.cellSpans(app, nil, found.blockID)).GetText(suggestionCellRoot)
	return mcpSuggestionPlace{BlockID: found.blockID, Type: graphBlockTypeParagraph, Text: text.ToString(), Runs: suggestionTextRuns(text),
		Offset: found.marked.start, Length: found.marked.end - found.marked.start, Cell: found.cell,
		Opens: found.edges.opens, Closes: found.edges.closes}
}

// graphItemsAsTheyStand are a page's content graph items as the page
// stands: without its suggested blocks (graphItemsWithoutSuggestedBlocks),
// and its table rows' cells without suggested words, words suggested away
// kept and formatting as it was, as a block's text reads as it stands.
func graphItemsAsTheyStand(items []graphReadItem) []graphReadItem {
	items = graphItemsWithoutSuggestedBlocks(items)
	var standing []graphReadItem
	for index, item := range items {
		content, _ := item.Value["content"].(map[string]any)
		if kind, _ := item.Value["type"].(string); item.Kind != graphReadKindBlock || kind != graphBlockTypeTableRow {
			continue
		}
		cells, changed := graphTableCellsAsTheyStand(content["cells"])
		if !changed {
			continue
		}
		if standing == nil {
			standing = slices.Clone(items)
		}
		value, kept := maps.Clone(item.Value), maps.Clone(content)
		kept["cells"], value["content"] = cells, kept
		standing[index] = graphReadItem{Kind: item.Kind, Value: value}
	}
	if standing == nil {
		return items
	}
	return standing
}

// graphTableCellsAsTheyStand are a table row's cells as they stand, and
// whether any held a suggestion.
func graphTableCellsAsTheyStand(raw any) ([]any, bool) {
	cells, _ := raw.([]any)
	encoded, err := json.Marshal(cells)
	read := [][]graphTextSpan{}
	if err != nil || json.Unmarshal(encoded, &read) != nil {
		return cells, false
	}
	changed := false
	for index, spans := range read {
		if slices.ContainsFunc(spans, func(span graphTextSpan) bool { return span.SuggestionID != "" || span.Suggestion != "" }) {
			read[index], changed = graphTextSpansAsTheyStand(spans, false), true
		}
	}
	if !changed {
		return cells, false
	}
	standing := []any{}
	if encoded, err := json.Marshal(read); err != nil || json.Unmarshal(encoded, &standing) != nil {
		return cells, false
	}
	return standing, true
}
