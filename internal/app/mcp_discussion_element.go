package app

import "fmt"

// mcpDiscussionElement writes a discussion with its first shown comments:
// get-comments' (listing) counts all its comments and names each author's
// email, the reader's own comments, each comment's files' download
// addresses (attachment-urls, space-separated) and, in a page's own
// discussion, the comment each reply answers (reply-to-comment-id, seen
// 2026-12-01 between the comment's id and its url), and where its older
// comments go on when not all of them fit (next-cursor); fetch's doesn't.
// Both count each comment's attached files, its pictures apart, as Notion's
// do (seen 2026-11-11: file-attached-count, image-attached-count).
func mcpDiscussionElement(discussion notionMCPDiscussion, shown int, listing bool) []string {
	shown = min(shown, len(discussion.Comments))
	counts := fmt.Sprintf(`comment-count="%d"`, shown)
	if listing {
		counts += fmt.Sprintf(` total-comment-count="%d"`, max(discussion.Total, len(discussion.Comments)))
	}
	if listing && discussion.NextCursor != "" {
		counts += ` next-cursor="` + mcpFetchAttribute(discussion.NextCursor) + `"`
	}
	where := mcpDiscussionWhere(discussion)
	if discussion.Kind != "" {
		where += ` kind="` + discussion.Kind + `"`
	}
	if discussion.State != "" {
		where += ` state="` + discussion.State + `"`
	}
	lines := []string{fmt.Sprintf(`<discussion id="%s" %s resolved="%t" type="comment" %s>`,
		mcpFetchAttribute(discussion.DiscussionID), counts, discussion.Resolved, where)}
	for _, comment := range discussion.Comments[:shown] {
		lines = append(lines, mcpCommentElement(comment, listing))
	}
	return append(lines, "</discussion>")
}

// mcpCommentElement writes one comment of a discussion (mcpDiscussionElement).
func mcpCommentElement(comment notionMCPComment, listing bool) string {
	user, mine, answers := comment.UserURL, "", ""
	if listing && comment.ReplyTo != "" {
		answers = ` reply-to-comment-id="` + mcpFetchAttribute(comment.ReplyTo) + `"`
	}
	if listing && comment.Email != "" {
		user += "/" + comment.Email
	}
	if comment.WrittenBy != "" {
		mine = ` written-by="` + mcpFetchAttribute(comment.WrittenBy) + `"`
	}
	if listing && comment.ByYou {
		mine += ` by-you="true"`
	}
	if comment.Files > 0 {
		mine += fmt.Sprintf(` file-attached-count="%d"`, comment.Files)
	}
	if comment.Images > 0 {
		mine += fmt.Sprintf(` image-attached-count="%d"`, comment.Images)
	}
	mine += mcpCommentListingAttributes(comment, listing)
	return fmt.Sprintf(`<comment id="%s"%s url="%s" user-url="%s" datetime="%s"%s>%s</comment>`,
		mcpFetchAttribute(comment.ID), answers, mcpFetchAttribute(comment.URL), mcpFetchAttribute(user),
		mcpFetchAttribute(comment.CreatedTime), mine, comment.Body)
}
