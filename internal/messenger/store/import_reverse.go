package store

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"leafen.org/leafen/internal/messenger/ids"
)

// What an import brought, by the import: its messages, its files and the
// conversations it made, so it can be taken back — as Slack's Reverse
// Import takes back what an import brought, its people apart.

// stepImportBrought notes, on each message, file and conversation an import
// brings, which import it was.
const stepImportBrought = `
ALTER TABLE messages ADD COLUMN import_job TEXT;
CREATE INDEX messages_import_job ON messages(import_job) WHERE import_job IS NOT NULL;
ALTER TABLE files ADD COLUMN import_job TEXT;
CREATE INDEX files_import_job ON files(import_job) WHERE import_job IS NOT NULL;
ALTER TABLE conversations ADD COLUMN import_job TEXT;
`

// stepBroughtIndexes has the messages and files an import brought that are
// still here read by the import from indexes of their own, the latest
// message first, those deleted leaving them — taking an import back reads a
// few at a time and no longer all it brought each time, nor again those
// deleted but kept —, and its lines of canvases' updates apart from the rest.
const stepBroughtIndexes = `
DROP INDEX messages_import_job;
CREATE INDEX messages_brought ON messages(import_job, ts) WHERE import_job IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX messages_brought_canvas_lines ON messages(import_job) WHERE import_job IS NOT NULL AND subtype = 'canvas_update';
DROP INDEX files_import_job;
CREATE INDEX files_brought ON files(import_job) WHERE import_job IS NOT NULL AND deleted_at IS NULL;
`

// MadeBy notes that an import made a conversation.
func (w *Writer) MadeBy(conversation int64, job string) error {
	_, err := w.exec(`UPDATE conversations SET import_job = ? WHERE pk = ?`, job, conversation)
	return err
}

// BroughtMessage is a message an import brought, by its conversation and
// time.
type BroughtMessage struct {
	Conversation, TS int64
}

// BroughtMessages are some of the messages an import brought that are still
// here, the latest first: a thread's replies before what they answer.
func (store *Store) BroughtMessages(ctx context.Context, job string, limit int) ([]BroughtMessage, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT conversation, ts FROM messages WHERE import_job = ? AND deleted_at IS NULL ORDER BY ts DESC LIMIT ?`, job, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	brought := []BroughtMessage{}
	for rows.Next() {
		one := BroughtMessage{}
		if err := rows.Scan(&one.Conversation, &one.TS); err != nil {
			return nil, err
		}
		brought = append(brought, one)
	}
	return brought, rows.Err()
}

// FilesBroughtBy are some of the files an import brought that are still here,
// by ID.
func (store *Store) FilesBroughtBy(ctx context.Context, job string, limit int) ([]string, error) {
	return store.idsOf(ctx, `SELECT id FROM files WHERE import_job = ? AND deleted_at IS NULL ORDER BY pk LIMIT ?`, job, limit)
}

// TakenUp says whether people took up a file an import brought since it
// came: a canvas written in (the import keeps its last edit as when it was
// made) or commented on, or the file shared in a message of their own. What
// they took up is theirs: taking the import back leaves it (KeepBrought).
func (store *Store) TakenUp(ctx context.Context, file int64) (bool, error) {
	var taken bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM canvases AS c JOIN files AS f ON f.pk = c.file WHERE c.file = ?1 AND c.edited_at > f.created_at)
		OR EXISTS (SELECT 1 FROM canvas_updates WHERE canvas = ?1) OR EXISTS (SELECT 1 FROM file_comments WHERE file = ?1)
		OR EXISTS (SELECT 1 FROM file_shares AS s JOIN messages AS m ON m.conversation = s.conversation AND m.ts = s.ts
			WHERE s.file = ?1 AND m.import_job IS NULL AND m.deleted_at IS NULL)`, file).Scan(&taken)
	return taken, err
}

