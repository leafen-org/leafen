package store

// What the hourly clean-up lets go of, found by where it was said: each
// conversation goes by its own rule, else that of the workspaces it is in,
// and only what is past its rule is read, by the conversation's index —
// never every message of the organization. A file goes once every
// conversation it is shared in would let it go; one shared nowhere any more
// is found by when it came to be so.

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

// stepRetentionPlaces marks a file the moment it is shared nowhere any more,
// and lets a deleted file whose bytes a hold keeps be found.
const stepRetentionPlaces = `
ALTER TABLE files ADD COLUMN loose_at INTEGER;
ALTER TABLE files ADD COLUMN loose_from INTEGER;
UPDATE files SET loose_at = updated_at WHERE deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM file_shares WHERE file = files.pk);
CREATE INDEX files_loose ON files(org, created_at) WHERE loose_at IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX files_deleted_kept ON files(pk) WHERE deleted_at IS NOT NULL AND stored_key IS NOT NULL;
CREATE TRIGGER file_shares_gone AFTER DELETE ON file_shares
	WHEN NOT EXISTS (SELECT 1 FROM file_shares WHERE file = OLD.file)
	BEGIN UPDATE files SET loose_at = unixepoch(), loose_from = OLD.conversation WHERE pk = OLD.file AND loose_at IS NULL; END;
CREATE TRIGGER file_shares_made AFTER INSERT ON file_shares
	BEGIN UPDATE files SET loose_at = NULL, loose_from = NULL WHERE pk = NEW.file AND loose_at IS NOT NULL; END;
`

// heldFile says whether a hold in force covers a file, f: one its custodian
// uploaded in its span, or one shared in a message it covers.
const heldFile = `(EXISTS (SELECT 1 FROM legal_holds AS h JOIN legal_hold_custodians AS k ON k.hold = h.id
		WHERE h.org = f.org AND h.released_at IS NULL AND k.user = f.user
			AND (h.starts_at IS NULL OR f.created_at >= h.starts_at) AND (h.ends_at IS NULL OR f.created_at < h.ends_at))
	OR EXISTS (SELECT 1 FROM file_shares AS fs JOIN messages AS m ON m.conversation = fs.conversation AND m.ts = fs.ts
		WHERE fs.file = f.pk AND ` + heldMessage + `))`

// RetentionPlace is a conversation as its rule is worked out: a rule of its
// own, whether it was deleted whole, and the workspaces it is in (none for
// a direct message).
type RetentionPlace struct {
	PK int64
	// Kind is the conversation's: public, private, im or mpim.
	Kind       string
	Own        sql.NullInt64
	Erased     bool
	Workspaces []string
}

// RetentionPlaces are an organization's conversations, as their rules are
// worked out.
func (store *Store) RetentionPlaces(ctx context.Context, org string) ([]RetentionPlace, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT c.pk, c.kind, c.retention_messages_days, c.erased_at IS NOT NULL, ifnull(group_concat(cw.workspace), '')
		FROM conversations AS c LEFT JOIN conversation_workspaces AS cw ON cw.conversation = c.pk WHERE c.org = ? GROUP BY c.pk`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	places := []RetentionPlace{}
	for rows.Next() {
		one := RetentionPlace{}
		var workspaces string
		if err := rows.Scan(&one.PK, &one.Kind, &one.Own, &one.Erased, &workspaces); err != nil {
			return nil, err
		}
		if workspaces != "" {
			one.Workspaces = strings.Split(workspaces, ",")
		}
		places = append(places, one)
	}
	return places, rows.Err()
}

// OutdatedIn are a conversation's messages written before a time, the
// oldest first, at most limit: what a hold covers stays.
func (store *Store) OutdatedIn(ctx context.Context, conversation, before int64, limit int) ([]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT m.ts FROM messages AS m WHERE m.conversation = ?1 AND m.lane IN (0, 1)
		AND m.ts < ?2 AND m.deleted_at IS NULL AND NOT `+heldMessage+` ORDER BY m.ts LIMIT ?3`, conversation, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	times := []int64{}
	for rows.Next() {
		var ts int64
		if err := rows.Scan(&ts); err != nil {
			return nil, err
		}
		times = append(times, ts)
	}
	return times, rows.Err()
}

