package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
)

// The replies in a comment's thread, which also resolve it and open it again.

func (api *API) createReply(response http.ResponseWriter, request *http.Request, person member) {
	fields, ok := commentFields(response, request)
	if !ok {
		return
	}
	item, row, ok := api.ownComment(response, request, person)
	if !ok {
		return
	}
	var wanted commentBodyWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	action := ""
	if wanted.Action != nil {
		action = *wanted.Action
	}
	if action != "" && action != "resolve" && action != "reopen" {
		writeInvalid(response, "Invalid value for action: "+action)
		return
	}
	content := ""
	if wanted.Content != nil {
		content = *wanted.Content
	}
	if strings.TrimSpace(content) == "" && action == "" {
		writeInvalid(response, "A reply needs content or an action.")
		return
	}
	id, now := NewID(), Now()
	done := map[string]string{"": "REPLY_ADDED", "resolve": "RESOLVED", "reopen": "REOPENED"}[action]
	if !api.writeComment(response, request, person, item, commentPost{done, row.id, id}, now, wanted, func(ctx context.Context, q querier, assignee any) error {
		if _, err := q.ExecContext(ctx, `INSERT INTO comment_replies (id, comment_id, author_id, content, action, created_time, modified_time, assignee_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, row.id, person.UserID, content, action, now, now, assignee); err != nil {
			return err
		}
		// A reply to what was resolved opens it again, as the original's does.
		_, err := q.ExecContext(ctx, `UPDATE comments SET resolved = CASE WHEN ? = 'resolve' THEN 1 WHEN ? = 'reopen' OR ? <> '' THEN 0 ELSE resolved END,
			modified_time = ? WHERE id = ?`, action, action, content, now, row.id)
		return err
	}) {
		return
	}
	// Its answer is the reply as replies.get gives it: its words as HTML too, whom they name and whom it gives a task, and
	// an action only where it did something to the comment.
	replies, err := repliesTo(request.Context(), api.store.DB(), person, row.id, false)
	if err != nil {
		writeBackendError(response)
		return
	}
	for _, reply := range replies {
		if reply.ID == id {
			writeFields(response, fields, reply)
			return
		}
	}
	writeError(response, http.StatusNotFound, "notFound", "Reply not found: "+id+".")
}

func (api *API) replyOwned(response http.ResponseWriter, request *http.Request, person member) (*file, commentRow, string, bool) {
	item, row, ok := api.ownComment(response, request, person)
	if !ok {
		return nil, commentRow{}, "", false
	}
	var author string
	err := api.store.DB().QueryRowContext(request.Context(), `SELECT author_id FROM comment_replies WHERE id = ? AND comment_id = ? AND deleted = 0`,
		request.PathValue("replyId"), row.id).Scan(&author)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "Reply not found: "+request.PathValue("replyId"))
		return nil, commentRow{}, "", false
	}
	if err != nil {
		writeBackendError(response)
		return nil, commentRow{}, "", false
	}
	if author != person.UserID {
		writeForbidden(response, "insufficientFilePermissions", "Only the reply's author can change it.")
		return nil, commentRow{}, "", false
	}
	return item, row, request.PathValue("replyId"), true
}

func (api *API) updateReply(response http.ResponseWriter, request *http.Request, person member) {
	if _, ok := commentFields(response, request); !ok {
		return
	}
	_, _, id, ok := api.replyOwned(response, request, person)
	if !ok {
		return
	}
	var wanted commentBodyWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.Content == nil || strings.TrimSpace(*wanted.Content) == "" {
		writeInvalid(response, "A reply needs content.")
		return
	}
	if _, err := api.store.DB().ExecContext(request.Context(), `UPDATE comment_replies SET content = ?, modified_time = ? WHERE id = ?`,
		*wanted.Content, Now(), id); err != nil {
		writeBackendError(response)
		return
	}
	// Google's answer is the reply, not the comment it is to.
	api.getReply(response, request, person)
}

func (api *API) deleteReply(response http.ResponseWriter, request *http.Request, person member) {
	item, row, id, ok := api.replyOwned(response, request, person)
	if !ok {
		return
	}
	if !api.commented(response, request, person, item, "REPLY_DELETED", row.id, id, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE comment_replies SET deleted = 1, modified_time = ? WHERE id = ?`, Now(), id)
		return err
	}) {
		return
	}
	response.WriteHeader(http.StatusNoContent)
}
