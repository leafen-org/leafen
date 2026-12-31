package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A discussion that lost what it was left on — its block deleted, or none of
// the words it was left on still carrying its mark (a write that left its
// <span discussion-urls> out, words typed over) — stays among the page's
// open discussions, its words no longer quoted and no card beside the text,
// the discussions side view showing the thread under a line saying its
// original is deleted in place of its words (a span left out of a
// replace_content through the public API leaves the words unmarked, no card
// in the margin), as the public API says of it (original_content_deleted,
// notionCommentOriginals.deleted — the same rule here). MCP's get-comments
// leaves such a discussion out of its list (mcp_discussion_places.go). The screen reads it on each
// discussion's first comment (originalGone).
//
// One on words whose mark stands in another block now has not lost them on
// the screen: it stands by the first block in the page that holds its mark,
// (a line holding a discussion's words joined into the line above with
// Backspace at its start, its block gone, keeps its words' mark, the card
// standing on beside the joined line, after the page is opened again too,
// and the discussions side view quoting its words). The public API still
// names the block it was left on and says its original is deleted, which
// its list here keeps. Before, the screen let
// the card go though the words and their mark stood in the joined line.

// attachCommentListDetails sets a listed page's or database page's comment
// records' details (attachCommentDetails), and on each discussion's first
// comment whether it lost what it was left on (commentListOriginals); rows
// are the records' stored comments, in the same order. Each quote reads as
// the reader (actorID) reads its words.
func attachCommentListDetails(app core.App, actorID string, rows []storedComment, records []commentRecord) error {
	originals, err := commentListOriginals(app, rows, records)
	if err != nil {
		return err
	}
	// Each quote as its reader reads its words (comment_quote_readers.go).
	if err := originals.quotesAsRead(app, actorID, records); err != nil {
		return err
	}
	return attachCommentDetails(app, actorID, records)
}

// answeredAsListed is the answer of a change to a comment on target that
// ended with err: as it is when the change failed, else with its comment
// read as the list reads it (answerCommentAsListed).
func answeredAsListed(
	app core.App, actorID string, target nativeCommentTarget, response commentMutationResponse, err error,
) (commentMutationResponse, error) {
	if err != nil {
		return response, err
	}
	return response, answerCommentAsListed(app, actorID, target, &response.Comment)
}

// answerCommentAsListed sets on a comment answered for a change (record, on
// target), once the change is committed, what the list reads of it from its
// page's text as attachCommentListDetails does: whether its discussion lost
// what it was left on, the block its words stand in now, and its quote and
// its words as the reader (actorID) reads them. The app puts it in its list in place of
// the one listed. The change sets within its write what it wrote
// (attachCommentDetail: reactions, the reader's state of the thread); the
// page's text is read here, in a read snapshot of its own, so the write
// holds the one write connection for its own rows, whatever the page's size.
// A change sent again answers with its receipt's comment, kept as stored,
// read here the same way.
func answerCommentAsListed(app core.App, actorID string, target nativeCommentTarget, record *commentRecord) error {
	row := storedComment{
		ID: record.ID, WorkspaceID: record.WorkspaceID, PageID: target.StoragePageID,
		TargetKind: target.Kind, TargetID: target.ID, BlockID: record.BlockID,
		ParentID: record.ParentID, AuthorID: record.AuthorID, BodyJSON: string(record.Body),
	}
	records := []commentRecord{*record}
	err := runReadSnapshot(context.Background(), app, func(txApp core.App) error {
		originals, err := commentListOriginals(txApp, []storedComment{row}, records)
		if err != nil {
			return err
		}
		return originals.quotesAsRead(txApp, actorID, records)
	})
	commentsAsRead(app, actorID, records)
	if err == nil {
		*record = records[0]
	}
	return err
}

// commentListOriginals sets on each discussion's first comment among the
// records whether it lost what it was left on; rows are the records' stored
// comments, in the same order. A discussion whose words stand in another
// block is listed there, its replies with it.
func commentListOriginals(app core.App, rows []storedComment, records []commentRecord) (*notionCommentOriginals, error) {
	originals := &notionCommentOriginals{}
	if err := originals.list(app, rows, records); err != nil {
		return nil, err
	}
	return originals, nil
}

