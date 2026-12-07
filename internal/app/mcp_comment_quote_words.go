package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// mcpCommentQuoteWords is a discussion's quote as an agent reads it in
// text-context: as its person reads it on the screen (comment_quote_readers.go)
// — a page or database mention among its words that the agent may open by its
// title, one it may not as the comment card says it, "사용 권한 없음", or
// "찾을 수 없음" for one nothing answers to, in the person's language — so no
// private-use mark, and no title it couldn't read, reaches it.
func mcpCommentQuoteWords(app core.App, authority mcpAuthority, quote string, mentions []quoteMentionAt) string {
	if len(mentions) > 0 {
		quote, _ = commentQuoteForReader(quote, mentions, mcpReader(authority).closesKnowing(app, quoteMentionTargets(mentions)))
	}
	if !strings.ContainsRune(quote, closedMentionMark) && !strings.ContainsRune(quote, missingMentionMark) {
		return quote
	}
	language, err := serverTextLanguage(app, authority.PrincipalID, nil)
	// dropped read: words' language only; unread, Korean is used
	if err != nil {
		language = accountLanguageKo
	}
	return closedMentionsInLine(quote, language)
}
