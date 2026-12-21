package v3

import (
	"context"
	"net/http"
	"strings"
)

// What whoever has a link reads of a file's comments with no sign-in, as the
// original lets anyone who may view a file read its comments (and shows them
// beside it with no sign-in too): each comment that stands, with its replies
// that stand — where in the file it is and what it quotes, its words,
// whether it is resolved, and when. Who wrote it is not told, not even the
// name they go by, nor whom its words name (each address said as nameless):
// whether the original tells those to one who hasn't signed in isn't seen, so
// the narrower way is kept, as for whose a file is (openResource). Nor are
// whom it is given to and what was deleted. A page of theirs is bounded as
// any list of theirs is (openReadMost).

// nameless stands for each address a comment's words name.
const nameless = "…"

// openAuthor stands for whoever wrote a comment or a reply: no one named.
var openAuthor = driveUserWire{Kind: "drive#user"}

// readComments answers comments.list for whoever has the link.
func (api *API) readComments(response http.ResponseWriter, request *http.Request, person member) {
	fields, ok := commentFields(response, request)
	if !ok {
		return
	}
	size, offset, ok := pageOf(response, request, openReadMost)
	if !ok {
		return
	}
	item, ok := api.commentable(response, request, person, "reader")
	if !ok {
		return
	}
	ctx := request.Context()
	db := api.store.DB()
	rows, err := db.QueryContext(ctx, `SELECT id FROM comments WHERE file_id = ? AND deleted = 0 AND modified_time >= ?
		ORDER BY created_time, id LIMIT ?`, item.ID, request.URL.Query().Get("startModifiedTime"), offset+size+1)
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
	if rows.Close() != nil {
		writeBackendError(response)
		return
	}
	comments := []commentWire{}
	ids, next := pageFrom(ids, size, offset)
	for _, id := range ids {
		row, err := loadComment(ctx, db, item.ID, id)
		if err != nil {
			writeBackendError(response)
			return
		}
		comment, err := openComment(ctx, db, row)
		if err != nil {
			writeBackendError(response)
			return
		}
		comments = append(comments, comment)
	}
	writeFields(response, fields, commentListWire{Kind: "drive#commentList", NextPageToken: next, Comments: comments})
}

// openComment is a comment as whoever has the link reads it, each field
// named here.
func openComment(ctx context.Context, q querier, row commentRow) (commentWire, error) {
	content := namedFor(row.content)
	_, htmlContent := commentText(content, false)
	comment := commentWire{Kind: "drive#comment", ID: row.id, CreatedTime: row.created, ModifiedTime: row.modified,
		Author: openAuthor, Content: content, HTMLContent: htmlContent, Resolved: row.resolved, Anchor: row.anchor}
	if row.quotedValue != "" {
		comment.QuotedFileContent = &quotedFileContentWire{MimeType: row.quotedMime, Value: row.quotedValue}
	}
	replies, err := q.QueryContext(ctx, `SELECT id, content, action, created_time, modified_time FROM comment_replies
		WHERE comment_id = ? AND deleted = 0 ORDER BY created_time, id`, row.id)
	if err != nil {
		return comment, err
	}
	defer replies.Close()
	comment.Replies = []replyWire{}
	for replies.Next() {
		var id, text, action, created, modified string
		if err := replies.Scan(&id, &text, &action, &created, &modified); err != nil {
			return comment, err
		}
		text = namedFor(text)
		_, htmlText := commentText(text, false)
		one := replyWire{Kind: "drive#reply", ID: id, CreatedTime: created, ModifiedTime: modified,
			Author: openAuthor, Content: text, HTMLContent: &htmlText}
		if action != "" {
			one.Action = &action
		}
		comment.Replies = append(comment.Replies, one)
	}
	if err := replies.Err(); err != nil {
		return comment, err
	}
	return comment, nil
}

// namedFor is a comment's words with each address they name (mention) said
// as nameless.
func namedFor(text string) string {
	found := mention.FindAllStringSubmatchIndex(text, -1)
	if len(found) == 0 {
		return text
	}
	var said strings.Builder
	last := 0
	for _, at := range found {
		said.WriteString(text[last:at[2]])
		said.WriteString(nameless)
		last = at[3]
	}
	said.WriteString(text[last:])
	return said.String()
}
