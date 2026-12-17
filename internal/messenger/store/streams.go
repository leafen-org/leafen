package store

// A message an app is writing piece by piece (chat.startStream): the
// pieces come faster than the whole message is written down, so each is
// kept as it comes, until the whole is written again; and the message is
// known as open until its app stops it, or it waits too long and is closed.

import (
	"context"
	"time"
)

// stepStreams keeps them.
const stepStreams = `
CREATE TABLE open_streams (
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	ts INTEGER NOT NULL,
	workspace TEXT NOT NULL,
	last_at INTEGER NOT NULL,
	PRIMARY KEY (conversation, ts)
) STRICT, WITHOUT ROWID;
CREATE INDEX open_streams_last ON open_streams(last_at);
CREATE TABLE stream_pieces (
	conversation INTEGER NOT NULL,
	ts INTEGER NOT NULL,
	seq INTEGER NOT NULL,
	piece TEXT NOT NULL,
	PRIMARY KEY (conversation, ts, seq)
) STRICT, WITHOUT ROWID;
`

// OpenStream notes a message begun piece by piece.
func (w *Writer) OpenStream(conversation, ts int64, workspace string, at time.Time) error {
	_, err := w.exec(`INSERT INTO open_streams (conversation, ts, workspace, last_at) VALUES (?, ?, ?, ?)
		ON CONFLICT DO UPDATE SET last_at = excluded.last_at`, conversation, ts, workspace, at.Unix())
	return err
}

// AddStreamPiece keeps a piece of an open message as it came, after those
// kept before it.
func (w *Writer) AddStreamPiece(conversation, ts int64, piece string, at time.Time) error {
	if _, err := w.exec(`INSERT INTO stream_pieces (conversation, ts, seq, piece)
		VALUES (?1, ?2, (SELECT ifnull(max(seq), 0) + 1 FROM stream_pieces WHERE conversation = ?1 AND ts = ?2), ?3)`,
		conversation, ts, piece); err != nil {
		return err
	}
	_, err := w.exec(`UPDATE open_streams SET last_at = ? WHERE conversation = ? AND ts = ?`, at.Unix(), conversation, ts)
	return err
}

// KeptStream lets go of an open message's pieces once the whole of it is
// written down with them in it.
func (w *Writer) KeptStream(conversation, ts int64, at time.Time) error {
	if _, err := w.exec(`DELETE FROM stream_pieces WHERE conversation = ? AND ts = ?`, conversation, ts); err != nil {
		return err
	}
	_, err := w.exec(`UPDATE open_streams SET last_at = ? WHERE conversation = ? AND ts = ?`, at.Unix(), conversation, ts)
	return err
}

// CloseStream forgets a message was being written: it is whole.
func (w *Writer) CloseStream(conversation, ts int64) error {
	if _, err := w.exec(`DELETE FROM stream_pieces WHERE conversation = ? AND ts = ?`, conversation, ts); err != nil {
		return err
	}
	_, err := w.exec(`DELETE FROM open_streams WHERE conversation = ? AND ts = ?`, conversation, ts)
	return err
}

// StreamPieces are the pieces kept of an open message since it was last
// written down whole, in the order they came.
func (store *Store) StreamPieces(ctx context.Context, conversation, ts int64) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT piece FROM stream_pieces WHERE conversation = ? AND ts = ? ORDER BY seq`, conversation, ts)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	pieces := []string{}
	for rows.Next() {
		var piece string
		if err := rows.Scan(&piece); err != nil {
			return nil, err
		}
		pieces = append(pieces, piece)
	}
	return pieces, rows.Err()
}

// OpenStream is a message being written, in a workspace.
type OpenStream struct {
	Conversation, TS int64
	Workspace        string
}

// StaleStreams are open messages no piece came to since before, at most
// most of them.
func (store *Store) StaleStreams(ctx context.Context, before time.Time, most int) ([]OpenStream, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT conversation, ts, workspace FROM open_streams WHERE last_at < ? ORDER BY last_at LIMIT ?`, before.Unix(), most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []OpenStream{}
	for rows.Next() {
		one := OpenStream{}
		if err := rows.Scan(&one.Conversation, &one.TS, &one.Workspace); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}
