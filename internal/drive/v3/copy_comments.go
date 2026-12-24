package v3

import (
	"context"
	"html"
	"regexp"
	"strings"
)

// copyComments puts an original's open comments on its copy, with who wrote
// them and when, where the copy asks for them (copyComments).
func copyComments(ctx context.Context, q querier, from, to string) error {
	comments, err := idsOf(ctx, q, `SELECT id FROM comments WHERE file_id = ? AND deleted = 0 AND resolved = 0 ORDER BY created_time, id`, from)
	if err != nil {
		return err
	}
	for _, comment := range comments {
		made := NewID()
		if _, err := q.ExecContext(ctx, `INSERT INTO comments (id, file_id, author_id, content, anchor, quoted_mime, quoted_value, resolved, created_time, modified_time)
			SELECT ?, ?, author_id, content, anchor, quoted_mime, quoted_value, resolved, created_time, modified_time FROM comments WHERE id = ?`, made, to, comment); err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO comment_replies (id, comment_id, author_id, content, action, created_time, modified_time)
			SELECT lower(hex(randomblob(16))), ?, author_id, content, action, created_time, modified_time FROM comment_replies
			WHERE comment_id = ? AND deleted = 0 ORDER BY created_time, id`, made, comment); err != nil {
			return err
		}
	}
	return nil
}

// hintMost is the longest text a client gives to find a file by, the Drive API's 128
// KB.
const hintMost = 128 << 10

var tags = regexp.MustCompile(`<[^>]*>`)

// keepHint keeps the words a client says a file is found by
// (contentHints.indexableText), which may hold HTML; "" lets go of them.
func (wanted *metadata) keepHint(ctx context.Context, q querier, fileID string) error {
	if wanted.ContentHints == nil || wanted.ContentHints.IndexableText == nil {
		return nil
	}
	text := *wanted.ContentHints.IndexableText
	if len(text) > hintMost {
		return invalid("contentHints.indexableText is at most 128 KB.")
	}
	text = strings.TrimSpace(html.UnescapeString(tags.ReplaceAllString(text, " ")))
	if text == "" {
		_, err := q.ExecContext(ctx, `DELETE FROM file_hints WHERE file_id = ?`, fileID)
		return err
	}
	_, err := q.ExecContext(ctx, `INSERT INTO file_hints (file_id, text) VALUES (?, ?) ON CONFLICT (file_id) DO UPDATE SET text = excluded.text`, fileID, text)
	return err
}
