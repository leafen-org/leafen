package app

import (
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A suggestion whose words another one's settling takes all of — the words
// it suggested away, shared by a replacement typed over them
// (page_suggestion_shared.go), gone as that replacement is accepted — is
// withdrawn, as one whose own words are all taken back is
// (saveSuggestionThreads): a first person's "삭제: “quebec”" in a paragraph
// and "삭제: “bravo”" in a table's cell leave their margin cards and the
// bar's open discussions once the second person's replacement over the
// struck words is accepted, the paragraph's the discussions side view too,
// with no resolved mark.
// Before, it stayed open with a card for words no longer there. A
// suggestion of new blocks or a break stays for them, as one with no text
// left does.

// suggestionsSharingWords are the other suggestions holding words a
// suggestion's runs hold with it: those sharing its words suggested away,
// and the one whose words it shares.
func suggestionsSharingWords(runs []suggestionTextRun, suggestionID string) []string {
	ids := []string{}
	for _, run := range runs {
		held := run.suggestionIDsOf()
		if len(held) < 2 || !slices.Contains(held, suggestionID) {
			continue
		}
		for _, id := range held {
			if id != suggestionID && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// withdrawEmptiedSuggestions withdraws those of the suggestions that shared
// words with a settled one (sharing) whose thread is on the same block's
// text or cell (field) and that hold no words there now (texts), and answers
// which it withdrew.
func withdrawEmptiedSuggestions(
	app core.App, authorization commentAuthorization, room string, settled storedComment, field string,
	sharing []string, texts map[string]suggestionWords,
) ([]suggestionPastThread, error) {
	withdrawn := []suggestionPastThread{}
	now := time.Now().UTC()
	for _, id := range sharing {
		if texts[id].text != "" {
			continue
		}
		row, err := loadCommentForTarget(app, authorization.Target, id)
		if errors.Is(err, errCommentNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		body, isSuggestion := pageSuggestionThread(row)
		if !isSuggestion || row.Resolved || body.Suggestion.State != "" || body.Suggestion.Field != field {
			continue
		}
		if len(body.Suggestion.Removed)+len(body.Suggestion.Struck) > 1 {
			// A removal of more than the settled words' block stays for the rest.
			if takes, err := suggestionRemovalTakes(app, room, id, body.Suggestion); err != nil {
				return nil, err
			} else if takes {
				continue
			}
		} else if row.BlockID != settled.BlockID {
			continue
		}
		blocks, err := pageHasSuggestedBlocks(app, room, id)
		if err != nil {
			return nil, err
		}
		split, err := pageHasSplitSuggestion(app, room, id)
		if err != nil {
			return nil, err
		} else if blocks || split {
			continue
		}
		body.Suggestion.State = suggestionStateWithdrawn
		if row, err = rewriteSuggestionThread(app, row, body, now); err != nil {
			return nil, err
		}
		withdrawn = append(withdrawn, suggestionPastThread{ID: id, Revision: row.Revision})
	}
	return withdrawn, nil
}
