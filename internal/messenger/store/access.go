package store

import (
	"context"
	"database/sql"
	"errors"
)

// stepOwnerShares keeps which canvases and lists their owners alone share.
const stepOwnerShares = `ALTER TABLE files ADD COLUMN owner_shares INTEGER NOT NULL DEFAULT 0;`

// FileGrant is someone besides its owner who may open a canvas or a list: a
// person or a conversation's members, and whether they may edit it ("read",
// "write") — and, of a canvas they read, comment on it.
type FileGrant struct {
	User         int64
	Conversation int64
	Access       string
	Comments     bool
}

// FileGrants are who a canvas or a list is given to.
func (store *Store) FileGrants(ctx context.Context, file int64) ([]FileGrant, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT ifnull(user, 0), ifnull(conversation, 0), access, comments FROM file_access WHERE file = ? ORDER BY rowid`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := []FileGrant{}
	for rows.Next() {
		grant := FileGrant{}
		if err := rows.Scan(&grant.User, &grant.Conversation, &grant.Access, &grant.Comments); err != nil {
			return nil, err
		}
		grants = append(grants, grant)
	}
	return grants, rows.Err()
}

// GrantFile lets a person, or a conversation's members, open a canvas or a
// list; an access of "" takes it back — from a conversation whose own canvas it
// was, that too: it is then its owner's, and the conversation may begin another.
func (w *Writer) GrantFile(file int64, grant FileGrant) error {
	if err := w.noticeFile(file); err != nil {
		return err
	}
	column, whom := "user", grant.User
	if grant.Conversation != 0 {
		column, whom = "conversation", grant.Conversation
	}
	if _, err := w.exec(`DELETE FROM file_access WHERE file = ? AND `+column+` = ?`, file, whom); err != nil {
		return err
	}
	if grant.Access == "" {
		if grant.Conversation == 0 {
			return nil
		}
		_, err := w.exec(`UPDATE files SET home = NULL WHERE pk = ? AND home = ?`, file, grant.Conversation)
		return err
	}
	if _, err := w.exec(`INSERT INTO file_access (file, `+column+`, access, comments) VALUES (?, ?, ?, ?)`, file, whom, grant.Access, grant.Comments); err != nil {
		return err
	}
	return w.lookAtCanvas(file)
}

// SetFileEveryone sets what everyone with its link may do, and whether who
// reads it so may comment on it.
func (w *Writer) SetFileEveryone(file int64, access string, comments bool) error {
	if err := w.noticeFile(file); err != nil {
		return err
	}
	if _, err := w.exec(`UPDATE files SET everyone = ?, everyone_comments = ? WHERE pk = ?`, access, comments, file); err != nil || access == "" {
		return err
	}
	return w.lookAtCanvas(file)
}

// SetOwnerShares sets whether a file's owner alone may share it.
func (w *Writer) SetOwnerShares(file int64, only bool) error {
	_, err := w.exec(`UPDATE files SET owner_shares = ? WHERE pk = ?`, only, file)
	return err
}

// SetFileOwner makes a person a file's owner; the one before keeps editing it.
func (w *Writer) SetFileOwner(file, owner int64) error {
	var before int64
	if err := w.row(`SELECT ifnull(user, 0) FROM files WHERE pk = ?`, file).Scan(&before); err != nil {
		return err
	}
	if _, err := w.exec(`UPDATE files SET user = ? WHERE pk = ?`, owner, file); err != nil {
		return err
	}
	if err := w.GrantFile(file, FileGrant{User: owner}); err != nil || before == 0 || before == owner {
		return err
	}
	return w.GrantFile(file, FileGrant{User: before, Access: "write"})
}

// FileAccess is what a person may do with a canvas or a list — "owner",
// "write", "read", "" for nothing — by the most any way to it gives: being
// its owner, a grant of their own, the conversations it was shared in (their
// members do what was given, who else reads them reads it), the channel it
// is the own one of (its members write, as they post) and what everyone in
// the organization may do. One a rule hid opens for nobody.
func (store *Store) FileAccess(ctx context.Context, viewer, file int64) (string, error) {
	var most int
	err := store.db.QueryRowContext(ctx, store.fileAccessQuery(), file, viewer).Scan(&most)
	return []string{"", "read", "write", "owner"}[most], err
}

// OpensFile says whether a person may open a file, as this write leaves it.
func (w *Writer) OpensFile(viewer, file int64) (bool, error) {
	var most int
	err := w.row(w.store.fileAccessQuery(), file, viewer).Scan(&most)
	return most > 0, err
}

// fileAccessQuery is FileAccess's question.
func (store *Store) fileAccessQuery() string {
	return `SELECT ` + store.fileLevel("?1", "?2")
}

// fileLevel is what a person at viewer may do with the file at file: 0
// nothing, 1 read, 2 write, 3 its owner's, of the conversations read from
// where the file is read (readableHere). A deleted one, kept by a hold or a
// rule, opens for nobody.
func (store *Store) fileLevel(file, viewer string) string {
	return `(SELECT max(level) * ifnull((SELECT deleted_at IS NULL AND hidden = 0 FROM files WHERE pk = ` + file + `), 0) FROM (
	SELECT 3 AS level FROM files AS o WHERE o.pk = ` + file + ` AND ` + store.ownedHere(viewer, "o") + `
	UNION ALL SELECT iif(access = 'write', 2, 1) FROM file_access WHERE file = ` + file + ` AND user = ` + viewer + `
	UNION ALL SELECT iif(a.access = 'write' AND m.user IS NOT NULL, 2, 1) FROM file_access AS a JOIN conversations AS c ON c.pk = a.conversation
		LEFT JOIN conversation_members AS m ON m.conversation = c.pk AND m.user = ` + viewer + `
		WHERE a.file = ` + file + ` AND ` + store.readableHere(viewer) + `
	UNION ALL SELECT iif(m.user IS NOT NULL, 2, 1) FROM files AS k JOIN conversations AS c ON c.pk = k.home
		LEFT JOIN conversation_members AS m ON m.conversation = c.pk AND m.user = ` + viewer + `
		WHERE k.pk = ` + file + ` AND ` + store.readableHere(viewer) + `
	UNION ALL SELECT iif(k.everyone = 'write', 2, 1) FROM files AS k
		JOIN org_members AS om ON om.org = k.org AND om.user = ` + viewer + ` AND om.deactivated_at IS NULL WHERE k.pk = ` + file + ` AND k.everyone != ''
	UNION ALL SELECT 0))`
}

// Given says whether a file is one given to people and conversations — a
// canvas, a list — rather than shared in messages.
func (file File) Given() bool {
	return file.Filetype == CanvasFiletype || file.Filetype == ListFiletype
}

const givenKinds = `('` + CanvasFiletype + `', '` + ListFiletype + `')`

// fileReadable is the one rule of which files a person finds, said of a file
// (its row at f) with the person's number at viewer: their own; one shared
// in a conversation they read, or given them (put in a workflow's form, to
// whoever published it); a canvas or a list given to them or to a
// conversation they read, or the own one of such a conversation. One that
// only its link opens is in nobody's lists for that, nor is a file that only
// stands in a canvas. The conversations are those read from where the file
// is read (readableHere). One a rule hid is found by nobody.
func (store *Store) fileReadable(viewer string) string {
	return `(f.hidden = 0 AND (` + store.ownedHere(viewer, "f") + `
		OR (f.filetype NOT IN ` + givenKinds + ` AND (EXISTS (SELECT 1 FROM file_shares AS s JOIN conversations AS c ON c.pk = s.conversation
			WHERE s.file = f.pk AND ` + store.readableHere(viewer) + `) OR EXISTS (SELECT 1 FROM file_access WHERE file = f.pk AND user = ` + viewer + `)))
		OR (f.filetype IN ` + givenKinds + ` AND (
			EXISTS (SELECT 1 FROM file_access WHERE file = f.pk AND user = ` + viewer + `)
			OR EXISTS (SELECT 1 FROM file_access AS a JOIN conversations AS c ON c.pk = a.conversation
				WHERE a.file = f.pk AND ` + store.readableHere(viewer) + `)
			OR EXISTS (SELECT 1 FROM conversations AS c WHERE c.pk = f.home AND ` + store.readableHere(viewer) + `)))))`
}

// MayReadFile says whether a person reads a file: one they find
// (fileReadable), one that stands in a canvas or a list they may open or in a
// comment on it, or a canvas they open by its link.
func (store *Store) MayReadFile(ctx context.Context, viewer int64, file File) (bool, error) {
	if file.Hidden {
		return false, nil
	}
	if file.Given() {
		access, err := store.FileAccess(ctx, viewer, file.PK)
		return access != "", err
	}
	var may bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files AS f WHERE f.pk = ?2 AND `+store.fileReadable("?1")+`)`, viewer, file.PK).Scan(&may)
	if err != nil || may {
		return may, err
	}
	// One that stands in a canvas or a list, or in what is said of it, is read
	// by whoever opens that.
	for _, holding := range store.holdings() {
		holders, err := holding(ctx, file.PK)
		if err != nil {
			return false, err
		}
		for _, holder := range holders {
			if access, err := store.FileAccess(ctx, viewer, holder); err != nil || access != "" {
				return access != "", err
			}
		}
	}
	return false, nil
}

