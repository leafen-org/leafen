package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"leafen.org/leafen/internal/filenames"
)

// File is a file someone shared: its ID (F…), who and which organization,
// its name and title, what it is, its size and its bytes' key in the
// server's large-file folder; a deleted one keeps its row, emptied.
type File struct {
	PK        int64
	ID        string
	User      int64
	Org       string
	Name      string
	Title     string
	Mimetype  string
	Filetype  string
	Size      int64
	StoredKey string
	CreatedAt int64
	Deleted   bool
	// Media is what a clip says of itself (Media, as JSON), "" for a plain
	// file; ThumbKey its still picture's key, "" for none.
	Media    string
	ThumbKey string
	// Home is the conversation a canvas is the own one of, 0 for none, and
	// Everyone what those with its link may do ("", "read", "write").
	Home     int64
	Everyone string
	// OwnerShares says its owner alone may share it, a canvas or a list.
	OwnerShares bool
	// EveryoneComments says whether who reads a canvas by its link alone may
	// comment on it.
	EveryoneComments bool
	// App is the app that keeps it elsewhere, External its ID there and URL
	// where it is; "" for a file the messenger keeps.
	App, External, URL string
	// PublicAt is when its link for anyone was made, in microseconds, 0 for
	// none (public_files.go).
	PublicAt int64
	// Alt is what a picture shows, in words (Slack's alt_txt), "" for none.
	Alt string
	// Hidden says a rule on what must not leak hid it: nobody reads it until
	// an administrator shows it again.
	Hidden bool
}

// stepClips keeps what a recorded clip is: how long, the shape of its sound
// and that it was recorded here (files.media).
const stepClips = `
ALTER TABLE files ADD COLUMN media TEXT NOT NULL DEFAULT '';
`

// Upload is a file on its way in: its address was given (StartUpload), its
// bytes may have come (Uploaded), and it becomes a file when completed.
type Upload struct {
	ID        string
	User      int64
	Filename  string
	Length    int64
	StoredKey string
	CreatedAt int64
}

const fileColumns = `f.pk, f.id, ifnull(f.user, 0), f.org, f.name, f.title, f.mimetype, f.filetype, f.size, ifnull(f.stored_key, ''),
	f.created_at, f.deleted_at IS NOT NULL, f.media, ifnull(f.thumb_key, ''), ifnull(f.home, 0), f.everyone, f.owner_shares,
	ifnull(f.remote_app, ''), ifnull(f.external_id, ''), ifnull(f.external_url, ''), ifnull(f.public_at, 0), f.alt_txt, f.hidden, f.everyone_comments`

func scanFile(scan func(...any) error) (File, error) {
	file := File{}
	err := scan(&file.PK, &file.ID, &file.User, &file.Org, &file.Name, &file.Title, &file.Mimetype, &file.Filetype, &file.Size,
		&file.StoredKey, &file.CreatedAt, &file.Deleted, &file.Media, &file.ThumbKey, &file.Home, &file.Everyone, &file.OwnerShares,
		&file.App, &file.External, &file.URL, &file.PublicAt, &file.Alt, &file.Hidden, &file.EveryoneComments)
	return file, err
}

