package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

// A section shared with others: what it was called and held as it was shared,
// which whoever shared it changes no more by changing their own. It names its
// channels by their numbers alone — what each is called is read as it is
// looked at, by whoever reads it (Reads) —. Shared with people it is written
// to, it invites them for a while into its private channels: a row for each
// person and channel, there only while it may let them in. It is gone once
// they come in, or the channel is archived, and as anyone goes out of a
// channel, by whatever way they do, so do the invitations to it that are
// theirs and those they gave.

const stepSharedSections = `
CREATE TABLE shared_sections (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	user INTEGER NOT NULL REFERENCES users(pk),
	name TEXT NOT NULL,
	emoji TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	expires_at INTEGER
) STRICT;
CREATE INDEX shared_sections_user ON shared_sections(user);
CREATE TABLE shared_section_channels (
	section TEXT NOT NULL REFERENCES shared_sections(id) ON DELETE CASCADE,
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	position INTEGER NOT NULL,
	PRIMARY KEY (section, conversation)
) STRICT, WITHOUT ROWID;
CREATE TABLE shared_section_people (
	section TEXT NOT NULL REFERENCES shared_sections(id) ON DELETE CASCADE,
	user INTEGER NOT NULL REFERENCES users(pk),
	conversation INTEGER REFERENCES conversations(pk),
	ts INTEGER,
	added_at INTEGER,
	PRIMARY KEY (section, user)
) STRICT, WITHOUT ROWID;
CREATE INDEX shared_section_people_user ON shared_section_people(user);
CREATE TABLE shared_section_invites (
	section TEXT NOT NULL REFERENCES shared_sections(id) ON DELETE CASCADE,
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	user INTEGER NOT NULL REFERENCES users(pk),
	PRIMARY KEY (section, conversation, user)
) STRICT, WITHOUT ROWID;
CREATE INDEX shared_section_invites_channel ON shared_section_invites(conversation, user);
CREATE TRIGGER shared_section_invites_left AFTER DELETE ON conversation_members
	WHEN EXISTS (SELECT 1 FROM shared_section_invites WHERE conversation = OLD.conversation) BEGIN
	DELETE FROM shared_section_invites WHERE conversation = OLD.conversation
		AND (user = OLD.user OR section IN (SELECT id FROM shared_sections WHERE user = OLD.user));
END;
CREATE TRIGGER shared_section_invites_archived AFTER UPDATE OF archived_at ON conversations WHEN NEW.archived_at IS NOT NULL BEGIN
	DELETE FROM shared_section_invites WHERE conversation = NEW.pk;
END;
`

// SharedSection is a section as it was shared: by whom, in which workspace,
// its channels' numbers in their order, and until when it lets those it was
// written to into its private ones (0 for a link, which lets nobody in).
type SharedSection struct {
	ID, Org, Workspace, Name, Emoji string
	User                            int64
	Channels                        []int64
	CreatedAt, ExpiresAt            int64
}

// ShareSection keeps a section as it is shared now, and answers its ID.
func (w *Writer) ShareSection(shared SharedSection) (string, error) {
	random := make([]byte, 10)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	id := "Csl" + hex.EncodeToString(random)
	if _, err := w.exec(`INSERT INTO shared_sections (id, org, workspace, user, name, emoji, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, nullif(?, 0))`,
		id, shared.Org, shared.Workspace, shared.User, shared.Name, shared.Emoji, shared.CreatedAt, shared.ExpiresAt); err != nil {
		return "", err
	}
	for at, channel := range shared.Channels {
		if _, err := w.exec(`INSERT INTO shared_section_channels (section, conversation, position) VALUES (?, ?, ?)`, id, channel, at); err != nil {
			return "", err
		}
	}
	return id, nil
}

