package store

import (
	"context"
	"time"
)

// Unfurl is one link's preview on a message: the link and its preview as the
// Web API's unfurl attachment (JSON).
type Unfurl struct {
	URL, Result string
}

// removedUnfurl is the result kept for a preview its writer removed, so an
// edit does not bring it back.
const removedUnfurl = `{"removed":true}`

// KeepUnfurls records a message's link previews (link_unfurls, read by the
// server as anyone outside would — public).
func (w *Writer) KeepUnfurls(conversation, ts int64, unfurls []Unfurl, at time.Time) error {
	for _, unfurl := range unfurls {
		if _, err := w.exec(`INSERT INTO link_unfurls (conversation, ts, url, access, result, created_at) VALUES (?, ?, ?, 'public', ?, ?)
			ON CONFLICT (conversation, ts, url) DO UPDATE SET result = excluded.result WHERE link_unfurls.result != ?`,
			conversation, ts, unfurl.URL, unfurl.Result, seconds(at), removedUnfurl); err != nil {
			return err
		}
	}
	return nil
}

// RemoveUnfurl marks a link's preview on a message removed.
func (w *Writer) RemoveUnfurl(conversation, ts int64, url string, at time.Time) error {
	_, err := w.exec(`INSERT INTO link_unfurls (conversation, ts, url, access, result, created_at) VALUES (?, ?, ?, 'public', ?, ?)
		ON CONFLICT (conversation, ts, url) DO UPDATE SET result = excluded.result`, conversation, ts, url, removedUnfurl, seconds(at))
	return err
}

// RemovedUnfurls are the links whose previews a message's writer removed.
func (store *Store) RemovedUnfurls(ctx context.Context, conversation, ts int64) (map[string]bool, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT url FROM link_unfurls WHERE conversation = ? AND ts = ? AND result = ?`, conversation, ts, removedUnfurl)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	removed := map[string]bool{}
	for rows.Next() {
		var url string
		if err := rows.Scan(&url); err != nil {
			return nil, err
		}
		removed[url] = true
	}
	return removed, rows.Err()
}

// SetAttachments sets a message's attachments (JSON; "" for none).
func (w *Writer) SetAttachments(conversation, ts int64, attachments string) error {
	_, err := w.exec(`UPDATE messages SET attachments = nullif(?, '') WHERE conversation = ? AND ts = ? AND deleted_at IS NULL`, attachments, conversation, ts)
	return err
}
