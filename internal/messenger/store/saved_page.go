package store

import (
	"context"
	"math"
)

// SavedPlace is where a page of a person's saved items ends: the last one's
// time saved and its row, the next page beginning after it. The zero place
// is before the first.
type SavedPlace struct{ At, ID int64 }

// SavedEntry is one thing a person saved and hasn't finished: a message
// (Message, in Conversation) or a file (File, its ID), and where it stands.
type SavedEntry struct {
	Place        SavedPlace
	Conversation string
	Message      Stored
	File         string
}

// savedKept keeps to a person's saved items still there, of a kind
// (?4: "message", "file", "" for both): a file not deleted, a message not
// deleted — known by its conversation's index, its words never read.
const savedKept = `s.user = ?1 AND s.state = 'in_progress'
	AND (?4 = '' OR ?4 = CASE WHEN s.file IS NULL THEN 'message' ELSE 'file' END)
	AND CASE WHEN s.file IS NOT NULL THEN EXISTS (SELECT 1 FROM files AS f WHERE f.id = s.file AND f.deleted_at IS NULL)
		ELSE EXISTS (SELECT 1 FROM messages AS m WHERE m.conversation = s.conversation AND m.lane IN (0, 1) AND m.ts = s.ts
			AND m.deleted_at IS NULL) END`

// SavedPage are the things a person saved and hasn't finished, the newest
// saved first: of a kind ("message", "file", "" for both), after a place,
// past skip of them, at most most; and whether more come after. Only the
// page's messages are read, without what they carry beside their words.
func (store *Store) SavedPage(ctx context.Context, user int64, kind string, after SavedPlace, skip, most int) ([]SavedEntry, bool, error) {
	if after == (SavedPlace{}) {
		after = SavedPlace{At: math.MaxInt64, ID: math.MaxInt64}
	}
	rows, err := store.db.QueryContext(ctx, `SELECT s.id, s.saved_at, ifnull(s.file, ''), ifnull(s.conversation, 0), ifnull(s.ts, 0),
			ifnull((SELECT c.id FROM conversations AS c WHERE c.pk = s.conversation), '')
		FROM saved_items AS s WHERE `+savedKept+` AND (s.saved_at, s.id) < (?2, ?3)
		ORDER BY s.saved_at DESC, s.id DESC LIMIT ?5 OFFSET ?6`, user, after.At, after.ID, kind, most+1, skip)
	if err != nil {
		return nil, false, err
	}
	entries := []SavedEntry{}
	times := map[int64][]int64{}
	for rows.Next() {
		entry := SavedEntry{}
		var conversation, ts int64
		if err := rows.Scan(&entry.Place.ID, &entry.Place.At, &entry.File, &conversation, &ts, &entry.Conversation); err != nil {
			rows.Close()
			return nil, false, err
		}
		entry.Message.Conversation, entry.Message.TS = conversation, ts
		if entry.File == "" {
			times[conversation] = append(times[conversation], ts)
		}
		entries = append(entries, entry)
	}
	if err := rows.Close(); err != nil {
		return nil, false, err
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	more := len(entries) > most
	if more {
		entries = entries[:most]
	}
	read := map[[2]int64]Stored{}
	for conversation, at := range times {
		messages, err := store.MessagesAt(ctx, conversation, at)
		if err != nil {
			return nil, false, err
		}
		for _, message := range messages {
			read[[2]int64{conversation, message.TS}] = message
		}
	}
	kept := entries[:0]
	for _, entry := range entries {
		if entry.File == "" {
			message, there := read[[2]int64{entry.Message.Conversation, entry.Message.TS}]
			// Deleted between the two reads.
			if !there || message.Deleted {
				continue
			}
			entry.Message = message
		}
		kept = append(kept, entry)
	}
	return kept, more, nil
}

// SavedCount is how many things a person saved and hasn't finished, of a
// kind as SavedPage has them.
func (store *Store) SavedCount(ctx context.Context, user int64, kind string) (int, error) {
	var count int
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM saved_items AS s WHERE `+savedKept, user, nil, nil, kind).Scan(&count)
	return count, err
}
