package app

import (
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
// as Notion's screen shows one (seen 2026-11-27, a span left out of a
// replace_content through the public API: the words unmarked, no card in the
// margin, and in the discussions side view the thread under a line saying
// its original is deleted in place of its words) and as its public API says
// of it (original_content_deleted, notionCommentOriginals.deleted — the
// same rule here). Notion's MCP get-comments leaves such a discussion out of
// its list (mcp_discussion_places.go). The screen reads it on each
// discussion's first comment (originalGone).
//
// One on words whose mark stands in another block now has not lost them on
// the screen: it stands by the first block in the page that holds its mark,
// as Notion's screen keeps it (seen 2026-12-02 in Chrome at 1440 dark, two
// pages in two tabs at different times: a line holding a discussion's words
// joined into the line above with Backspace at its start, its block gone —
// the words kept their mark, the card stood on beside the joined line, after
// the page was opened again too, and the discussions side view quoted its
// words). Notion's public API still names the block it was left on and says
// its original is deleted, which its list here keeps. Before, the screen let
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

// attachAnsweredCommentDetail sets the details of a comment answered for a
// change (its stored row) as attachCommentListDetails sets a listed one's:
// the app puts it in its list in place of the one listed.
func attachAnsweredCommentDetail(app core.App, actorID string, row storedComment, record *commentRecord) error {
	records := []commentRecord{*record}
	if err := attachCommentListDetails(app, actorID, []storedComment{row}, records); err != nil {
		return err
	}
	*record = records[0]
	return nil
}

// commentListOriginals sets on each discussion's first comment among the
// records whether it lost what it was left on; rows are the records' stored
// comments, in the same order. A discussion whose words stand in another
// block is listed there, its replies with it.
func commentListOriginals(app core.App, rows []storedComment, records []commentRecord) (*notionCommentOriginals, error) {
	originals := &notionCommentOriginals{}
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
			return nil, err
		}
		records[index].OriginalGone = gone
		if gone {
			lost[row.ID] = index
		}
	}
	moved, err := originals.wordsStandingElsewhere(app, rows, records, lost)
	if err != nil {
		return nil, err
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
	return originals, nil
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
