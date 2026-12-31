package app

import (
	"context"
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 914 marks the words of the discussions left, before a quote was
// matched as its writer reads it (comment_text_anchor_readers.go), on words
// chosen around a page or database mention closed to their writer: the quote
// held the mention's marks, the room's text its title, and the thread was
// kept without its mark — nowhere on the page, and read as left on words
// taken out since. A first comment whose quote holds such marks, that is no
// suggested edit, whose thread no words of its page carry (as the screen
// reads it lost, comment_original_gone.go), and whose places' words are the
// words its quote names now (commentQuoteStands) takes its mark as a new
// thread's does: by its writer, as no edit, kept in its page's history as
// their comment mark. Any other stays as it is: one whose words were changed
// or taken out since names no words where it was left.
//
// Nothing else changes, so going back to a build before it needs nothing
// undone: that build reads such a mark as any thread's, its words underlined
// and its card beside them. To take the marks off again, each thread the
// step marked has its id taken out of its words' commentId; the page history
// holds each as its writer's comment mark at the step's time, and the step's
// log line counts them.

// closedMentionQuoteFilter finds a stored quote's closed and missing mention
// marks as body_json may keep them: the characters, or JSON's escapes.
const closedMentionQuoteFilter = `(instr([[body_json]], char(57344)) > 0 OR instr([[body_json]], char(57345)) > 0
	OR instr(lower([[body_json]]), '') > 0 OR instr(lower([[body_json]]), '') > 0)`

func anchorClosedMentionQuotes(app core.App) error {
	rows := []storedComment{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[workspace_id]],[[page_id]],[[target_kind]],[[target_id]],
			[[block_id]],[[parent_id]],[[author_id]],
			[[body_json]],[[notion_discussion_id]],[[resolved]],[[revision]],
			[[created_at]],[[updated_at]],[[edited_at]]
		FROM {{leafen_comments}}
		WHERE [[parent_id]] = '' AND [[block_id]] <> '' AND ` + closedMentionQuoteFilter + `
		ORDER BY [[created_at]], [[id]]
	`).All(&rows); err != nil {
		return err
	}
	marked := 0
	for _, row := range rows {
		done, err := anchorClosedMentionQuote(app, row)
		if err != nil {
			return err
		}
		if done {
			marked++
		}
	}
	if marked > 0 {
		app.Logger().Info("discussions kept without their marks around a closed mention marked on their words", "discussions", marked)
	}
	return nil
}

// anchorClosedMentionQuote marks one such thread's words, true when it did.
func anchorClosedMentionQuote(app core.App, row storedComment) (bool, error) {
	anchor := commentQuoteAnchor{}
	if json.Unmarshal([]byte(row.BodyJSON), &anchor) != nil || !anchor.onWords() {
		return false, nil
	}
	if body := (suggestionThreadBody{}); json.Unmarshal([]byte(row.BodyJSON), &body) == nil && body.Suggestion.Kind != "" {
		return false, nil
	}
	places := anchor.textPlaces(row.BlockID)
	quote := commentQuoteWords(anchor.Quote)
	if len(places) == 0 || quote == "" {
		return false, nil
	}
	// Lost as the screen reads it: its places carry no mark, nor does any other block of its page.
	originals := &notionCommentOriginals{}
	lost, err := originals.deleted(app, row)
	if err != nil || !lost {
		return false, err
	}
	records := []commentRecord{{ID: row.ID, Body: json.RawMessage(row.BodyJSON)}}
	elsewhere, err := originals.wordsStandingElsewhere(app, []storedComment{row}, records, map[string]int{row.ID: 0})
	if err != nil || elsewhere[row.ID] != "" {
		return false, err
	}
	authorization := commentAuthorization{Target: nativeCommentTarget{Kind: row.TargetKind, ID: row.TargetID, StoragePageID: row.PageID}}
	return markCommentWords(context.Background(), app, authorization, row.AuthorID, row.ID, places, quote)
}

// validateClosedMentionQuoteAnchors checks the tables the step reads and
// writes; the marks it makes are text the page's own checks read.
func validateClosedMentionQuoteAnchors(app core.App) error {
	for _, table := range []string{"leafen_comments", "leafen_ygo_updates", "leafen_blocks"} {
		if !app.HasTable(table) {
			return fmt.Errorf("discussions around a closed mention: the table %s is missing", table)
		}
	}
	return nil
}
