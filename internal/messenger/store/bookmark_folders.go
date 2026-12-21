package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// The folders a conversation keeps links and files in, each a tab at its
// top, as Slack's: a folder is a bookmark of its own kind, what it holds are
// bookmarks whose parent it is, and its tab's target is the folder. One
// whose name is "" is the folder the first link made, named by the screens
// in their reader's language.
const (
	BookmarkLink   = "link"
	BookmarkFile   = "file"
	BookmarkFolder = "folder"
)

// FolderTab is the kind a folder's tab has.
const FolderTab = "bookmarks"

// stepBookmarkFolders puts the links kept before there were folders — by the
// Web API alone, shown nowhere — in a folder of their conversation's, with
// its tab after the others.
const stepBookmarkFolders = `
CREATE INDEX bookmarks_parent ON bookmarks(parent) WHERE parent IS NOT NULL;
INSERT INTO bookmarks (id, conversation, title, type, position, created_at, updated_at)
	SELECT 'Bk' || upper(hex(randomblob(5))), conversation, '', 'folder', 0, min(created_at), max(updated_at)
	FROM bookmarks WHERE type = 'link' AND parent IS NULL GROUP BY conversation;
UPDATE bookmarks SET parent = (SELECT f.id FROM bookmarks AS f WHERE f.conversation = bookmarks.conversation AND f.type = 'folder')
	WHERE type = 'link' AND parent IS NULL;
INSERT INTO conversation_tabs (id, conversation, kind, target, position, created_at)
	SELECT 'Ct' || upper(hex(randomblob(6))), f.conversation, 'bookmarks', f.id,
		(SELECT ifnull(max(t.position), 0) + 1 FROM conversation_tabs AS t WHERE t.conversation = f.conversation), f.created_at
	FROM bookmarks AS f WHERE f.type = 'folder';
`

// AddFolder makes a folder and its tab, after the conversation's others.
func (w *Writer) AddFolder(conversation, user int64, title, tab string, at time.Time) (Bookmark, error) {
	folder, err := w.AddBookmark(conversation, user, Bookmark{Title: title, Type: BookmarkFolder, CreatedAt: at.Unix(), UpdatedAt: at.Unix()})
	if err != nil {
		return folder, err
	}
	_, err = w.AddTab(tab, conversation, FolderTab, folder.ID, "", user, at)
	return folder, err
}

// SharedIn says whether a file is on a message of a conversation.
func (store *Store) SharedIn(ctx context.Context, file, conversation int64) (bool, error) {
	var shared bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM file_shares WHERE file = ? AND conversation = ?)`, file, conversation).Scan(&shared)
	return shared, err
}

// FirstFolder is the folder of a conversation's a link goes in when none is
// named: its first; ErrNotFound where it has none.
func (w *Writer) FirstFolder(conversation int64) (string, error) {
	var id string
	err := w.row(`SELECT b.id FROM bookmarks AS b JOIN conversation_tabs AS t ON t.conversation = b.conversation AND t.kind = 'bookmarks' AND t.target = b.id
		WHERE b.conversation = ? AND b.type = 'folder' ORDER BY t.position, b.position LIMIT 1`, conversation).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// RemoveFolder takes a folder away with what it holds and its tab; the files
// in it stay where they were shared.
func (w *Writer) RemoveFolder(conversation int64, id string) error {
	for _, statement := range []string{
		`DELETE FROM bookmarks WHERE conversation = ?1 AND parent = ?2`,
		`DELETE FROM bookmarks WHERE conversation = ?1 AND id = ?2 AND type = 'folder'`,
		`DELETE FROM conversation_tabs WHERE conversation = ?1 AND kind = 'bookmarks' AND target = ?2`,
	} {
		if _, err := w.exec(statement, conversation, id); err != nil {
			return err
		}
	}
	return nil
}

// MoveBookmark puts a link or a file at the end of another folder.
func (w *Writer) MoveBookmark(one Bookmark, folder string, user int64, at time.Time) error {
	_, err := w.exec(`UPDATE bookmarks SET parent = ?1, position = (SELECT ifnull(max(position), 0) + 1 FROM bookmarks WHERE parent = ?1), updated_by = ?3, updated_at = ?4
		WHERE id = ?2 AND type != 'folder'`, folder, one.ID, user, at.Unix())
	return err
}
