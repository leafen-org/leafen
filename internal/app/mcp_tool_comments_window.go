package app

import (
	"fmt"
	"slices"
	"strings"
)

// get-comments' answer is no longer than Notion's answers grow
// (mcpNotionAnswerLength): it writes a page's discussions in its order as
// far as they fit — the first at least, with its newest comments when not
// all of them fit (fill) —, its shown-count saying how
// many of total-count those are, and next_cursor, Leafen's own, naming where
// the rest go on: the same call with it as start_cursor writes those after
// (2026-11-24: once a page with 25,002 discussions could be read at all, they
// came in one answer of 32 million characters). Notion's answer counts what
// it shows apart from its total too; where it says to read on wasn't seen,
// as no Notion page compared had as many.

// mcpDiscussionWindow is the part of a page's ordered discussions an answer
// writes: from after the one after names ("" from the first), while they fit
// in what is left of its length.
type mcpDiscussionWindow struct {
	// after names where the discussions go on (start_cursor), before where a
	// discussion's comments do (cursor, fill).
	after, before string
	// total counts the discussions listed, left what the answer may still
	// hold, and last names the last one written while more follow.
	total, left int
	last        string
	cut         bool
}

// start is where the window starts among the ordered first comments of the
// discussions listed, which it counts; 0 for no window, which writes all.
func (window *mcpDiscussionWindow) start(roots []commentRecord) (int, error) {
	if window == nil {
		return 0, nil
	}
	window.total = len(roots)
	longest := 0
	for _, root := range roots {
		longest = max(longest, len(root.ID))
	}
	// The answer without a discussion, its counts, next_cursor and left_out at their longest.
	empty, err := mcpAnswerLength(notionMCPGetCommentsOutput{SuggestedEditsStatus: "available",
		Text: mcpDiscussionsHead(window.total, window.total) + "\n</discussions>", NextCursor: strings.Repeat("0", longest),
		LeftOut: mcpCommentsLeftOutWords(999999, 999999, slices.Repeat([]string{strings.Repeat("0", mcpDiscussionAddressLongest)}, mcpLeftOutNamed), 999999)})
	if err != nil {
		return 0, failedBecause(errMCPToolFailed, err)
	}
	window.left = mcpNotionAnswerLength - empty
	if window.after == "" {
		return 0, nil
	}
	for index, root := range roots {
		if root.ID == window.after {
			return index + 1, nil
		}
	}
	return 0, mcpInvalid("start_cursor is the next_cursor the last notion-get-comments gave, and the discussion it goes on after is gone or no longer listed: list again without start_cursor")
}

// fill writes a discussion's comments, thread in order, comment building
// each, as far as the answer holds them, and says whether the window writes
// it after shown others. One that fits is written whole; one that doesn't
// after others is left for the next answer (next_cursor); the answer's first
// keeps its newest comments that fit — at least one — and names the oldest
// of them in next-cursor, which cursor with the discussion's ID reads on
// from, its older ones as far as they fit, as Notion's get-comments does
// (its tool's description, 2026-12-01: a discussion that does not fit keeps
// its newest comments). before is the comment such a cursor names: only
// those older than it are written. With no window all of them are.
func (window *mcpDiscussionWindow) fill(
	discussion *notionMCPDiscussion, thread []commentRecord, comment func(int) (notionMCPComment, error), shown int,
) (bool, error) {
	discussion.Total = len(thread)
	end := len(thread)
	if window != nil && window.before != "" {
		if end = slices.IndexFunc(thread, func(record commentRecord) bool { return record.ID == window.before }); end < 0 {
			return false, mcpInvalid("cursor is the next-cursor the last notion-get-comments gave this discussion, and the comment it goes on before is gone: read it again without cursor")
		}
	}
	if window == nil {
		for index := range end {
			built, err := comment(index)
			if err != nil {
				return false, err
			}
			discussion.Comments = append(discussion.Comments, built)
		}
		return true, nil
	}
	// Its lines but for its comments, at their longest, as the answer's JSON
	// writes them: without its own quotes, with the line break before it
	// ("\n", two characters) — so each comment's line adds its own length.
	around := *discussion
	around.Comments, around.NextCursor = nil, strings.Repeat("0", 36)
	used, err := mcpAnswerLength(strings.Join(mcpDiscussionElement(around, 0, true), "\n"))
	if err != nil {
		return false, failedBecause(errMCPToolFailed, err)
	}
	kept := []notionMCPComment{}
	for index := end - 1; index >= 0; index-- {
		built, err := comment(index)
		if err != nil {
			return false, err
		}
		size, err := mcpAnswerLength(mcpCommentElement(built, true))
		if err != nil {
			return false, failedBecause(errMCPToolFailed, err)
		}
		if used+size > window.left && shown > 0 {
			window.cut = true
			return false, nil
		}
		if used+size > window.left && len(kept) > 0 {
			break
		}
		used += size
		kept = append(kept, built)
	}
	slices.Reverse(kept)
	discussion.Comments = kept
	if len(kept) > 0 && len(kept) < end {
		discussion.NextCursor = kept[0].ID
	}
	window.left -= used
	window.last = discussion.RootID
	return true, nil
}

// nextCursor is where the discussions go on after the answer; "" when it
// wrote the last.
func (window *mcpDiscussionWindow) nextCursor() string {
	if window == nil || !window.cut {
		return ""
	}
	return window.last
}

// text writes get-comments' discussions, those the window wrote of all it
// counted; "" for none, which mcpNoDiscussions says in words.
func (window *mcpDiscussionWindow) text(discussions []notionMCPDiscussion) string {
	if len(discussions) == 0 {
		return ""
	}
	total := len(discussions)
	if window != nil {
		total = window.total
	}
	lines := []string{mcpDiscussionsHead(total, len(discussions))}
	for _, discussion := range discussions {
		lines = append(lines, mcpDiscussionElement(discussion, len(discussion.Comments), true)...)
	}
	return strings.Join(append(lines, "</discussions>"), "\n")
}

func mcpDiscussionsHead(total, shown int) string {
	return fmt.Sprintf(`<discussions total-count="%d" shown-count="%d">`, total, shown)
}

// mcpNoDiscussions is get-comments' text where it lists none, saying that
// there are none and what to do next. An answer without a text left an agent
// unsure whether the page had no comments or it had asked for them wrong
// (2026-12-22).
func mcpNoDiscussions(input notionMCPGetCommentsInput, window *mcpDiscussionWindow, leftOut string) string {
	said := "No one has commented on this page yet; notion-create-comment leaves a comment."
	switch {
	case strings.TrimSpace(input.DiscussionID) != "":
		said = "No discussion of that ID is on this page: call again without discussion_id for those that are."
	case window.after != "":
		said = "No discussions after that cursor: the last answer gave the last of them."
	case leftOut != "":
		said = "No open discussions on this page; left_out says which it has and how to read them."
	}
	return mcpDiscussionsHead(0, 0) + "\n" + said + "\n</discussions>"
}