// StartUpload keeps an upload's address: whose, its name and how many bytes
// it brings. A file's name and title are kept as every file name is
// (filenames.Kept), whichever road they come by.
func (w *Writer) StartUpload(id string, user int64, filename string, length int64, at time.Time) error {
	_, err := w.exec(`INSERT INTO file_uploads (id, user, filename, length, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, user, filenames.Kept(filename), length, at.Unix())
	return err
}

// Upload is an upload by its ID.
func (store *Store) Upload(ctx context.Context, id string) (Upload, error) {
	upload := Upload{}
	var key sql.NullString
	err := store.db.QueryRowContext(ctx, `SELECT id, user, filename, length, stored_key, created_at FROM file_uploads WHERE id = ?`, id).
		Scan(&upload.ID, &upload.User, &upload.Filename, &upload.Length, &key, &upload.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return upload, ErrNotFound
	}
	upload.StoredKey = key.String
	return upload, err
}

// Uploaded keeps where an upload's bytes went, once: false when they had
// come already.
func (w *Writer) Uploaded(id, key string) (bool, error) {
	result, err := w.exec(`UPDATE file_uploads SET stored_key = ? WHERE id = ? AND stored_key IS NULL`, key, id)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed == 1, err
}

// CompleteUpload makes a person's upload whose bytes came a file of an
// organization, by the upload's ID, and forgets the upload.
func (w *Writer) CompleteUpload(id string, user int64, org, title, mimetype, filetype string, at time.Time) (File, error) {
	var name, key, alt string
	var length int64
	err := w.row(`SELECT filename, length, ifnull(stored_key, ''), alt_txt FROM file_uploads WHERE id = ? AND user = ?`, id, user).Scan(&name, &length, &key, &alt)
	if errors.Is(err, sql.ErrNoRows) {
		return File{}, ErrNotFound
	}
	if err != nil {
		return File{}, err
	}
	if key == "" {
		return File{}, ErrNotUploaded
	}
	if title = filenames.Kept(title); title == "" {
		title = name
	}
	result, err := w.exec(`INSERT INTO files (id, user, org, name, title, mimetype, filetype, size, stored_key, search_terms, created_at, updated_at, alt_txt)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, user, org, name, title, mimetype, filetype, length, key,
		searchTerms(name+" "+title), at.Unix(), at.Unix(), alt)
	if err != nil {
		return File{}, err
	}
	if _, err := w.exec(`DELETE FROM file_uploads WHERE id = ?`, id); err != nil {
		return File{}, err
	}
	if err := w.noteDay(user, 0, use{files: 1}); err != nil {
		return File{}, err
	}
	pk, err := result.LastInsertId()
	return File{PK: pk, ID: id, User: user, Org: org, Name: name, Title: title, Mimetype: mimetype, Filetype: filetype, Size: length,
		StoredKey: key, CreatedAt: at.Unix(), Alt: alt}, err
}

// SetMedia makes a file a clip: what it says of itself, and its still
// picture — another upload of the person's (its ID, "" for none), which is
// no file of its own then.
func (w *Writer) SetMedia(file *File, media, thumb string) error {
	key, err := w.takeUpload(thumb, file.User)
	if err != nil {
		return err
	}
	if _, err := w.exec(`UPDATE files SET media = ?, thumb_key = nullif(?, ''), mimetype = ? WHERE pk = ?`, media, key, file.Mimetype, file.PK); err != nil {
		return err
	}
	file.Media, file.ThumbKey = media, key
	return nil
}

// SetFileStill has a picture put up by a file's own person take the place of its still.
func (w *Writer) SetFileStill(file *File, thumb string) error {
	key, err := w.takeUpload(thumb, file.User)
	if err != nil {
		return err
	}
	_, err = w.exec(`UPDATE files SET thumb_key = nullif(?, '') WHERE pk = ?`, key, file.PK)
	file.ThumbKey = key
	return err
}

// takeUpload takes the bytes someone put up for what they are of now, by their
// key; "" for no upload.
func (w *Writer) takeUpload(id string, user int64) (string, error) {
	if id == "" {
		return "", nil
	}
	key := ""
	err := w.row(`SELECT ifnull(stored_key, '') FROM file_uploads WHERE id = ? AND user = ?`, id, user).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err == nil && key == "" {
		err = ErrNotUploaded
	}
	if err == nil {
		_, err = w.exec(`DELETE FROM file_uploads WHERE id = ?`, id)
	}
	return key, err
}

// ErrNotUploaded is an upload completed before its bytes came.
var ErrNotUploaded = errors.New("messenger store: the upload's bytes haven't come")

