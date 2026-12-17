package v3

import (
	"context"
	"database/sql"
	"errors"
	"html"
	"math"
	"net/http"
	"strings"
)

// Comments on a file, as Google Drive's comments and replies resources:
// kept beside the file, not in it, so a person who may comment — a
// commenter, an editor, the owner — comments even while an editor holds the
// file. Each comment's author edits or deletes it; a reply may resolve the
// comment or reopen it. A deleted comment keeps its place, without its
// words, as Google's does.

func (api *API) commentRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle("GET "+Root+"files/{fileId}/comments", api.listComments)
	handle("POST "+Root+"files/{fileId}/comments", api.createComment)
	handle("GET "+Root+"files/{fileId}/comments/{commentId}", api.getComment)
	handle("PATCH "+Root+"files/{fileId}/comments/{commentId}", api.updateComment)
	handle("DELETE "+Root+"files/{fileId}/comments/{commentId}", api.deleteComment)
	handle("GET "+Root+"files/{fileId}/comments/{commentId}/replies", api.listReplies)
	handle("POST "+Root+"files/{fileId}/comments/{commentId}/replies", api.createReply)
	handle("GET "+Root+"files/{fileId}/comments/{commentId}/replies/{replyId}", api.getReply)
	handle("PATCH "+Root+"files/{fileId}/comments/{commentId}/replies/{replyId}", api.updateReply)
	handle("DELETE "+Root+"files/{fileId}/comments/{commentId}/replies/{replyId}", api.deleteReply)
	handle("GET "+Root+"files/{fileId}/commentNotifications", api.commentLevelOf)
	handle("PATCH "+Root+"files/{fileId}/commentNotifications", api.commentLevelOf)
}

// commentable finds the file for a person who may read it, and says whether
// they may comment on it.
func (api *API) commentable(response http.ResponseWriter, request *http.Request, person member, wanted string) (*file, bool) {
	id := request.PathValue("fileId")
	item, _, err := api.find(request.Context(), api.store.DB(), person, id, wanted)
	if errors.Is(err, errInsufficient) {
		writeForbidden(response, "insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
		return nil, false
	}
	if !api.answerFind(response, id, err) {
		return nil, false
	}
	return item, true
}

// commentFields asks for fields, as Google's comments methods require them.
func commentFields(response http.ResponseWriter, request *http.Request) (string, bool) {
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		writeError(response, http.StatusBadRequest, "required", "The 'fields' parameter is required for this method.")
		return "", false
	}
	return fields, true
}

type commentRow struct {
	id, author, content, anchor, quotedMime, quotedValue, created, modified string
	resolved, deleted                                                       bool
	assignee                                                                sql.NullString
}

// addTask writes who a comment or a reply names and is given to, as Google's
// mentionedEmailAddresses and assigneeEmailAddress.
func addTask(ctx context.Context, q querier, resource map[string]any, content string, assignee sql.NullString) {
	if addresses := mentioned(content); len(addresses) > 0 {
		list := make([]any, len(addresses))
		for i, address := range addresses {
			list[i] = address
		}
		resource["mentionedEmailAddresses"] = list
	}
	if assignee.Valid {
		var email string
		_ = q.QueryRowContext(ctx, `SELECT email_address FROM members WHERE user_id = ?`, assignee.String).Scan(&email)
		if email != "" {
			resource["assigneeEmailAddress"] = email
		}
	}
}

func authorOf(ctx context.Context, q querier, person member, userID string) map[string]any {
	var name, email string
	_ = q.QueryRowContext(ctx, `SELECT display_name, email_address FROM members WHERE user_id = ?`, userID).Scan(&name, &email)
	return authorNamed(person, userID, name, email)
}

// authorNamed is whose a comment or a track is, read with it.
func authorNamed(person member, userID, name, email string) map[string]any {
	return map[string]any{"kind": "drive#user", "displayName": name, "emailAddress": email, "me": userID == person.UserID, "permissionId": userID}
}

func commentText(content string, deleted bool) (string, string) {
	if deleted {
		return "", ""
	}
	return content, strings.ReplaceAll(html.EscapeString(content), "\n", "<br>")
}

func (api *API) commentResource(ctx context.Context, q querier, person member, row commentRow, withDeleted bool) (map[string]any, error) {
	content, htmlContent := commentText(row.content, row.deleted)
	resource := map[string]any{"kind": "drive#comment", "id": row.id, "createdTime": row.created, "modifiedTime": row.modified,
		"author": authorOf(ctx, q, person, row.author), "content": content, "htmlContent": htmlContent,
		"deleted": row.deleted, "resolved": row.resolved}
	addTask(ctx, q, resource, content, row.assignee)
	if row.anchor != "" {
		resource["anchor"] = row.anchor
	}
	if row.quotedValue != "" {
		resource["quotedFileContent"] = map[string]any{"mimeType": row.quotedMime, "value": row.quotedValue}
	}
	var err error
	resource["replies"], err = repliesTo(ctx, q, person, row.id, withDeleted)
	return resource, err
}

