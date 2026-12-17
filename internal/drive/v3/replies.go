package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
)

// repliesTo are a comment's replies as Google's resources, the first first;
// one deleted keeps its place without its words, for who asks for those.
func repliesTo(ctx context.Context, q querier, person member, commentID string, withDeleted bool) ([]any, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, author_id, content, action, deleted, created_time, modified_time, assignee_id FROM comment_replies
		WHERE comment_id = ? ORDER BY created_time, id`, commentID)
	if err != nil {
		return nil, err
	}
	// The replies are read whole before their authors are looked up: a
	// transaction's one connection serves one query at a time.
	type replyRow struct {
		id, author, text, action, created, modified string
		deleted                                     bool
		assignee                                    sql.NullString
	}
	var found []replyRow
	for rows.Next() {
		var reply replyRow
		if err := rows.Scan(&reply.id, &reply.author, &reply.text, &reply.action, &reply.deleted, &reply.created, &reply.modified, &reply.assignee); err != nil {
			rows.Close()
			return nil, err
		}
		found = append(found, reply)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	replies := []any{}
	for _, row := range found {
		if row.deleted && !withDeleted {
			continue
		}
		content, htmlContent := commentText(row.text, row.deleted)
		reply := map[string]any{"kind": "drive#reply", "id": row.id, "createdTime": row.created, "modifiedTime": row.modified,
			"author": authorOf(ctx, q, person, row.author), "content": content, "htmlContent": htmlContent, "deleted": row.deleted}
		if row.action != "" {
			reply["action"] = row.action
		}
		addTask(ctx, q, reply, content, row.assignee)
		replies = append(replies, reply)
	}
	return replies, nil
}

// repliesAsked are the replies of the comment a request names, as far as it
// asks for those deleted too.
func (api *API) repliesAsked(response http.ResponseWriter, request *http.Request, person member) (replies []any, fields string, ok bool) {
	if fields, ok = commentFields(response, request); !ok {
		return nil, "", false
	}
	item, ok := api.commentable(response, request, person, "reader")
	if !ok {
		return nil, "", false
	}
	ctx, db := request.Context(), api.store.DB()
	withDeleted := request.URL.Query().Get("includeDeleted") == "true"
	comment, err := loadComment(ctx, db, item.ID, request.PathValue("commentId"))
	if errors.Is(err, sql.ErrNoRows) || err == nil && comment.deleted && !withDeleted {
		writeError(response, http.StatusNotFound, "notFound", "Comment not found: "+request.PathValue("commentId")+".")
		return nil, "", false
	}
	if err == nil {
		replies, err = repliesTo(ctx, db, person, comment.id, withDeleted)
	}
	if err != nil {
		writeBackendError(response)
		return nil, "", false
	}
	return replies, fields, true
}

// listReplies answers replies.list, a page at a time.
func (api *API) listReplies(response http.ResponseWriter, request *http.Request, person member) {
	size, offset, ok := pageOf(response, request, 20)
	if !ok {
		return
	}
	replies, fields, ok := api.repliesAsked(response, request, person)
	if !ok {
		return
	}
	page, next := pageFrom(replies, size, offset)
	answer := map[string]any{"kind": "drive#replyList", "replies": page}
	if next != "" {
		answer["nextPageToken"] = next
	}
	writeFields(response, fields, answer)
}

// getReply answers replies.get.
func (api *API) getReply(response http.ResponseWriter, request *http.Request, person member) {
	replies, fields, ok := api.repliesAsked(response, request, person)
	if !ok {
		return
	}
	for _, reply := range replies {
		if reply, _ := reply.(map[string]any); reply["id"] == request.PathValue("replyId") {
			writeFields(response, fields, reply)
			return
		}
	}
	writeError(response, http.StatusNotFound, "notFound", "Reply not found: "+request.PathValue("replyId")+".")
}