// ShareFile puts a file on a message, which then has files (MarkFile).
func (w *Writer) ShareFile(file, conversation, ts, by int64, at time.Time) error {
	shared, err := w.exec(`INSERT INTO file_shares (file, conversation, ts, shared_by, shared_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT DO NOTHING`, file, conversation, ts, by, at.Unix())
	if err != nil {
		return err
	}
	if fresh, err := shared.RowsAffected(); err != nil {
		return err
	} else if fresh > 0 {
		if err := w.lookAtFile(file, conversation, ts, by); err != nil {
			return err
		}
	}
	if _, err = w.exec(`UPDATE messages SET marks = marks | ? WHERE conversation = ? AND ts = ?`, MarkFile, conversation, ts); err != nil {
		return err
	}
	_, err = w.TabCame(conversation, "files", at)
	return err
}

// ShareOriginals shares, on a message that forwards others (its share
// attachments), the files those had, as far as they are still there.
func (w *Writer) ShareOriginals(attachments string, conversation, ts, by int64, at time.Time) error {
	type share struct {
		Files []struct {
			ID string `json:"id"`
		} `json:"files"`
		Attachments []json.RawMessage `json:"attachments"`
	}
	var list []json.RawMessage
	if attachments == "" || json.Unmarshal([]byte(attachments), &list) != nil {
		return nil
	}
	for len(list) > 0 {
		one := share{}
		if json.Unmarshal(list[0], &one) != nil {
			one = share{}
		}
		list = append(list[1:], one.Attachments...)
		for _, file := range one.Files {
			var pk int64
			err := w.row(`SELECT pk FROM files WHERE id = ? AND deleted_at IS NULL`, file.ID).Scan(&pk)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if err := w.ShareFile(pk, conversation, ts, by, at); err != nil {
				return err
			}
		}
	}
	return nil
}

