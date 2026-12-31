package app

import (
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 917 writes where the page and database mentions in a quote lie
// (comment_quote_mentions.go) on each discussion's first comment left on
// words before Leafen kept them as it marks a thread's words: the mentions
// among the words its mark stands on in its page's text, captions and table
// cells now — in the block it was left on, or the first block of its page
// that holds its mark (comment_original_gone.go) — an empty list for a quote
// with none. A suggested edit's is left as it is, and so is one whose words
// no text of its page carries: nothing tells any more where its mentions
// were, and it reads to its writer alone (comment_quote_readers.go).
//
// It only adds Leafen's own part of the body, which a build before it never
// reads, so going back needs nothing undone; to take the parts off again,
// json_remove(body_json, '$.quoteMentions') on the first comments that hold
// one, and the step's log line counts them.

// keepStandingQuoteMentions is the step: page by page, so one page's text is
// read once and let go before the next.
func keepStandingQuoteMentions(app core.App) error {
	rows := []storedComment{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[workspace_id]],[[page_id]],[[target_kind]],[[target_id]],
			[[block_id]],[[parent_id]],[[author_id]],
			[[body_json]],[[notion_discussion_id]],[[resolved]],[[revision]],
			[[created_at]],[[updated_at]],[[edited_at]]
		FROM {{leafen_comments}}
		WHERE [[parent_id]] = '' AND [[block_id]] <> '' AND json_valid([[body_json]])
			AND json_type([[body_json]], '$.quote') = 'text' AND json_type([[body_json]], '$.quoteStart') IS NOT NULL
			AND json_type([[body_json]], '$.quoteMentions') IS NULL
		ORDER BY [[target_kind]], [[target_id]], [[created_at]], [[id]]
	`).All(&rows); err != nil {
		return err
	}
	kept := 0
	for start := 0; start < len(rows); {
		end := start + 1
		for end < len(rows) && rows[end].TargetKind == rows[start].TargetKind && rows[end].TargetID == rows[start].TargetID {
			end++
		}
		done, err := keepPageQuoteMentions(app, rows[start:end])
		if err != nil {
			return err
		}
		kept += done
		start = end
	}
	if kept > 0 {
		app.Logger().Info("where the mentions in discussions' quotes lie kept on their first comments", "discussions", kept)
	}
	return nil
}

// keepPageQuoteMentions keeps them for one page's discussions (rows), and
// says for how many.
func keepPageQuoteMentions(app core.App, rows []storedComment) (int, error) {
	records := make([]commentRecord, 0, len(rows))
	for _, row := range rows {
		record, err := renderComment(row)
		if err != nil {
			return 0, err
		}
		records = append(records, record)
	}
	originals, err := commentListOriginals(app, rows, records)
	if err != nil {
		return 0, err
	}
	kept := 0
	for _, record := range records {
		if record.OriginalGone {
			continue
		}
		if body := (suggestionThreadBody{}); json.Unmarshal(record.Body, &body) == nil && body.Suggestion.Kind != "" {
			continue
		}
		anchor, mentions, err := originals.quoteMentions(app, record.PageID, record)
		if err != nil {
			return kept, err
		}
		if !anchor.onWords() {
			continue
		}
		if err := keepCommentQuoteMentions(app, record.ID, mentions, nil); err != nil {
			return kept, err
		}
		kept++
	}
	return kept, nil
}

// validateStandingQuoteMentions checks the tables the step reads and writes.
func validateStandingQuoteMentions(app core.App) error {
	for _, table := range []string{"leafen_comments", "leafen_ygo_updates", "leafen_blocks"} {
		if !app.HasTable(table) {
			return fmt.Errorf("mentions in discussions' quotes: the table %s is missing", table)
		}
	}
	return nil
}