// list is commentListOriginals with the pages' texts read so far.
func (originals *notionCommentOriginals) list(app core.App, rows []storedComment, records []commentRecord) error {
	lost := map[string]int{}
	for index, row := range rows {
		if row.ParentID != "" || index >= len(records) {
			continue
		}
		// A suggested edit marks its words its own way and settles there.
		if body := (suggestionThreadBody{}); json.Unmarshal([]byte(row.BodyJSON), &body) == nil && body.Suggestion.Kind != "" {
			continue
		}
		gone, err := originals.deleted(app, row)
		if err != nil {
			return err
		}
		records[index].OriginalGone = gone
		if gone {
			lost[row.ID] = index
		}
	}
	moved, err := originals.wordsStandingElsewhere(app, rows, records, lost)
	if err != nil {
		return err
	}
	if len(moved) > 0 {
		for index, row := range rows {
			if block, found := moved[row.ID]; found && index < len(records) {
				records[index].BlockID, records[index].OriginalGone = block, false
			} else if block, found := moved[row.ParentID]; found && row.ParentID != "" && index < len(records) {
				records[index].BlockID = block
			}
		}
	}
	return nil
}

// wordsStandingElsewhere are the first blocks, in the page's order, holding
// the marks of the discussions on words that lost the places they were left
// on (lost, their records' indexes by ID), by their first comments' IDs. It
// reads the page's text as the open room holds it, as deleted does: what is
// stored can still hold a mark just taken out.
func (originals *notionCommentOriginals) wordsStandingElsewhere(
	app core.App, rows []storedComment, records []commentRecord, lost map[string]int,
) (map[string]string, error) {
	rooms := map[string]map[string]bool{}
	for id, index := range lost {
		anchor := commentQuoteAnchor{}
		if json.Unmarshal(records[index].Body, &anchor) != nil || !anchor.onWords() {
			continue
		}
		if rooms[rows[index].TargetID] == nil {
			rooms[rows[index].TargetID] = map[string]bool{}
		}
		rooms[rows[index].TargetID][id] = true
	}
	moved := map[string]string{}
	for room, threads := range rooms {
		document, err := originals.text(app, room)
		if err != nil {
			return nil, err
		}
		ids := []string{}
		if err := app.DB().NewQuery(`
			SELECT [[id]] FROM {{leafen_blocks}} INDEXED BY [[idx_leafen_blocks_search_projection]]
			WHERE [[page_id]]={:pageId} AND ` + blockStandsSQL("") + `
		`).Bind(dbx.Params{"pageId": room}).Column(&ids); err != nil {
			return nil, err
		}
		marking := map[string][]string{}
		holding := []string{}
		for _, id := range ids {
			for _, part := range document.GetText(ygoBlockTextRootPrefix + id).ToDelta() {
				listed, _ := part.Attributes["commentId"].(string)
				for _, thread := range strings.Fields(listed) {
					if threads[thread] && !slices.Contains(marking[thread], id) {
						marking[thread] = append(marking[thread], id)
						holding = append(holding, id)
					}
				}
			}
		}
		if len(holding) == 0 {
			continue
		}
		for _, id := range mcpBlocksInReadingOrder(app, room, uniqueStrings(holding)) {
			for thread, blocks := range marking {
				if _, placed := moved[thread]; !placed && slices.Contains(blocks, id) {
					moved[thread] = id
				}
			}
		}
	}
	return moved, nil
}

// text is a page's or a database page's (room) collaborative text as its
// open room holds it, read once for the answer.
func (originals *notionCommentOriginals) text(app core.App, room string) (*crdt.Doc, error) {
	if document := originals.documents[room]; document != nil {
		return document, nil
	}
	document, err := readPageTextDocument(app, room)
	if err != nil {
		return nil, err
	}
	if originals.documents == nil {
		originals.documents = map[string]*crdt.Doc{}
	}
	originals.documents[room] = document
	return document, nil
}