// ForgetTimes lets go whole of a conversation's messages at the times
// given, once deleted, and of the first messages of their threads that
// nothing stands under any more: as Forget, for those alone.
func (w *Writer) ForgetTimes(conversation int64, times []int64) error {
	if len(times) == 0 {
		return nil
	}
	list, err := json.Marshal(times)
	if err != nil {
		return err
	}
	_, err = w.exec(`DELETE FROM messages WHERE conversation = ?1 AND deleted_at IS NOT NULL
		AND (ts IN (SELECT value FROM json_each(?2))
			OR ts IN (SELECT thread_ts FROM messages AS t WHERE t.conversation = ?1 AND t.ts IN (SELECT value FROM json_each(?2)) AND t.thread_ts IS NOT NULL))
		AND NOT EXISTS (SELECT 1 FROM messages AS r WHERE r.conversation = ?1 AND r.thread_ts = messages.ts AND r.ts != messages.ts AND r.deleted_at IS NULL)
		AND NOT EXISTS (SELECT 1 FROM message_edits AS e WHERE e.conversation = ?1 AND e.ts = messages.ts)`, conversation, string(list))
	return err
}

// FileDue is a file the clean-up may let go of: when it was made, and the
// conversations it is shared in — or, shared nowhere any more, the last it
// was (none when that isn't known). Held says it stands in a canvas, a list or
// a comment on one besides, which are in no conversation.
type FileDue struct {
	PK        int64
	ID        string
	CreatedAt int64
	Places    []int64
	Held      bool
}

// OutdatedFilesIn are the files shared in a conversation made before a
// time, at most limit, with every conversation each is shared in: what a
// hold covers stays.
func (store *Store) OutdatedFilesIn(ctx context.Context, conversation, before int64, after FileDue, limit int) ([]FileDue, error) {
	return store.filesDue(ctx, `f.pk IN (SELECT file FROM file_shares WHERE conversation = ?1 AND ts < ?2 * 1000000) AND f.created_at < ?2`, conversation, before, after, limit)
}

// LooseFiles are an organization's files shared nowhere any more, made
// before a time, at most limit: what a hold covers stays.
func (store *Store) LooseFiles(ctx context.Context, org string, before int64, after FileDue, limit int) ([]FileDue, error) {
	return store.filesDue(ctx, `f.org = ?1 AND f.created_at < ?2 AND f.loose_at IS NOT NULL`, org, before, after, limit)
}

// filesDue are files due by a rule, the oldest first, after one read before
// (its time and number; none for the first page): what a sweep kept is gone
// past, not read again in the same sweep. One a scheduled message waits with
// isn't due (awaited).
func (store *Store) filesDue(ctx context.Context, which string, place any, before int64, after FileDue, limit int) ([]FileDue, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT f.pk, f.id, f.created_at,
			CASE WHEN f.loose_at IS NULL THEN (SELECT json_group_array(conversation) FROM file_shares WHERE file = f.pk)
				WHEN f.loose_from IS NULL THEN '[]' ELSE json_array(f.loose_from) END,
			EXISTS (SELECT 1 FROM canvas_files WHERE file = f.pk) OR EXISTS (SELECT 1 FROM list_files WHERE file = f.pk) OR EXISTS (SELECT 1 FROM comment_files WHERE file = f.pk)
		FROM files AS f WHERE `+which+` AND f.deleted_at IS NULL AND f.filetype NOT IN ('quip', 'list')
			AND NOT `+heldFile+` AND NOT `+awaited+` AND (f.created_at, f.pk) > (?4, ?5) ORDER BY f.created_at, f.pk LIMIT ?3`, place, before, limit, after.CreatedAt, after.PK)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := []FileDue{}
	for rows.Next() {
		one := FileDue{}
		var places string
		if err := rows.Scan(&one.PK, &one.ID, &one.CreatedAt, &places, &one.Held); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(places), &one.Places); err != nil {
			return nil, err
		}
		files = append(files, one)
	}
	return files, rows.Err()
}
