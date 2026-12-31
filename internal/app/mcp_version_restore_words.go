package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an agent's restore of a page says beside the page itself, before it is
// done and after: what the page turns into, and the sub-pages made since that
// go to the trash (page_history_version_held.go) and the version's own that
// have moved elsewhere (page_history_restore_sub_pages.go), and how much it
// left as it is (page_history_restore_stays.go), as the restore's own window
// and page say them, so its person hears of them too.

// mcpPageRestoreWords are the sentences for a restore not yet confirmed.
func mcpPageRestoreWords(ctx context.Context, app core.App, principalID, pageID string, version pageHistoryVersionWire) (string, error) {
	turns, later := "", false
	if err := runReadSnapshot(ctx, app, func(txApp core.App) error {
		held, err := readPageHistoryVersionHeld(txApp, pageID, version.VersionCursor, version.CreatedAt)
		if err != nil {
			return err
		}
		turns, later, err = pageHistoryRestoreSeen(txApp, principalID, held)
		return err
	}); err != nil {
		return "", err
	}
	words := ""
	switch turns {
	case pageHistoryTurnsIntoWiki:
		words = " The page was a wiki then, and becomes one again, with the pages under it in it."
	case pageHistoryTurnsIntoPage:
		words = " The page was no wiki then, and becomes a page again, the wiki's pages pages under it."
	}
	if later {
		words += " Sub-pages made after that time go to the trash; each can be taken out of it."
	}
	return words, nil
}

// mcpPageRestoredWords are those for a restore done, by its answer.
func mcpPageRestoredWords(result nativeOperationResult) string {
	encoded, err := json.Marshal(result.Body)
	if err != nil {
		return ""
	}
	answer := struct {
		TrashedSubPages []string                `json:"trashedSubPages"`
		MovedSubPages   []string                `json:"movedSubPages"`
		Kept            []pageHistoryRevertKept `json:"kept"`
		Turning         bool                    `json:"turning"`
	}{}
	if json.Unmarshal(encoded, &answer) != nil {
		return ""
	}
	words := ""
	if count := len(answer.TrashedSubPages); count > 0 {
		words = fmt.Sprintf(" %s made after that time moved to the trash (%s); each can be taken out of it.",
			map[bool]string{true: "A sub-page", false: fmt.Sprintf("%d sub-pages", count)}[count == 1], strings.Join(answer.TrashedSubPages, ", "))
	}
	if count := len(answer.MovedSubPages); count > 0 {
		words += map[bool]string{
			true:  " A sub-page the version held has moved elsewhere since: it stays where it is, and the page has no line of it.",
			false: fmt.Sprintf(" %d sub-pages the version held have moved elsewhere since: they stay where they are, and the page has no lines of them.", count),
		}[count == 1]
	}
	held := 0
	for _, kept := range answer.Kept {
		if kept.Reason == pageHistoryRestoreHeld {
			held++
		}
	}
	if count := len(answer.Kept) - held; count > 0 {
		words += fmt.Sprintf(" %d stayed as %s because this person can't change %s: sub-pages, rows, values or properties.",
			count, map[bool]string{true: "it was", false: "they were"}[count == 1], map[bool]string{true: "it", false: "them"}[count == 1])
	}
	if held > 0 {
		words += map[bool]string{
			true:  " A sub-page stayed where it was because another change to it wasn't done.",
			false: fmt.Sprintf(" %d sub-pages stayed where they were because other changes to them weren't done.", held),
		}[held == 1]
	}
	if answer.Turning {
		words += " The page is still turning into the wiki or page it was then, which goes on by itself, and takes no edits until it is done."
	}
	return words
}
