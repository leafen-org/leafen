package app

import (
	"errors"
	"net/url"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// desktopNoticeReply is where a reply written on a comment's notification
// goes: the comments of the page or database row the comment was left on,
// in the discussion that comment is in (its first comment). The phone's app
// posts the reply there as the page's reply field does, so it is refused
// there for someone who may not comment.
type desktopNoticeReply struct {
	Path     string `json:"path"`
	ParentID string `json:"parentId"`
}

// desktopNoticeReplies are the replies the notices about a comment — one
// left, or a mention in one — take, by notice, for someone who may comment
// where it was left: a comment since deleted takes none, nor one on a page
// they may only read.
func desktopNoticeReplies(app core.App, userID string, items []storedNotificationEmailItem) (map[string]desktopNoticeReply, error) {
	replies := map[string]desktopNoticeReply{}
	commentIDs := []any{}
	for _, item := range items {
		if item.CommentID != "" && (item.Kind == "comment" || item.Kind == "mention") {
			commentIDs = append(commentIDs, item.CommentID)
		}
	}
	if len(commentIDs) == 0 {
		return replies, nil
	}
	rows := []struct {
		ID         string `db:"id"`
		TargetKind string `db:"target_kind"`
		TargetID   string `db:"target_id"`
		ParentID   string `db:"parent_id"`
	}{}
	if err := app.DB().Select("id", "target_kind", "target_id", "parent_id").From(commentsTable).
		Where(dbx.In("id", commentIDs...)).All(&rows); err != nil {
		return nil, err
	}
	byComment := map[string]desktopNoticeReply{}
	for _, row := range rows {
		path := ""
		var err error
		switch row.TargetKind {
		case commentTargetPage:
			path = apiRoot + "/pages/" + url.PathEscape(row.TargetID) + "/comments"
			_, err = authorizeCommentPage(app, userID, row.TargetID, permissionWorkspaceWrite, "")
		case commentTargetDatabaseRow:
			path = apiRoot + "/database-rows/" + url.PathEscape(row.TargetID) + "/comments"
			_, _, err = authorizeDatabaseRowCommentTarget(app, userID, row.TargetID, permissionWorkspaceWrite)
		default:
			continue
		}
		if isPermissionDenied(err) || errors.Is(err, errDatabaseRowPageNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		parent := row.ParentID
		if parent == "" {
			parent = row.ID
		}
		byComment[row.ID] = desktopNoticeReply{Path: path, ParentID: parent}
	}
	for _, item := range items {
		if reply, ok := byComment[item.CommentID]; ok && (item.Kind == "comment" || item.Kind == "mention") {
			replies[item.ID] = reply
		}
	}
	return replies, nil
}