func loadComment(ctx context.Context, q querier, fileID, id string) (commentRow, error) {
	var row commentRow
	var anchor, quotedMime, quotedValue sql.NullString
	err := q.QueryRowContext(ctx, `SELECT id, author_id, content, anchor, quoted_mime, quoted_value, resolved, deleted, created_time, modified_time, assignee_id
		FROM comments WHERE id = ? AND file_id = ?`, id, fileID).Scan(&row.id, &row.author, &row.content, &anchor, &quotedMime, &quotedValue,
		&row.resolved, &row.deleted, &row.created, &row.modified, &row.assignee)
	row.anchor, row.quotedMime, row.quotedValue = anchor.String, quotedMime.String, quotedValue.String
	return row, err
}

// listComments answers comments.list: every comment of the file, or a page
// of them for one who asks by pageSize.
func (api *API) listComments(response http.ResponseWriter, request *http.Request, person member) {
	fields, ok := commentFields(response, request)
	if !ok {
		return
	}
	size, offset, ok := pageOf(response, request, math.MaxInt32)
	if !ok {
		return
	}
	item, ok := api.commentable(response, request, person, "reader")
	if !ok {
		return
	}
	ctx := request.Context()
	db := api.store.DB()
	withDeleted := request.URL.Query().Get("includeDeleted") == "true"
	rows, err := db.QueryContext(ctx, `SELECT id FROM comments WHERE file_id = ? AND (deleted = 0 OR ?) AND modified_time >= ?
		ORDER BY created_time, id`, item.ID, withDeleted, request.URL.Query().Get("startModifiedTime"))
	if err != nil {
		writeBackendError(response)
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			writeBackendError(response)
			return
		}
		ids = append(ids, id)
	}
	rows.Close()
	comments := []any{}
	ids, next := pageFrom(ids, size, offset)
	for _, id := range ids {
		row, err := loadComment(ctx, db, item.ID, id)
		if err == nil {
			var resource map[string]any
			if resource, err = api.commentResource(ctx, db, person, row, withDeleted); err == nil {
				comments = append(comments, resource)
			}
		}
		if err != nil {
			writeBackendError(response)
			return
		}
	}
	answer := map[string]any{"kind": "drive#commentList", "comments": comments}
	if next != "" {
		answer["nextPageToken"] = next
	}
	writeFields(response, fields, answer)
}

func (api *API) answerComment(response http.ResponseWriter, request *http.Request, person member, fileID, id, fields string, status int) {
	ctx := request.Context()
	db := api.store.DB()
	withDeleted := request.URL.Query().Get("includeDeleted") == "true"
	row, err := loadComment(ctx, db, fileID, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && row.deleted && !withDeleted {
		writeError(response, http.StatusNotFound, "notFound", "Comment not found: "+id)
		return
	}
	var resource map[string]any
	if err == nil {
		resource, err = api.commentResource(ctx, db, person, row, withDeleted)
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	writeFieldsStatus(response, status, fields, resource)
}

// commented makes a change to a comment and writes it to the file's
// activity, both in one transaction, answering when either fails.
func (api *API) commented(response http.ResponseWriter, request *http.Request, person member, item *file, subtype, commentID, replyID string,
	change func(context.Context, *sql.Tx) error) bool {
	ctx := request.Context()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response)
		return false
	}
	defer tx.Rollback()
	if err = change(ctx, tx); err == nil {
		err = api.recordComment(ctx, tx, person, item, subtype, commentID, replyID)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		writeBackendError(response)
		return false
	}
	return true
}

type commentInput struct {
	Content *string `json:"content"`
	Anchor  *string `json:"anchor"`
	Action  *string `json:"action"`
	// Assignee is whom the comment is given to as a task, by their address.
	// Google's API only answers it; its screens, like the drive's, write it.
	Assignee          *string `json:"assigneeEmailAddress"`
	QuotedFileContent *struct {
		MimeType string `json:"mimeType"`
		Value    string `json:"value"`
	} `json:"quotedFileContent"`
}

