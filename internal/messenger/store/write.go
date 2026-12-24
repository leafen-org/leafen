package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"modernc.org/sqlite"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/ids"
)

// Writer changes the file within one transaction (Write): what it writes
// together lands together or not at all.
type Writer struct {
	ctx context.Context
	// store is the one it writes in, for its rules of who may read what.
	store *Store
	tx    *sql.Tx
	stmts map[string]*sql.Stmt
	// noticed are the people whose activity the write changed.
	noticed map[int64]struct{}
	// pushes are whom its messages may notify away from the screens.
	pushes []PushCandidate
	// looks says it left a file to look over (dlp_files.go).
	looks bool
}

// ErrNotFound is a write that names something the file hasn't.
var ErrNotFound = errors.New("messenger store: not found")

// Write runs fn in one transaction of the file, in its turn (InTurn),
// committed when fn returns nil and rolled back otherwise. One the file
// itself refused is told in the server's log here: much of what writes does
// so after its answer went out, with nobody left to tell.
func (store *Store) Write(ctx context.Context, fn func(*Writer) error) error {
	writer := &Writer{ctx: ctx, store: store, stmts: map[string]*sql.Stmt{}}
	err := store.InTurn(ctx, func() error { return store.write(ctx, writer, fn) })
	var refused *sqlite.Error
	if errors.As(err, &refused) || errors.Is(err, ErrBusy) || errors.Is(err, errWithin) {
		guard.Failed("file write", err)
	}
	if err != nil {
		return err
	}
	store.told(writer)
	return nil
}

func (store *Store) write(ctx context.Context, writer *Writer, fn func(*Writer) error) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return notFree(err)
	}
	writer.tx = tx
	defer func() {
		for _, stmt := range writer.stmts {
			_ = stmt.Close()
		}
		_ = tx.Rollback()
	}()
	if err := fn(writer); err != nil {
		return err
	}
	if err := writer.keepSpreads(); err != nil {
		return err
	}
	return tx.Commit()
}

// told has those who listen hear what a kept write changed.
func (store *Store) told(writer *Writer) {
	if len(writer.noticed) > 0 && store.onActivity != nil {
		users := make([]int64, 0, len(writer.noticed))
		for user := range writer.noticed {
			users = append(users, user)
		}
		guard.Go("activity told", func() { store.onActivity(users) })
	}
	if len(writer.pushes) > 0 && store.onPush != nil {
		store.onPush()
	}
	if writer.looks && store.onLook != nil {
		store.onLook()
	}
}

// exec runs a statement, prepared once per transaction.
func (w *Writer) exec(query string, args ...any) (sql.Result, error) {
	stmt, err := w.prepare(query)
	if err != nil {
		return nil, err
	}
	return stmt.ExecContext(w.ctx, args...)
}

func (w *Writer) row(query string, args ...any) *sql.Row {
	stmt, err := w.prepare(query)
	if err != nil {
		// A statement that doesn't prepare fails the same way on its row.
		return w.tx.QueryRowContext(w.ctx, query, args...)
	}
	return stmt.QueryRowContext(w.ctx, args...)
}

func (w *Writer) prepare(query string) (*sql.Stmt, error) {
	if stmt, ok := w.stmts[query]; ok {
		return stmt, nil
	}
	stmt, err := w.tx.PrepareContext(w.ctx, query)
	if err != nil {
		return nil, err
	}
	w.stmts[query] = stmt
	return stmt, nil
}

// seconds is a time as the file keeps it, Unix seconds.
func seconds(at time.Time) int64 {
	if at.IsZero() {
		at = time.Now()
	}
	return at.Unix()
}

// Organization makes an organization; a small team has one, with one
// workspace.
func (w *Writer) Organization(name string, at time.Time) (string, error) {
	id, err := ids.New(ids.Organization)
	if err != nil {
		return "", err
	}
	_, err = w.exec(`INSERT INTO organizations (id, name, created_at) VALUES (?, ?, ?)`, id, name, seconds(at))
	return id, err
}

