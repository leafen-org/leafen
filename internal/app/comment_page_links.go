package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A comment's address pasted in a page makes a link block's card
// (page_link_targets.go) or a mention of the comment, and both lead to it. A
// page mention names the comment by its address on the page — "comment-" and
// the comment's ID — where a mention of a block names the block
// (page_mention_block_anchor.go), as a data source's mention names it by its
// address (data_source_mentions.go). Neither keeps a word of the comment: a
// page's readers need not be the comment's, so the mention keeps its page's
// title alone, and what the comment says is asked here, as its reader reads
// it in the page's discussions, each time one is drawn.

const commentMentionAddress = "comment-"

// mentionedCommentID is the comment a page mention's blockId names, by its
// address on the page.
func mentionedCommentID(blockID string) (string, bool) {
	commentID, addressed := strings.CutPrefix(blockID, commentMentionAddress)
	return commentID, addressed && commentID != ""
}

// linkedCommentPlace is the page or row a comment is on, by its ID, one
// deleted since by what stays of it (comment_tombstones.go); "" for none.
func linkedCommentPlace(app core.App, workspaceID, commentID string) (string, error) {
	pageID := ""
	_, err := queryRow(app.DB().NewQuery(`
		SELECT COALESCE(NULLIF([[target_id]], ''), [[page_id]]) FROM {{leafen_comments}}
		WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspaceId}
		UNION ALL
		SELECT [[target_id]] FROM {{leafen_comment_tombstones}}
		WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspaceId}
		LIMIT 1
	`).Bind(dbx.Params{"id": commentID, "workspaceId": workspaceID}), &pageID)
	return pageID, err
}

// linkedComment is the comment an address naming commentID on a page or a
// database page opens (readCommentLink), as the reader reads it in the
// page's discussions — its words, or its files' names and the reactions to
// it — with its writer; nil for one they can't read there, and one gone.
func linkedComment(app core.App, readerID, pageID, commentID string) (*commentRecord, []commentActorProfile, error) {
	row, err := databaseRowPageID(app, pageID)
	if err != nil {
		return nil, nil, err
	}
	authorize := func(app core.App) (commentAuthorization, error) {
		if !row {
			return authorizeCommentPage(app, readerID, pageID, permissionWorkspaceRead, "")
		}
		authorization, _, err := authorizeDatabaseRowCommentTarget(app, readerID, pageID, permissionWorkspaceRead)
		return authorization, err
	}
	opened, err := readCommentLink(app, commentID, authorize)
	if err != nil || opened.CommentID == "" {
		return nil, nil, linkedCommentReadError(err)
	}
	authorization, err := authorize(app)
	if err != nil {
		return nil, nil, linkedCommentReadError(err)
	}
	stored, err := loadCommentShownTo(app, readerID, authorization.Target, opened.CommentID)
	if err != nil {
		return nil, nil, linkedCommentReadError(err)
	}
	record, err := renderComment(stored)
	if err != nil {
		return nil, nil, err
	}
	records := []commentRecord{record}
	commentsAsRead(app, readerID, records)
	if err := attachCommentAttachments(app, records); err != nil {
		return nil, nil, err
	}
	if err := attachCommentReactions(app, records); err != nil {
		return nil, nil, err
	}
	records[0].Body = linkedCommentBody(records[0].Body)
	profiles, err := readCanonicalActorProfiles(app, []string{record.AuthorID})
	return &records[0], profiles, err
}

// linkedCommentReadError is err, nil for a comment that isn't there for its
// reader: closed to them, gone, or going with its discussion.
func linkedCommentReadError(err error) error {
	if errors.Is(err, errCommentNotFound) || errors.Is(err, errCommentDeleteBusy) ||
		errors.Is(err, errDatabaseRowPageNotFound) || isPermissionDenied(err) {
		return nil
	}
	return err
}

// linkedCommentBody is a comment's body with what a link to it says: its
// words, the connection that wrote it and the edit it suggests — not the
// words it was left on, which the link doesn't quote.
func linkedCommentBody(body json.RawMessage) json.RawMessage {
	stored, said := map[string]json.RawMessage{}, map[string]json.RawMessage{}
	if json.Unmarshal(body, &stored) != nil {
		return json.RawMessage(`{"rich":[]}`)
	}
	for _, key := range []string{"rich", "notion", "suggestion"} {
		if value, kept := stored[key]; kept {
			said[key] = value
		}
	}
	encoded, err := json.Marshal(said)
	if err != nil {
		return json.RawMessage(`{"rich":[]}`)
	}
	return encoded
}

// linkedCommentWords is what a comment says as one line of text, a mention
// in it as say says it.
func linkedCommentWords(comment *commentRecord, say func(graphTextSpan) string) string {
	body := struct {
		Rich []graphTextSpan `json:"rich"`
	}{}
	if comment == nil || json.Unmarshal(comment.Body, &body) != nil {
		return ""
	}
	var words strings.Builder
	for _, span := range body.Rich {
		if span.Mention != "" {
			words.WriteString(say(span))
			continue
		}
		words.WriteString(span.Text)
	}
	return strings.Join(strings.Fields(words.String()), " ")
}

// notionMarkdownCommentAnchor is the anchor of an address in Markdown at a
// comment on a page ("…/p/<page>#comment-<id>"), as a mention of the comment
// keeps it; "" for any other.
func notionMarkdownCommentAnchor(address string) string {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return ""
	}
	if commentID, comment := mentionedCommentID(parsed.Fragment); !comment || !validCommentIdentifier(commentID) {
		return ""
	}
	return parsed.Fragment
}

// readCommentMentionPreview answers what a mention of a comment on a page
// reads by now for its reader, as readBlockMentionPreview does for a block's:
// the page's title and the comment's words, none for a comment of files alone.
func readCommentMentionPreview(event *core.RequestEvent, readerID, pageID, commentID string) error {
	comment, _, err := linkedComment(event.App, readerID, pageID, commentID)
	if err != nil {
		return workspaceSearchInternalError(
			event, err, persistentReadWorkspaceSearch, "comment-mention",
			errorCodeWorkspaceSearchFailed, "Couldn't read the comment.",
		)
	}
	if comment == nil {
		return apiError(event, http.StatusNotFound, errorCodeCommentNotFound, "Comment not found.")
	}
	title, _, _ := pageMentionTargetNow(event.App, pageID)
	words := linkedCommentWords(comment, pageMentionBlockSayer(event.App, readerID, comment.WorkspaceID))
	return event.JSON(http.StatusOK, blockMentionPreviewResponse{PageID: pageID, Title: title, Words: words})
}