// KeepBrought lets a file an import brought that people took up go on as
// theirs, no longer the import's.
func (w *Writer) KeepBrought(file int64) error {
	_, err := w.exec(`UPDATE files SET import_job = NULL WHERE pk = ?`, file)
	return err
}

// EmptiedConversations are the channels an import made that hold nothing of
// people's any more — no message, as none was written in them since, nor
// what they put at the top of one: a canvas or a list as a tab, a folder of
// links, its own canvas or list, nor a canvas or a list still here that is
// given to it, as one people took up is —, by ID; not those erased already,
// as a taking back that went on after the server started again found them.
// A direct message or a group one it made stays, emptied: it is its
// people's one conversation together, which they would open anyway.
func (store *Store) EmptiedConversations(ctx context.Context, job string) ([]string, error) {
	return store.idsOf(ctx, `SELECT c.id FROM conversations AS c WHERE c.import_job = ? AND c.is_general = 0
		AND c.kind IN ('public', 'private') AND c.erased_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM messages AS m WHERE m.conversation = c.pk AND m.deleted_at IS NULL)
		AND NOT EXISTS (SELECT 1 FROM conversation_tabs AS t WHERE t.conversation = c.pk AND t.kind IN ('canvas', 'list', 'custom'))
		AND NOT EXISTS (SELECT 1 FROM bookmarks AS b WHERE b.conversation = c.pk)
		AND NOT EXISTS (SELECT 1 FROM files AS f WHERE f.home = c.pk AND f.deleted_at IS NULL)
		AND NOT EXISTS (SELECT 1 FROM file_access AS a JOIN files AS f ON f.pk = a.file WHERE a.conversation = c.pk AND f.deleted_at IS NULL) ORDER BY c.pk`, job)
}

func (store *Store) idsOf(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ForgetGone lets go of what imports noted things of Slack's became here
// that are gone now — conversations deleted, files deleted —, so an import
// that brings them again makes them anew.
func (w *Writer) ForgetGone() error {
	_, err := w.exec(`DELETE FROM import_id_map WHERE target_kind = 'conversation' AND target_id IN (SELECT id FROM conversations WHERE erased_at IS NOT NULL)
		OR target_kind = 'file' AND target_id IN (SELECT id FROM files WHERE deleted_at IS NOT NULL)`)
	return err
}

// ImportsRemoving are the imports whose taking back was under way.
func (store *Store) ImportsRemoving(ctx context.Context) ([]Import, error) {
	return store.imports(ctx, `WHERE json_valid(progress) AND json_extract(progress, '$.removing') > 0 ORDER BY created_at`)
}

// ImportedCanvas makes a canvas of an export as it was, by its ID there
// where nothing here has it, noted as the import's.
func (w *Writer) ImportedCanvas(wanted string, owner int64, org, title string, state []byte, words string, at time.Time, job string) (File, error) {
	id, err := w.free("files", wanted, func() (string, error) { return ids.New(ids.File) })
	if err != nil {
		return File{}, err
	}
	file, err := w.NewCanvas(id, owner, org, title, 0, state, words, at)
	if err != nil {
		return file, err
	}
	_, err = w.exec(`UPDATE files SET import_job = ? WHERE pk = ?`, job, file.PK)
	return file, err
}

// CanvasLines are, by canvas, the conversations an import's lines of the
// canvases' updates are in — each was a tab there —, all read at once.
func (store *Store) CanvasLines(ctx context.Context, job string) (map[string][]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT json_extract(metadata, '$.canvas'), conversation FROM messages
		WHERE import_job = ? AND subtype = 'canvas_update' AND json_valid(metadata)`, job)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lines := map[string][]int64{}
	for rows.Next() {
		var canvas sql.NullString
		var conversation int64
		if err := rows.Scan(&canvas, &conversation); err != nil {
			return nil, err
		}
		if canvas.Valid && !slices.Contains(lines[canvas.String], conversation) {
			lines[canvas.String] = append(lines[canvas.String], conversation)
		}
	}
	return lines, rows.Err()
}