func (api *API) createComment(response http.ResponseWriter, request *http.Request, person member) {
	fields, ok := commentFields(response, request)
	if !ok {
		return
	}
	item, ok := api.commentable(response, request, person, "commenter")
	if !ok {
		return
	}
	var wanted commentInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.Content == nil || strings.TrimSpace(*wanted.Content) == "" {
		writeInvalid(response, "A comment needs content.")
		return
	}
	var anchor, quotedMime, quotedValue any
	if wanted.Anchor != nil {
		anchor = *wanted.Anchor
	}
	if wanted.QuotedFileContent != nil {
		quotedMime, quotedValue = wanted.QuotedFileContent.MimeType, wanted.QuotedFileContent.Value
	}
	id, now := NewID(), Now()
	if !api.writeComment(response, request, person, item, commentPost{"ADDED", id, ""}, now, wanted, func(ctx context.Context, q querier, assignee any) error {
		_, err := q.ExecContext(ctx, `INSERT INTO comments (id, file_id, author_id, content, anchor, quoted_mime, quoted_value,
			created_time, modified_time, assignee_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, item.ID, person.UserID, *wanted.Content, anchor,
			quotedMime, quotedValue, now, now, assignee)
		return err
	}) {
		return
	}
	api.answerComment(response, request, person, item.ID, id, fields, http.StatusOK)
}

// commentPost is what was done to a comment as the file's activity keeps it:
// the post's subtype, the comment, and the reply where it was one.
type commentPost struct{ subtype, commentID, replyID string }

// writeComment writes a comment, or a reply in its thread, with what it makes
// of the file, its activity and whom it tells, whole or not at all; write keeps it, given
// whom it is assigned to. It answers for itself where it can't.
func (api *API) writeComment(response http.ResponseWriter, request *http.Request, person member, item *file, post commentPost, now string, wanted commentInput,
	write func(ctx context.Context, q querier, assignee any) error) bool {
	ctx := request.Context()
	text := ""
	if wanted.Content != nil {
		text = *wanted.Content
	}
	// Found before the transaction: an address is looked up in the server's accounts.
	named, err := api.namedIn(ctx, person, text)
	if err != nil {
		writeBackendError(response)
		return false
	}
	err = func() error {
		tx, err := api.store.DB().BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		assignee, err := api.assigned(ctx, tx, person, item, wanted.Assignee)
		if err != nil {
			return err
		}
		if err := write(ctx, tx, nullIfEmpty(assignee)); err != nil {
			return err
		}
		if err := api.commentMade(ctx, tx, person, item, now); err != nil {
			return err
		}
		if err := api.recordComment(ctx, tx, person, item, post.subtype, post.commentID, post.replyID); err != nil {
			return err
		}
		if err := api.tellComment(ctx, tx, person, item, post.commentID, text, assignee, named); err != nil {
			return err
		}
		return tx.Commit()
	}()
	if err != nil {
		writeFailure(response, err)
		return false
	}
	return true
}

func (api *API) getComment(response http.ResponseWriter, request *http.Request, person member) {
	fields, ok := commentFields(response, request)
	if !ok {
		return
	}
	if item, ok := api.commentable(response, request, person, "reader"); ok {
		api.answerComment(response, request, person, item.ID, request.PathValue("commentId"), fields, http.StatusOK)
	}
}

// ownComment is a comment for its author to change, else why not.
func (api *API) ownComment(response http.ResponseWriter, request *http.Request, person member) (*file, commentRow, bool) {
	item, ok := api.commentable(response, request, person, "commenter")
	if !ok {
		return nil, commentRow{}, false
	}
	row, err := loadComment(request.Context(), api.store.DB(), item.ID, request.PathValue("commentId"))
	if errors.Is(err, sql.ErrNoRows) || err == nil && row.deleted {
		writeError(response, http.StatusNotFound, "notFound", "Comment not found: "+request.PathValue("commentId"))
		return nil, commentRow{}, false
	}
	if err != nil {
		writeBackendError(response)
		return nil, commentRow{}, false
	}
	return item, row, true
}

func (api *API) updateComment(response http.ResponseWriter, request *http.Request, person member) {
	fields, ok := commentFields(response, request)
	if !ok {
		return
	}
	item, row, ok := api.ownComment(response, request, person)
	if !ok {
		return
	}
	if row.author != person.UserID {
		writeForbidden(response, "insufficientFilePermissions", "Only the comment's author can change it.")
		return
	}
	var wanted commentInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.Content == nil || strings.TrimSpace(*wanted.Content) == "" {
		writeInvalid(response, "A comment needs content.")
		return
	}
	if _, err := api.store.DB().ExecContext(request.Context(), `UPDATE comments SET content = ?, modified_time = ? WHERE id = ?`,
		*wanted.Content, Now(), row.id); err != nil {
		writeBackendError(response)
		return
	}
	api.answerComment(response, request, person, item.ID, row.id, fields, http.StatusOK)
}

func (api *API) deleteComment(response http.ResponseWriter, request *http.Request, person member) {
	item, row, ok := api.ownComment(response, request, person)
	if !ok {
		return
	}
	if row.author != person.UserID {
		writeForbidden(response, "insufficientFilePermissions", "Only the comment's author can delete it.")
		return
	}
	if !api.commented(response, request, person, item, "DELETED", row.id, "", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE comments SET deleted = 1, modified_time = ? WHERE id = ?`, Now(), row.id)
		return err
	}) {
		return
	}
	response.WriteHeader(http.StatusNoContent)
}