// ReadersAmong are the accounts, of those named, whose people may open a
// canvas or a list now.
func (store *Store) ReadersAmong(ctx context.Context, file int64, accounts []string) ([]string, error) {
	readers := []string{}
	for _, account := range accounts {
		var user int64
		if err := store.db.QueryRowContext(ctx, `SELECT pk FROM users WHERE account_id = ?`, account).Scan(&user); errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return nil, err
		}
		if access, err := store.FileAccess(ctx, user, file); err != nil {
			return nil, err
		} else if access != "" {
			readers = append(readers, account)
		}
	}
	return readers, nil
}

// FileAccounts are the accounts of everyone the news of a canvas or a list
// reaches: its owner, whom it was given to, and the members of its
// conversations.
func (store *Store) FileAccounts(ctx context.Context, file int64) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT u.account_id FROM users AS u WHERE u.account_id IS NOT NULL AND u.pk IN (
		SELECT user FROM files WHERE pk = ?1
		UNION SELECT user FROM file_access WHERE file = ?1 AND user IS NOT NULL
		UNION SELECT m.user FROM file_access AS a JOIN conversation_members AS m ON m.conversation = a.conversation WHERE a.file = ?1
		UNION SELECT m.user FROM files AS k JOIN conversation_members AS m ON m.conversation = k.home WHERE k.pk = ?1)`, file)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := []string{}
	for rows.Next() {
		var account string
		if err := rows.Scan(&account); err != nil {
			return nil, err
		}
		accounts = append(accounts, account)
	}
	return accounts, rows.Err()
}