// SetDiscoverability sets who of its organization finds a workspace to
// join: open, request, invite_only or hidden.
func (w *Writer) SetDiscoverability(workspace, value string) error {
	_, err := w.exec(`UPDATE workspaces SET discoverability = ? WHERE id = ?`, value, workspace)
	return err
}

// FirstLists is the setting that says which lists a workspace begins with —
// the statuses it suggests, its channel prefixes, the names of its call
// sounds: OwnFirstLists in every one made now. One without it was made
// before those lists were and goes on with the ones it had.
const (
	FirstLists    = "first_lists"
	OwnFirstLists = "own"
)

// Workspace makes a workspace in an organization; domain is the name its
// address goes by, unique on the server.
func (w *Writer) Workspace(org, name, domain string, at time.Time) (string, error) {
	id, err := ids.New(ids.Workspace)
	if err != nil {
		return "", err
	}
	_, err = w.exec(`INSERT INTO workspaces (id, org, name, domain, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, org, name, domain, seconds(at))
	if err != nil {
		return id, err
	}
	return id, w.SetWorkspaceSetting(id, FirstLists, OwnFirstLists)
}

// User is a row of the file's register of users: its number, which the
// file's other tables point to it by, and its Slack-shaped ID.
type User struct {
	PK int64
	ID string
}

// Person is the user of a Leafen account, added to the register the first
// time it is asked for.
func (w *Writer) Person(accountID string, at time.Time) (User, error) {
	user := User{}
	err := w.row(`SELECT pk, id FROM users WHERE account_id = ?`, accountID).Scan(&user.PK, &user.ID)
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return user, err
	}
	user.ID = ids.OfAccount(accountID)
	result, err := w.exec(`INSERT INTO users (id, kind, account_id, created_at) VALUES (?, 'person', ?, ?)`,
		user.ID, accountID, seconds(at))
	if err != nil {
		return user, err
	}
	user.PK, err = result.LastInsertId()
	return user, err
}

// JoinOrganization makes a user a member of an organization with a role:
// primary_owner, owner, admin or member.
func (w *Writer) JoinOrganization(org string, user int64, role string, at time.Time) error {
	// Joining again (another workspace of it) never lowers the role of one
	// still in it; one who had left comes back as the role given.
	_, err := w.exec(`INSERT INTO org_members (org, user, role, joined_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (org, user) DO UPDATE SET role = CASE WHEN org_members.deactivated_at IS NULL
			AND instr('member admin owner primary_owner', org_members.role) > instr('member admin owner primary_owner', excluded.role)
			THEN org_members.role ELSE excluded.role END, deactivated_at = NULL`, org, user, role, seconds(at))
	return err
}

// JoinWorkspace makes a user a member of a workspace with a role:
// primary_owner, owner, admin, member, multi_channel_guest or
// single_channel_guest. One taken out of it before comes in as anyone new does,
// in none of the channels they were in: only an administrator has them back
// there (HaveBack), so nobody taken out lets themselves into them again.
func (w *Writer) JoinWorkspace(workspace string, user int64, role string, at time.Time) error {
	if err := w.comesIn(workspace, user, role, at); err != nil {
		return err
	}
	return w.forgetAside(workspace, user)
}

func (w *Writer) comesIn(workspace string, user int64, role string, at time.Time) error {
	_, err := w.exec(`INSERT INTO workspace_members (workspace, user, role, joined_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (workspace, user) DO UPDATE SET role = excluded.role, left_at = NULL`, workspace, user, role, seconds(at))
	return err
}

// Conversation is a conversation to make.
type Conversation struct {
	// Kind is public, private, im or mpim.
	Kind string
	Org  string
	// Workspaces are the workspaces a channel is in; a direct message is the
	// organization's.
	Workspaces []string
	// Name is a channel's, "" for a direct message.
	Name      string
	General   bool
	CreatedBy int64
	At        time.Time
	// Members join as it is made; a direct message's are its two people (or
	// one, a note to oneself), a group direct message's its people.
	Members []int64
}

// Made is a conversation made: its number and its ID.
type Made struct {
	PK int64
	ID string
	// There says it was there already: people have one direct message, or one
	// group message, between them, whoever of them opened it first.
	There bool
}

// Conversation makes a conversation with its members, or finds the one
// these people have.
func (w *Writer) Conversation(conversation Conversation) (Made, error) {
	kind := map[string]ids.Kind{"public": ids.Channel, "private": ids.Channel, "im": ids.Direct, "mpim": ids.Group}[conversation.Kind]
	if kind == 0 {
		return Made{}, fmt.Errorf("messenger store: no conversation kind %q", conversation.Kind)
	}
	if conversation.Kind == "im" || conversation.Kind == "mpim" {
		if there, err := w.Between(conversation.Org, conversation.Kind, conversation.Members); err != nil {
			return Made{}, err
		} else if there != "" {
			pk, err := w.ConversationNumber(there)
			return Made{PK: pk, ID: there, There: true}, err
		}
	}
	id, err := ids.New(kind)
	if err != nil {
		return Made{}, err
	}
	var name any
	if conversation.Kind == "public" || conversation.Kind == "private" {
		name = conversation.Name
	}
	var creator any
	if conversation.CreatedBy != 0 {
		creator = conversation.CreatedBy
	}
	at := seconds(conversation.At)
	result, err := w.exec(`INSERT INTO conversations (id, kind, org, name, created_by, created_at, is_general)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, id, conversation.Kind, conversation.Org, name, creator, at, conversation.General)
	if err != nil {
		return Made{}, err
	}
	made := Made{ID: id}
	if made.PK, err = result.LastInsertId(); err != nil {
		return made, err
	}
	for _, workspace := range conversation.Workspaces {
		if _, err := w.exec(`INSERT INTO conversation_workspaces (conversation, workspace) VALUES (?, ?)`, made.PK, workspace); err != nil {
			return made, err
		}
	}
	members := slices.Clone(conversation.Members)
	slices.Sort(members)
	members = slices.Compact(members)
	switch conversation.Kind {
	case "im":
		if len(members) == 0 || len(members) > 2 {
			return made, fmt.Errorf("messenger store: a direct message is between two people")
		}
		low, high := members[0], members[len(members)-1]
		if _, err := w.exec(`INSERT INTO dm_pairs (org, low, high, conversation) VALUES (?, ?, ?, ?)`,
			conversation.Org, low, high, made.PK); err != nil {
			return made, err
		}
	case "mpim":
		fingerprint, _ := json.Marshal(members)
		if _, err := w.exec(`INSERT INTO mpim_sets (org, fingerprint, conversation) VALUES (?, ?, ?)`,
			conversation.Org, string(fingerprint), made.PK); err != nil {
			return made, err
		}
	}
	for _, member := range members {
		if err := w.Join(made.PK, member, conversation.At); err != nil {
			return made, err
		}
	}
	return made, nil
}

// Join makes a user a member of a conversation, having read it up to now:
// what was said before they came is there to scroll back to, not waiting for
// them as unread.
func (w *Writer) Join(conversation, user int64, at time.Time) error {
	if err := w.letsIn(conversation, user); err != nil {
		return err
	}
	_, err := w.exec(`INSERT INTO conversation_members (conversation, user, joined_at, last_read)
		VALUES (?, ?, ?, (SELECT ifnull(latest_ts, 0) FROM conversations WHERE pk = ?))
		ON CONFLICT (conversation, user) DO NOTHING`, conversation, user, seconds(at), conversation)
	return err
}

// letsIn refuses whom a conversation doesn't let in: ErrNotInPlaces and
// ErrRestricted.
func (w *Writer) letsIn(conversation, user int64) error {
	// A channel lets in the people of its workspaces alone (channel_places.go).
	if outside, err := w.outsidePlaces(conversation, user); err != nil {
		return err
	} else if outside {
		return ErrNotInPlaces
	}
	// A channel kept to some groups lets in their people alone (access_groups.go).
	if kept, err := w.restricted(conversation, user); err != nil {
		return err
	} else if kept {
		return ErrRestricted
	}
	// One kept from guests lets none of them in (guest_access.go).
	if kept, err := w.keptFromGuests(conversation, user); err != nil {
		return err
	} else if kept {
		return ErrRestricted
	}
	return nil
}

// ReadPosition is how far a person has read a conversation: the time of the
// newest message they have seen.
type ReadPosition struct {
	Conversation, User int64
	TS                 int64
}

// ReadUpTo moves people's read positions forward — never back, so positions
// gathered from several devices and written together in any order land on
// the furthest.
func (w *Writer) ReadUpTo(positions []ReadPosition) error {
	for _, position := range positions {
		if _, err := w.exec(`UPDATE conversation_members SET last_read = ?
			WHERE conversation = ? AND user = ? AND last_read < ?`,
			position.TS, position.Conversation, position.User, position.TS); err != nil {
			return err
		}
		if err := w.readActivityUpTo(position.User, position.Conversation, position.TS); err != nil {
			return err
		}
		if err := w.noteDay(position.User, position.Conversation, use{viewed: true}); err != nil {
			return err
		}
	}
	return nil
}

// ReadOwn counts a message a person sent as read by them, and nothing else:
// their place in the conversation — in the thread, for a reply there alone —
// moves past it only when nothing before it was unread. What they haven't
// seen stays unread, however the message went: forwarded there, sent at a
// time they set, or as a reply from another tab.
func (w *Writer) ReadOwn(conversation, user, thread, ts int64) error {
	if thread != 0 {
		_, err := w.exec(`UPDATE thread_subscriptions SET last_read = ? WHERE user = ? AND conversation = ? AND thread_ts = ? AND last_read < ?
			AND last_read >= ifnull((SELECT ts FROM messages INDEXED BY messages_thread WHERE conversation = ? AND thread_ts = ? AND ts < ?
				AND ts != thread_ts AND deleted_at IS NULL ORDER BY ts DESC LIMIT 1), 0)`,
			ts, user, conversation, thread, ts, conversation, thread, ts)
		return err
	}
	_, err := w.exec(`UPDATE conversation_members SET last_read = ? WHERE conversation = ? AND user = ? AND last_read < ?
		AND last_read >= ifnull((SELECT ts FROM messages INDEXED BY messages_channel WHERE conversation = ? AND lane = 0 AND ts < ?
			AND deleted_at IS NULL ORDER BY ts DESC LIMIT 1), 0)`, ts, conversation, user, ts, conversation, ts)
	return err
}

// ReadCursor is how far a person has read a conversation.
func (w *Writer) ReadCursor(conversation, user int64) (int64, error) {
	var ts int64
	err := w.row(`SELECT last_read FROM conversation_members WHERE conversation = ? AND user = ?`, conversation, user).Scan(&ts)
	return ts, err
}

// MarkRead puts a person's read cursor in a conversation at ts, before
// where it was too — Slack's conversations.mark, which a reader marking a
// message unread moves back.
func (w *Writer) MarkRead(conversation, user, ts int64) error {
	if _, err := w.exec(`UPDATE conversation_members SET last_read = ? WHERE conversation = ? AND user = ?`, ts, conversation, user); err != nil {
		return err
	}
	if err := w.noteDay(user, conversation, use{viewed: true}); err != nil {
		return err
	}
	return w.readActivityUpTo(user, conversation, ts)
}

// React adds a person's reaction to a message.
func (w *Writer) React(conversation, ts int64, name string, user int64, at time.Time) error {
	result, err := w.exec(`INSERT INTO reactions (conversation, ts, name, user, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT DO NOTHING`, conversation, ts, name, user, seconds(at))
	if err != nil {
		return err
	}
	if added, _ := result.RowsAffected(); added > 0 {
		if err := w.noteDay(user, conversation, use{reacted: 1}); err != nil {
			return err
		}
	}
	if _, err := w.exec(`UPDATE messages SET marks = marks | ? WHERE conversation = ? AND ts = ?`, MarkReaction, conversation, ts); err != nil {
		return err
	}
	return w.noteReaction(conversation, ts, name, user, true)
}
