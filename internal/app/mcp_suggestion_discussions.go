package app

// mcpSuggestionDiscussion marks a discussion that is a suggested edit's
// thread as one, open or settled (suggestion_thread_words.go): kind
// suggested_edit, and once settled its state — accepted, rejected or
// withdrawn — with its first comment, which holds no words of its own, the
// words its card says ("Add: “…”"), as Notion's thread keeps them once
// settled. It had read so only while open, and a settled one as an empty
// comment (2026-11-29).
func mcpSuggestionDiscussion(discussion *notionMCPDiscussion, root commentRecord, reader *suggestionReader) {
	facts, suggested := reader.facts(root)
	if !suggested {
		return
	}
	discussion.Kind, discussion.State = "suggested_edit", facts.State
	if len(discussion.Comments) > 0 && discussion.Comments[0].Body == "" {
		discussion.Comments[0].Body = notionMarkdownEscapedText(suggestionThreadWords("en", facts))
	}
}