// FileByID is a file by its ID.
func (store *Store) FileByID(ctx context.Context, id string) (File, error) {
	file, err := scanFile(store.db.QueryRowContext(ctx, `SELECT `+fileColumns+` FROM files AS f WHERE f.id = ?`, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return file, ErrNotFound
	}
	return file, err
}

// FileByPK is a file by its number.
func (store *Store) FileByPK(ctx context.Context, pk int64) (File, error) {
	file, err := scanFile(store.db.QueryRowContext(ctx, `SELECT `+fileColumns+` FROM files AS f WHERE f.pk = ?`, pk).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return file, ErrNotFound
	}
	return file, err
}

// FileShare is a message a file is on.
type FileShare struct {
	Conversation int64
	TS           int64
}

// FileShares are the messages a file is on.
func (store *Store) FileShares(ctx context.Context, file int64) ([]FileShare, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT conversation, ts FROM file_shares WHERE file = ? ORDER BY shared_at`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	shares := []FileShare{}
	for rows.Next() {
		share := FileShare{}
		if err := rows.Scan(&share.Conversation, &share.TS); err != nil {
			return nil, err
		}
		shares = append(shares, share)
	}
	return shares, rows.Err()
}

// hasContent says whether a file, f, has anything of its own left: its
// bytes, or a canvas's or a list's words.
const hasContent = `(f.stored_key IS NOT NULL OR EXISTS (SELECT 1 FROM canvases WHERE file = f.pk) OR EXISTS (SELECT 1 FROM lists WHERE file = f.pk))`

// DeleteFile deletes a file: it is gone for everyone, from the messages it was
// on, which are answered, and the tabs it had. What it held — its bytes, or a
// canvas's or a list's words and versions — goes with it unless a hold or a
// rule keeps it (keptFile), whatever kind of file it is, or it may be put back
// yet (DeleteForNow).
func (w *Writer) DeleteFile(file int64, at time.Time) ([]FileShare, error) {
	return w.deleteFile(file, at, false)
}

func (w *Writer) deleteFile(file int64, at time.Time, forNow bool) ([]FileShare, error) {
	var kept bool
	if err := w.row(`SELECT `+keptFile+` FROM files AS f WHERE f.pk = ? AND f.deleted_at IS NULL`, file).Scan(&kept); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if err := w.noticeFile(file); err != nil {
		return nil, err
	}
	shares, err := w.sharesOf(file)
	if err != nil {
		return nil, err
	}
	if _, err := w.exec(`DELETE FROM conversation_tabs WHERE kind IN ('canvas', 'list', 'custom') AND target = (SELECT id FROM files WHERE pk = ?)`, file); err != nil {
		return nil, err
	}
	if _, err := w.exec(`DELETE FROM bookmarks WHERE type = 'file' AND entity = (SELECT id FROM files WHERE pk = ?)`, file); err != nil {
		return nil, err
	}
	// What was deleted from a list before it isn't put back with it.
	if _, err := w.exec(`DELETE FROM list_items_gone WHERE list = ?`, file); err != nil {
		return nil, err
	}
	// A canvas or a list is kept from when it last changed, not from when it
	// was deleted.
	if _, err := w.exec(`UPDATE files SET deleted_at = ?, external_id = NULL, external_url = NULL, search_terms = '', updated_at = iif(filetype IN `+givenKinds+`, updated_at, ?)
		WHERE pk = ?`, at.Unix(), at.Unix(), file); err != nil {
		return nil, err
	}
	if _, err := w.exec(`DELETE FROM files_stood WHERE file = ?`, file); err != nil {
		return nil, err
	}
	if kept || forNow {
		return shares, nil
	}
	if err := w.dropContent(`[` + strconv.FormatInt(file, 10) + `]`); err != nil {
		return nil, err
	}
	for _, share := range shares {
		if _, err := w.exec(`UPDATE messages SET marks = marks & ~? WHERE conversation = ? AND ts = ?
			AND NOT EXISTS (SELECT 1 FROM file_shares WHERE conversation = ? AND ts = ?)`,
			MarkFile, share.Conversation, share.TS, share.Conversation, share.TS); err != nil {
			return nil, err
		}
	}
	return shares, nil
}

// dropContent lets go of what deleted files (a JSON list of their numbers)
// held: their bytes, a canvas's or a list's words and versions, whom they
// were given to, where they were shared and what was said of them.
func (w *Writer) dropContent(list string) error {
	for _, drop := range []string{`UPDATE files SET stored_key = NULL, preview_key = NULL, thumb_key = NULL WHERE pk IN (SELECT value FROM json_each(?))`,
		`DELETE FROM canvases WHERE file IN (SELECT value FROM json_each(?))`, `DELETE FROM lists WHERE file IN (SELECT value FROM json_each(?))`,
		`DELETE FROM file_access WHERE file IN (SELECT value FROM json_each(?))`, `DELETE FROM file_shares WHERE file IN (SELECT value FROM json_each(?))`,
		`DELETE FROM file_comments WHERE file IN (SELECT value FROM json_each(?))`, `DELETE FROM comment_files WHERE file IN (SELECT value FROM json_each(?))`,
		`DELETE FROM files_stood WHERE holder IN (SELECT value FROM json_each(?))`} {
		if _, err := w.exec(drop, list); err != nil {
			return err
		}
	}
	return nil
}

// dropDeleted lets go of what some deleted files a condition is true of
// (said of the file, f) still held, and says how many they were.
func (w *Writer) dropDeleted(which string, args ...any) (int64, error) {
	var list string
	var went int64
	if err := w.row(`SELECT json_group_array(pk), count(*) FROM (SELECT f.pk FROM files AS f WHERE f.deleted_at IS NOT NULL AND `+hasContent+` AND `+which+` LIMIT ?)`,
		args...).Scan(&list, &went); err != nil || went == 0 {
		return 0, err
	}
	return went, w.dropContent(list)
}

// ForgetUploads lets go of uploads never completed — taken out of the box,
// or the box closed — begun before a time, a few at once: their bytes are
// then held by nothing. Those waiting in a draft stay with it.
func (w *Writer) ForgetUploads(before time.Time, most int) (int64, error) {
	result, err := w.exec(`DELETE FROM file_uploads WHERE id IN (SELECT id FROM file_uploads WHERE created_at < ?
		AND id NOT IN (SELECT json_extract(waiting.value, '$.id') FROM drafts AS d, json_each(d.files) AS waiting WHERE d.deleted_at IS NULL AND d.files != '[]')
		AND id NOT IN (SELECT json_extract(waiting.value, '$.thumb') FROM drafts AS d, json_each(d.files) AS waiting
			WHERE d.deleted_at IS NULL AND d.files != '[]' AND json_extract(waiting.value, '$.thumb') IS NOT NULL)
		ORDER BY created_at LIMIT ?)`, before.Unix(), most)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// gatherFiles reads the files of a page of one conversation's messages,
// for those its marks say have any.
func (store *Store) gatherFiles(ctx context.Context, conversation int64, page []Stored) error {
	at := map[int64]int{}
	for i, message := range page {
		if message.Marks&MarkFile != 0 {
			at[message.TS] = i
		}
	}
	if len(at) == 0 {
		return nil
	}
	times := make([]int64, 0, len(at))
	for ts := range at {
		times = append(times, ts)
	}
	list, _ := json.Marshal(times)
	rows, err := store.db.QueryContext(ctx, `SELECT s.ts, `+fileColumns+` FROM file_shares AS s JOIN files AS f ON f.pk = s.file
		WHERE s.conversation = ? AND s.ts IN (SELECT value FROM json_each(?)) AND f.deleted_at IS NULL ORDER BY s.ts, s.shared_at, f.pk`, conversation, string(list))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ts int64
		file, err := scanFile(func(dest ...any) error { return rows.Scan(append([]any{&ts}, dest...)...) })
		if err != nil {
			return err
		}
		page[at[ts]].Files = append(page[at[ts]].Files, file)
	}
	return rows.Err()
}

// gather reads what a page of messages has beside its words: reactions and
// files.
func (store *Store) gather(ctx context.Context, conversation int64, page []Stored) error {
	if err := store.gatherReactions(ctx, conversation, page); err != nil {
		return err
	}
	return store.gatherFiles(ctx, conversation, page)
}

// sharesOf are where a file is shared.
func (w *Writer) sharesOf(file int64) ([]FileShare, error) {
	stmt, err := w.prepare(`SELECT conversation, ts FROM file_shares WHERE file = ?`)
	if err != nil {
		return nil, err
	}
	rows, err := stmt.QueryContext(w.ctx, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	shares := []FileShare{}
	for rows.Next() {
		share := FileShare{}
		if err := rows.Scan(&share.Conversation, &share.TS); err != nil {
			return nil, err
		}
		shares = append(shares, share)
	}
	return shares, rows.Err()
}

// ReleaseHeldFiles lets go of what deleted files a hold or a rule kept, once
// none does any more, some at once, and says how many went.
func (w *Writer) ReleaseHeldFiles(limit int) (int64, error) {
	return w.dropDeleted(`NOT `+keptFile+` AND NOT `+restorable, limit)
}

// KeptDeleted are the files deleted from a conversation's messages between
// two times whose bytes or words a hold keeps, by message.
func (store *Store) KeptDeleted(ctx context.Context, conversation, after, before int64) (map[int64][]File, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT s.ts, `+fileColumns+` FROM file_shares AS s JOIN files AS f ON f.pk = s.file
		WHERE s.conversation = ? AND s.ts > ? AND s.ts < ? AND f.deleted_at IS NOT NULL AND `+hasContent+` ORDER BY s.ts, f.pk`, conversation, after, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	kept := map[int64][]File{}
	for rows.Next() {
		var ts int64
		file, err := scanFile(func(dest ...any) error { return rows.Scan(append([]any{&ts}, dest...)...) })
		if err != nil {
			return nil, err
		}
		kept[ts] = append(kept[ts], file)
	}
	return kept, rows.Err()
}