// InviteToShared has a section shared with a person let them into some of its
// private channels.
func (w *Writer) InviteToShared(section string, user int64, channels []int64) error {
	if _, err := w.exec(`INSERT INTO shared_section_people (section, user) VALUES (?, ?) ON CONFLICT DO NOTHING`, section, user); err != nil {
		return err
	}
	for _, channel := range channels {
		if _, err := w.exec(`INSERT INTO shared_section_invites (section, conversation, user) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, section, channel, user); err != nil {
			return err
		}
	}
	return nil
}

// SharedIn keeps where a shared section was written to its people: its
// invitations stand while that message does.
func (w *Writer) SharedIn(section string, users []int64, conversation, ts int64) error {
	list, err := json.Marshal(users)
	if err != nil {
		return err
	}
	_, err = w.exec(`UPDATE shared_section_people SET conversation = ?, ts = ? WHERE section = ? AND user IN (SELECT value FROM json_each(?))`, conversation, ts, section, string(list))
	return err
}

// SharedAdded keeps that a person added a section shared with them.
func (w *Writer) SharedAdded(section string, user int64, at time.Time) error {
	_, err := w.exec(`UPDATE shared_section_people SET added_at = ifnull(added_at, ?) WHERE section = ? AND user = ?`, seconds(at), section, user)
	return err
}

// SharedUsed lets go of a person's invitation to a channel, once they came in.
func (w *Writer) SharedUsed(conversation, user int64) error {
	_, err := w.exec(`DELETE FROM shared_section_invites WHERE conversation = ? AND user = ?`, conversation, user)
	return err
}

// SharedSectionByID is a shared section, its channels without those deleted
// since; one archived is still told of, though nobody comes into it.
func (store *Store) SharedSectionByID(ctx context.Context, id string) (SharedSection, error) {
	shared := SharedSection{ID: id, Channels: []int64{}}
	err := store.db.QueryRowContext(ctx, `SELECT org, workspace, user, name, emoji, created_at, ifnull(expires_at, 0) FROM shared_sections WHERE id = ?`, id).
		Scan(&shared.Org, &shared.Workspace, &shared.User, &shared.Name, &shared.Emoji, &shared.CreatedAt, &shared.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return shared, ErrNotFound
	} else if err != nil {
		return shared, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT sc.conversation FROM shared_section_channels AS sc JOIN conversations AS c ON c.pk = sc.conversation
		WHERE sc.section = ? AND c.erased_at IS NULL ORDER BY sc.position`, id)
	if err != nil {
		return shared, err
	}
	defer rows.Close()
	for rows.Next() {
		var channel int64
		if err := rows.Scan(&channel); err != nil {
			return shared, err
		}
		shared.Channels = append(shared.Channels, channel)
	}
	return shared, rows.Err()
}

// SharedWith is what a section shared with a person is to them: whether it was
// written to them, whether they added it, and the private channels it may
// still let them into — while the message it was written in stands, until its
// time is over.
type SharedWith struct {
	Theirs, Added bool
	Invited       []int64
}

// SharedTo is what a shared section is to a person.
func (store *Store) SharedTo(ctx context.Context, section string, user int64, now time.Time) (SharedWith, error) {
	with := SharedWith{}
	stands := false
	err := store.db.QueryRowContext(ctx, `SELECT sp.added_at IS NOT NULL, ifnull(s.expires_at, 0) > ?3 AND EXISTS (SELECT 1 FROM messages AS m
			WHERE m.conversation = sp.conversation AND m.ts = sp.ts AND m.deleted_at IS NULL)
		FROM shared_section_people AS sp JOIN shared_sections AS s ON s.id = sp.section
		WHERE sp.section = ?1 AND sp.user = ?2`, section, user, now.Unix()).Scan(&with.Added, &stands)
	if errors.Is(err, sql.ErrNoRows) {
		return with, nil
	} else if err != nil {
		return with, err
	}
	with.Theirs = true
	if !stands {
		return with, nil
	}
	rows, err := store.db.QueryContext(ctx, `SELECT conversation FROM shared_section_invites WHERE section = ? AND user = ?`, section, user)
	if err != nil {
		return with, err
	}
	defer rows.Close()
	for rows.Next() {
		var channel int64
		if err := rows.Scan(&channel); err != nil {
			return with, err
		}
		with.Invited = append(with.Invited, channel)
	}
	return with, rows.Err()
}
