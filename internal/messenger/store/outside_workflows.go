package store

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"
)

// stepOutsideWorkflows keeps what workflows people of other organizations
// use: whether each workflow lets them find and run it, what their server
// said each of them may run of other organizations' (none, those without
// steps of apps made elsewhere, or those too), and the runs of another
// server's workflows that are with someone here, as that server last told
// them.
const stepOutsideWorkflows = `
ALTER TABLE workflows ADD COLUMN outside INTEGER NOT NULL DEFAULT 0;
ALTER TABLE remote_users ADD COLUMN workflows TEXT NOT NULL DEFAULT '';
CREATE TABLE remote_runs (
	id TEXT PRIMARY KEY,
	server TEXT NOT NULL REFERENCES remote_servers(id),
	user INTEGER NOT NULL REFERENCES users(pk),
	run TEXT NOT NULL DEFAULT '',
	waiting INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL
) STRICT;
CREATE INDEX remote_runs_waiting ON remote_runs (user, waiting, updated_at);
`

// What someone of another server may run of other organizations'
// workflows, as their server says.
const (
	RunsNone       = "none"
	RunsPlain      = "plain"
	RunsConnectors = "connectors"
)

// SetWorkflowOutside says whether a workflow lets people of the
// organizations its workspace is connected with find and run it.
func (w *Writer) SetWorkflowOutside(workflow string, on bool) error {
	_, err := w.exec(`UPDATE workflows SET outside = ? WHERE id = ?`, on, workflow)
	return err
}

// WorkflowOutside says whether a workflow lets people of other
// organizations find and run it.
func (store *Store) WorkflowOutside(ctx context.Context, workflow string) (bool, error) {
	var on bool
	err := store.db.QueryRowContext(ctx, `SELECT outside FROM workflows WHERE id = ?`, workflow).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return on, err
}

// Outsider is someone of another server, as known here: the server, their
// ID there, and what that server said they may run of other organizations'
// workflows ("" where it said nothing yet).
type Outsider struct {
	Server, RemoteID, Runs string
}

// OutsiderOf is someone of another server by their number here, ErrNotFound
// for someone of this one.
func (store *Store) OutsiderOf(ctx context.Context, user int64) (Outsider, error) {
	one := Outsider{}
	err := store.db.QueryRowContext(ctx, `SELECT server, remote_id, workflows FROM remote_users WHERE user = ?`, user).Scan(&one.Server, &one.RemoteID, &one.Runs)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	return one, err
}

// MetIn says whether someone is in a conversation of an organization still
// open: one of another server, met where the organization works with theirs.
func (store *Store) MetIn(ctx context.Context, user int64, org string) (bool, error) {
	var one int
	err := store.db.QueryRowContext(ctx, `SELECT 1 FROM conversation_members AS m JOIN conversations AS c ON c.pk = m.conversation
		WHERE m.user = ? AND c.org = ? AND c.archived_at IS NULL LIMIT 1`, user, org).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// SetOutsiderRuns keeps what someone's server said they may run of other
// organizations' workflows.
func (w *Writer) SetOutsiderRuns(user int64, runs string) error {
	if runs != RunsNone && runs != RunsPlain && runs != RunsConnectors {
		return ErrWords
	}
	_, err := w.exec(`UPDATE remote_users SET workflows = ? WHERE user = ? AND workflows != ?`, runs, user, runs)
	return err
}

// RemoteRun is a run of another server's workflow that is with someone
// here: the run as that server last told it (JSON), and whether it waits
// for their form.
type RemoteRun struct {
	ID, Server string
	User       int64
	Run        string
	Waiting    bool
	UpdatedAt  int64
}

// remoteRunID is the form a run's ID has on any server.
var remoteRunID = regexp.MustCompile(`^Wx[A-Za-z0-9]{4,40}$`)

// RemoteRunOK says whether a word of another server's may be a run's ID.
func RemoteRunOK(id string) bool { return remoteRunID.MatchString(id) }

// MostRemoteRuns is the most runs of one server's workflows kept for one
// person here, as many as their screen lists: noting one more lets go of the
// one told of longest ago.
const MostRemoteRuns = 50

// NoteRemoteRun keeps that a run of a server's is someone's here: as it
// starts there for them, or as they press its button. One that is another
// server's, or someone else's, stays as it is, and ErrAnothers says so.
func (w *Writer) NoteRemoteRun(id, server string, user int64, at time.Time) error {
	if !RemoteRunOK(id) {
		return ErrWords
	}
	var keeper string
	var with int64
	err := w.row(`SELECT server, user FROM remote_runs WHERE id = ?`, id).Scan(&keeper, &with)
	switch {
	case err == nil && (keeper != server || with != user):
		return ErrAnothers
	case err == nil:
		return nil
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	if _, err := w.exec(`INSERT INTO remote_runs (id, server, user, updated_at) VALUES (?, ?, ?, ?)`, id, server, user, at.Unix()); err != nil {
		return err
	}
	_, err = w.exec(`DELETE FROM remote_runs WHERE user = ?1 AND server = ?2 AND rowid NOT IN
		(SELECT rowid FROM remote_runs WHERE user = ?1 AND server = ?2 ORDER BY updated_at DESC, rowid DESC LIMIT ?3)`, user, server, MostRemoteRuns)
	return err
}

// TellRemoteRun keeps a run as its server tells it now.
func (w *Writer) TellRemoteRun(id string, run string, waiting bool, at time.Time) error {
	_, err := w.exec(`UPDATE remote_runs SET run = ?, waiting = ?, updated_at = ? WHERE id = ?`, run, waiting, at.Unix(), id)
	return err
}

// ForgetRemoteRuns lets go of the runs of other servers' workflows that
// their servers told nothing of since a time.
func (w *Writer) ForgetRemoteRuns(before time.Time) error {
	_, err := w.exec(`DELETE FROM remote_runs WHERE updated_at < ?`, before.Unix())
	return err
}

// ForgetRemoteRun lets go of a run of another server's that ended.
func (w *Writer) ForgetRemoteRun(id string) error {
	_, err := w.exec(`DELETE FROM remote_runs WHERE id = ?`, id)
	return err
}

// RemoteRunByID is a run of another server's kept here, ErrNotFound for none.
func (store *Store) RemoteRunByID(ctx context.Context, id string) (RemoteRun, error) {
	one := RemoteRun{ID: id}
	err := store.db.QueryRowContext(ctx, `SELECT server, user, run, waiting, updated_at FROM remote_runs WHERE id = ?`, id).
		Scan(&one.Server, &one.User, &one.Run, &one.Waiting, &one.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	return one, err
}

// RemoteRunsWaitingFor are so many of the runs of other servers' workflows
// that wait for someone's form, the latest first, after a place among them
// (a time and an ID; none from the start).
func (store *Store) RemoteRunsWaitingFor(ctx context.Context, user, before int64, after string, limit int) ([]RemoteRun, error) {
	if before == 0 {
		before = 1 << 60
	}
	rows, err := store.db.QueryContext(ctx, `SELECT id, server, run, updated_at FROM remote_runs WHERE user = ? AND waiting = 1 AND run != ''
		AND (updated_at, id) < (?, ?) ORDER BY updated_at DESC, id DESC LIMIT ?`, user, before, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []RemoteRun{}
	for rows.Next() {
		one := RemoteRun{User: user, Waiting: true}
		if err := rows.Scan(&one.ID, &one.Server, &one.Run, &one.UpdatedAt); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}
