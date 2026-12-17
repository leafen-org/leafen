package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// stepWorkflowRuns is the workflows as the messenger runs them: each with
// what is being edited apart from what was published, the bot its messages
// come from, who manages it and who may start it; the schedule, web address,
// reactions, words and lists that start the published ones; and each run
// with what it has gathered and what it waits for. Nothing had been kept in
// the tables before it.
const stepWorkflowRuns = `
DROP TABLE workflow_runs;
DROP TABLE workflow_featured;
DROP TABLE workflow_triggers;
DROP TABLE workflow_collaborators;
DROP TABLE workflows;
CREATE TABLE workflows (
	id TEXT PRIMARY KEY,
	org TEXT NOT NULL REFERENCES organizations(id),
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	title TEXT NOT NULL,
	about TEXT NOT NULL DEFAULT '',
	draft TEXT NOT NULL,
	published TEXT,
	bot INTEGER NOT NULL REFERENCES users(pk),
	link TEXT NOT NULL UNIQUE,
	secret TEXT NOT NULL,
	usable TEXT NOT NULL DEFAULT 'everyone' CHECK (usable IN ('everyone', 'managers', 'chosen')),
	copyable TEXT NOT NULL DEFAULT 'everyone' CHECK (copyable IN ('everyone', 'managers')),
	created_by INTEGER NOT NULL REFERENCES users(pk),
	created_at INTEGER NOT NULL,
	updated_by INTEGER REFERENCES users(pk),
	updated_at INTEGER NOT NULL,
	published_by INTEGER REFERENCES users(pk),
	published_at INTEGER,
	next_at INTEGER,
	deleted_at INTEGER
) STRICT;
CREATE INDEX workflows_workspace ON workflows(workspace, updated_at) WHERE deleted_at IS NULL;
CREATE INDEX workflows_due ON workflows(next_at) WHERE next_at IS NOT NULL;

CREATE TABLE workflow_people (
	workflow TEXT NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
	user INTEGER NOT NULL REFERENCES users(pk),
	manages INTEGER NOT NULL,
	PRIMARY KEY (workflow, user)
) STRICT, WITHOUT ROWID;
CREATE INDEX workflow_people_user ON workflow_people(user);

CREATE TABLE workflow_watches (
	workflow TEXT NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
	kind TEXT NOT NULL CHECK (kind IN ('reaction', 'keyword', 'joined', 'list_item')),
	target INTEGER NOT NULL,
	PRIMARY KEY (kind, target, workflow)
) STRICT, WITHOUT ROWID;
CREATE INDEX workflow_watches_workflow ON workflow_watches(workflow);

CREATE TABLE workflow_featured (
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	workflow TEXT NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	PRIMARY KEY (conversation, workflow)
) STRICT, WITHOUT ROWID;

CREATE TABLE workflow_runs (
	id TEXT PRIMARY KEY,
	workflow TEXT NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
	started_by INTEGER REFERENCES users(pk),
	started_how TEXT NOT NULL,
	status TEXT NOT NULL CHECK (status IN ('running', 'waiting', 'completed', 'failed', 'canceled')),
	state TEXT NOT NULL,
	waiting_for TEXT NOT NULL DEFAULT '',
	waiting_user INTEGER REFERENCES users(pk),
	due_at INTEGER,
	error TEXT NOT NULL DEFAULT '',
	error_step TEXT NOT NULL DEFAULT '',
	started_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
) STRICT;
CREATE INDEX workflow_runs_workflow ON workflow_runs(workflow, started_at);
CREATE INDEX workflow_runs_open ON workflow_runs(status, due_at) WHERE status IN ('running', 'waiting');
CREATE INDEX workflow_runs_person ON workflow_runs(waiting_user) WHERE status = 'waiting' AND waiting_user IS NOT NULL;

CREATE TABLE workflow_once (
	workflow TEXT NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
	what TEXT NOT NULL,
	PRIMARY KEY (workflow, what)
) STRICT, WITHOUT ROWID;

CREATE TABLE workflow_answers (
	run TEXT NOT NULL REFERENCES workflow_runs(id) ON DELETE CASCADE,
	workflow TEXT NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
	step TEXT NOT NULL,
	user INTEGER NOT NULL REFERENCES users(pk),
	answers TEXT NOT NULL,
	answered_at INTEGER NOT NULL
) STRICT;
CREATE INDEX workflow_answers_workflow ON workflow_answers(workflow, step, answered_at);
CREATE INDEX workflow_answers_run ON workflow_answers(run);
`

// Workflow is a workflow's record: Draft is what its builder shows,
// Published what runs, "" while it isn't published.
type Workflow struct {
	ID, Org, Workspace string
	Title, About       string
	Draft, Published   string
	// Bot is whom its messages come from, its picture the workflow's.
	Bot int64
	// Link names it in its address, Secret its web request's.
	Link, Secret     string
	Usable, Copyable string
	CreatedBy        int64
	CreatedAt        int64
	UpdatedBy        int64
	UpdatedAt        int64
	PublishedBy      int64
	PublishedAt      int64 // when it was last published, kept when taken back
	NextAt           int64
	Deleted          bool
}

const workflowColumns = `w.id, w.org, w.workspace, w.title, w.about, w.draft, ifnull(w.published, ''), w.bot, w.link, w.secret,
	w.usable, w.copyable, w.created_by, w.created_at, ifnull(w.updated_by, 0), w.updated_at, ifnull(w.published_by, 0), ifnull(w.published_at, 0),
	ifnull(w.next_at, 0), w.deleted_at IS NOT NULL`

func scanWorkflow(scan func(...any) error) (Workflow, error) {
	one := Workflow{}
	err := scan(&one.ID, &one.Org, &one.Workspace, &one.Title, &one.About, &one.Draft, &one.Published, &one.Bot, &one.Link, &one.Secret,
		&one.Usable, &one.Copyable, &one.CreatedBy, &one.CreatedAt, &one.UpdatedBy, &one.UpdatedAt, &one.PublishedBy, &one.PublishedAt,
		&one.NextAt, &one.Deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	return one, err
}

func (store *Store) workflows(ctx context.Context, where string, args ...any) ([]Workflow, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+workflowColumns+` FROM workflows AS w `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []Workflow{}
	for rows.Next() {
		one, err := scanWorkflow(rows.Scan)
		if err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// WorkflowByID is a workflow that isn't deleted.
func (store *Store) WorkflowByID(ctx context.Context, id string) (Workflow, error) {
	return scanWorkflow(store.db.QueryRowContext(ctx, `SELECT `+workflowColumns+` FROM workflows AS w WHERE w.id = ? AND w.deleted_at IS NULL`, id).Scan)
}

// WorkflowByLink is a workflow by the name in its address.
func (store *Store) WorkflowByLink(ctx context.Context, link string) (Workflow, error) {
	return scanWorkflow(store.db.QueryRowContext(ctx, `SELECT `+workflowColumns+` FROM workflows AS w WHERE w.link = ? AND w.deleted_at IS NULL`, link).Scan)
}

// Workflows are a workspace's workflows a person finds, the last changed
// first: those published they may use, and those they manage.
func (store *Store) Workflows(ctx context.Context, workspace string, viewer int64) ([]Workflow, error) {
	return store.workflows(ctx, `WHERE w.workspace = ?1 AND w.deleted_at IS NULL AND (
		EXISTS (SELECT 1 FROM workflow_people WHERE workflow = w.id AND user = ?2 AND manages = 1)
		OR w.published IS NOT NULL AND (w.usable = 'everyone' OR w.usable = 'chosen' AND EXISTS (SELECT 1 FROM workflow_people WHERE workflow = w.id AND user = ?2)))
		ORDER BY w.updated_at DESC`, workspace, viewer)
}

// AllWorkflows are a workspace's, whoever manages them, the last changed
// first: those whose title or words have a text in them ("" for any).
func (store *Store) AllWorkflows(ctx context.Context, workspace, text string, after, limit int) ([]Workflow, error) {
	return store.workflows(ctx, `WHERE w.workspace = ?1 AND w.deleted_at IS NULL AND (?2 = '' OR instr(lower(w.title || ' ' || w.about), lower(?2)) > 0)
		ORDER BY w.updated_at DESC, w.id LIMIT ?3 OFFSET ?4`, workspace, text, limit, after)
}

// WorkflowRole is what a person may do with a workflow: "manager", "user"
// for one who may start it, "".
func (store *Store) WorkflowRole(ctx context.Context, workflow Workflow, user int64) (string, error) {
	var manages sql.NullBool
	err := store.db.QueryRowContext(ctx, `SELECT manages FROM workflow_people WHERE workflow = ? AND user = ?`, workflow.ID, user).Scan(&manages)
	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return "", err
	case manages.Valid && manages.Bool:
		return "manager", nil
	case workflow.Usable == "everyone" || manages.Valid && workflow.Usable == "chosen":
		return "user", nil
	}
	return "", nil
}

// WorkflowPeople are a workflow's managers, and those chosen to use it.
func (store *Store) WorkflowPeople(ctx context.Context, workflow string) (managers, chosen []int64, err error) {
	rows, err := store.db.QueryContext(ctx, `SELECT user, manages FROM workflow_people WHERE workflow = ? ORDER BY user`, workflow)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var user int64
		var manages bool
		if err := rows.Scan(&user, &manages); err != nil {
			return nil, nil, err
		}
		if manages {
			managers = append(managers, user)
		} else {
			chosen = append(chosen, user)
		}
	}
	return managers, chosen, rows.Err()
}

// NewWorkflow keeps a new workflow, its maker managing it.
func (w *Writer) NewWorkflow(one Workflow) error {
	if _, err := w.exec(`INSERT INTO workflows (id, org, workspace, title, about, draft, bot, link, secret, usable, copyable, created_by, created_at, updated_by, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'everyone', 'everyone', ?, ?, ?, ?)`, one.ID, one.Org, one.Workspace, one.Title, one.About, one.Draft, one.Bot,
		one.Link, one.Secret, one.CreatedBy, one.CreatedAt, one.CreatedBy, one.CreatedAt); err != nil {
		return err
	}
	_, err := w.exec(`INSERT INTO workflow_people (workflow, user, manages) VALUES (?, ?, 1)`, one.ID, one.CreatedBy)
	return err
}

// SaveWorkflow keeps what its builder changed of a workflow.
func (w *Writer) SaveWorkflow(one Workflow) error {
	_, err := w.exec(`UPDATE workflows SET title = ?, about = ?, draft = ?, usable = ?, copyable = ?, updated_by = ?, updated_at = ? WHERE id = ?`,
		one.Title, one.About, one.Draft, one.Usable, one.Copyable, one.UpdatedBy, one.UpdatedAt, one.ID)
	return err
}

// SetWorkflowPeople sets who manages a workflow and who was chosen to use
// it.
func (w *Writer) SetWorkflowPeople(workflow string, managers, chosen []int64) error {
	if _, err := w.exec(`DELETE FROM workflow_people WHERE workflow = ?`, workflow); err != nil {
		return err
	}
	for _, some := range []struct {
		users   []int64
		manages bool
	}{{managers, true}, {chosen, false}} {
		for _, user := range some.users {
			if _, err := w.exec(`INSERT INTO workflow_people (workflow, user, manages) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, workflow, user, some.manages); err != nil {
				return err
			}
		}
	}
	return nil
}

// Watch is something that starts a workflow as it happens: a reaction, a
// message or someone joining in a conversation, a list's item.
type Watch struct {
	Kind   string
	Target int64
}

// PublishWorkflow has a workflow run as definition says from now on — by,
// as whom its steps are done — with what starts it; its bot, made the first
// time, goes by its name. An empty definition takes it back, its last published_at kept.
func (w *Writer) PublishWorkflow(one Workflow, definition string, by int64, watches []Watch, next int64, at time.Time) error {
	if _, err := w.exec(`DELETE FROM workflow_watches WHERE workflow = ?`, one.ID); err != nil {
		return err
	}
	if definition == "" {
		_, err := w.exec(`UPDATE workflows SET published = NULL, published_by = NULL, next_at = NULL WHERE id = ?`, one.ID)
		return err
	}
	for _, watch := range watches {
		if _, err := w.exec(`INSERT INTO workflow_watches (workflow, kind, target) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, one.ID, watch.Kind, watch.Target); err != nil {
			return err
		}
	}
	_, err := w.exec(`UPDATE workflows SET published = ?, published_by = ?, published_at = ?, next_at = nullif(?, 0), bot = ? WHERE id = ?`,
		definition, by, at.Unix(), next, one.Bot, one.ID)
	return err
}

// NewBot makes a user of an organization that is no person — a workflow's,
// an app's — going by a name.
func (w *Writer) NewBot(id, org, name string, at time.Time) (int64, error) {
	result, err := w.exec(`INSERT INTO users (id, kind, created_at) VALUES (?, 'bot', ?)`, id, at.Unix())
	if err != nil {
		return 0, err
	}
	pk, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	return pk, w.NameBot(pk, org, name, at)
}

// NameBot gives a bot its name.
func (w *Writer) NameBot(bot int64, org, name string, at time.Time) error {
	return w.RealName(bot, org, name, "", at)
}

// DeleteWorkflow lets go of a workflow: nothing starts it any more and its
// runs end.
func (w *Writer) DeleteWorkflow(id string, at time.Time) error {
	for _, gone := range []string{
		`UPDATE workflows SET deleted_at = ?1, published = NULL, next_at = NULL WHERE id = ?2`,
		`UPDATE workflow_runs SET status = 'canceled', updated_at = ?1 WHERE workflow = ?2 AND status IN ('running', 'waiting')`,
	} {
		if _, err := w.exec(gone, at.Unix(), id); err != nil {
			return err
		}
	}
	for _, gone := range []string{`DELETE FROM workflow_watches WHERE workflow = ?`, `DELETE FROM workflow_featured WHERE workflow = ?`} {
		if _, err := w.exec(gone, id); err != nil {
			return err
		}
	}
	return nil
}

// Watching are the published workflows something starts.
func (store *Store) Watching(ctx context.Context, watch Watch) ([]Workflow, error) {
	return store.workflows(ctx, `JOIN workflow_watches AS t ON t.workflow = w.id
		WHERE t.kind = ? AND t.target = ? AND w.published IS NOT NULL AND w.deleted_at IS NULL`, watch.Kind, watch.Target)
}

// DueWorkflows are the published workflows whose scheduled time came.
func (store *Store) DueWorkflows(ctx context.Context, now time.Time) ([]Workflow, error) {
	return store.workflows(ctx, `WHERE w.next_at IS NOT NULL AND w.next_at <= ? AND w.published IS NOT NULL AND w.deleted_at IS NULL`, now.Unix())
}

// NextStart sets when a schedule starts its workflow again, 0 for never.
func (w *Writer) NextStart(workflow string, next int64) error {
	_, err := w.exec(`UPDATE workflows SET next_at = nullif(?, 0) WHERE id = ?`, next, workflow)
	return err
}

// Run is one run of a workflow. State is what it has gathered and where it
// is (the messenger's, as JSON); WaitingFor the step it waits at for
// someone — WaitingUser alone when a form is theirs — DueAt when it goes on
// by itself.
type Run struct {
	ID, Workflow     string
	StartedBy        int64
	How, Status      string
	State            string
	WaitingFor       string
	WaitingUser      int64
	DueAt            int64
	Error, ErrorStep string
	StartedAt        int64
	UpdatedAt        int64
}

const runColumns = `id, workflow, ifnull(started_by, 0), started_how, status, state, waiting_for, ifnull(waiting_user, 0), ifnull(due_at, 0), error, error_step, started_at, updated_at`

func scanRun(scan func(...any) error) (Run, error) {
	run := Run{}
	err := scan(&run.ID, &run.Workflow, &run.StartedBy, &run.How, &run.Status, &run.State, &run.WaitingFor, &run.WaitingUser, &run.DueAt,
		&run.Error, &run.ErrorStep, &run.StartedAt, &run.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return run, ErrNotFound
	}
	return run, err
}

func (store *Store) runs(ctx context.Context, where string, args ...any) ([]Run, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+runColumns+` FROM workflow_runs `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	runs := []Run{}
	for rows.Next() {
		run, err := scanRun(rows.Scan)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

// RunByID is a run.
func (store *Store) RunByID(ctx context.Context, id string) (Run, error) {
	return scanRun(store.db.QueryRowContext(ctx, `SELECT `+runColumns+` FROM workflow_runs WHERE id = ?`, id).Scan)
}

// RunsToDo are the runs to go on with: those running, and those whose time
// to go on came.
func (store *Store) RunsToDo(ctx context.Context, now time.Time, limit int) ([]Run, error) {
	return store.runs(ctx, `WHERE status = 'running' OR status = 'waiting' AND due_at <= ? ORDER BY updated_at LIMIT ?`, now.Unix(), limit)
}

// Runs are a workflow's runs started before one (a start time and an ID, 0
// and "" for the newest), the newest first.
func (store *Store) Runs(ctx context.Context, workflow string, before int64, id string, limit int) ([]Run, error) {
	if before == 0 {
		before = 1 << 60
	}
	return store.runs(ctx, `WHERE workflow = ? AND (started_at, id) < (?, ?) ORDER BY started_at DESC, id DESC LIMIT ?`, workflow, before, id, limit)
}

// RunsWaitingFor are the runs that wait for a person's answer, the latest
// first, before one (a time and an ID, 0 and "" for the latest).
func (store *Store) RunsWaitingFor(ctx context.Context, user, before int64, id string, limit int) ([]Run, error) {
	if before == 0 {
		before = 1 << 60
	}
	return store.runs(ctx, `WHERE status = 'waiting' AND waiting_user = ? AND (updated_at, id) < (?, ?) ORDER BY updated_at DESC, id DESC LIMIT ?`, user, before, id, limit)
}

// Once notes that a workflow started for something, and says whether it was
// the first time.
func (w *Writer) Once(workflow, what string) (bool, error) {
	result, err := w.exec(`INSERT INTO workflow_once (workflow, what) VALUES (?, ?) ON CONFLICT DO NOTHING`, workflow, what)
	if err != nil {
		return false, err
	}
	added, err := result.RowsAffected()
	return added > 0, err
}

// UserNumber is a user's number by their ID, ErrNotFound for none.
func (w *Writer) UserNumber(id string) (int64, error) {
	var pk int64
	err := w.row(`SELECT pk FROM users WHERE id = ?`, id).Scan(&pk)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return pk, err
}

// KeepRun keeps a run as it stands.
func (w *Writer) KeepRun(run Run) error {
	_, err := w.exec(`INSERT INTO workflow_runs (id, workflow, started_by, started_how, status, state, waiting_for, waiting_user, due_at, error, error_step, started_at, updated_at)
		VALUES (?, ?, nullif(?, 0), ?, ?, ?, ?, nullif(?, 0), nullif(?, 0), ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET status = excluded.status, state = excluded.state, waiting_for = excluded.waiting_for, waiting_user = excluded.waiting_user,
			due_at = excluded.due_at, error = excluded.error, error_step = excluded.error_step, updated_at = excluded.updated_at`,
		run.ID, run.Workflow, run.StartedBy, run.How, run.Status, run.State, run.WaitingFor, run.WaitingUser, run.DueAt, run.Error, run.ErrorStep,
		run.StartedAt, run.UpdatedAt)
	return err
}

// TakeRun has a run that waits go on, once: what it waited for can't be
// answered again. It says whom it waited for, 0 for no one person;
// ErrNotFound when it doesn't wait there any more.
func (w *Writer) TakeRun(id, waitingFor string) (run Run, waited int64, err error) {
	if run, err = scanRun(w.row(`SELECT `+runColumns+` FROM workflow_runs WHERE id = ?`, id).Scan); err != nil {
		return run, 0, err
	}
	result, err := w.exec(`UPDATE workflow_runs SET status = 'running', waiting_for = '', waiting_user = NULL, due_at = NULL
		WHERE id = ? AND status = 'waiting' AND waiting_for = ?`, id, waitingFor)
	if err != nil {
		return Run{}, 0, err
	}
	if taken, err := result.RowsAffected(); err != nil || taken == 0 {
		return Run{}, 0, errors.Join(err, ErrNotFound)
	}
	waited = run.WaitingUser
	run.Status, run.WaitingFor, run.WaitingUser, run.DueAt = "running", "", 0, 0
	return run, waited, nil
}

// stepAnswersNamed keeps what each question an answer answers was called
// then, so the answers of a question taken out later still have a name.
const stepAnswersNamed = `
ALTER TABLE workflow_answers ADD COLUMN labels TEXT NOT NULL DEFAULT '{}';
`

// Answered keeps what someone answered in a form, with what its questions
// were called.
func (w *Writer) Answered(run Run, step string, user int64, answers any, labels map[string]string, at time.Time) error {
	kept, err := json.Marshal(answers)
	if err != nil {
		return err
	}
	named, err := json.Marshal(labels)
	if err != nil {
		return err
	}
	_, err = w.exec(`INSERT INTO workflow_answers (run, workflow, step, user, answers, labels, answered_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.Workflow, step, user, string(kept), string(named), at.Unix())
	return err
}

// FormAnswer is what someone answered in a workflow's form.
type FormAnswer struct {
	// Row is its place among them, for reading on after it.
	Row     int64
	Step    string
	User    int64
	Answers string
	// Labels are what its questions were called then, by their IDs.
	Labels string
	At     int64
}

// FormAnswerCount is how many answers a workflow's forms have, and the
// steps they answered, in order.
func (store *Store) FormAnswerCount(ctx context.Context, workflow string) (int, []string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT step, count(*) FROM workflow_answers WHERE workflow = ? GROUP BY step ORDER BY step`, workflow)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	total, steps := 0, []string{}
	for rows.Next() {
		var step string
		var count int
		if err := rows.Scan(&step, &count); err != nil {
			return 0, nil, err
		}
		total, steps = total+count, append(steps, step)
	}
	return total, steps, rows.Err()
}

// FormAnswersOf are a page of a step's answers, the oldest first, after one
// (its time and row, 0s for the first).
func (store *Store) FormAnswersOf(ctx context.Context, workflow, step string, afterAt, afterRow int64, limit int) ([]FormAnswer, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT rowid, step, user, answers, labels, answered_at FROM workflow_answers
		WHERE workflow = ? AND step = ? AND (answered_at, rowid) > (?, ?) ORDER BY answered_at, rowid LIMIT ?`, workflow, step, afterAt, afterRow, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := []FormAnswer{}
	for rows.Next() {
		one := FormAnswer{}
		if err := rows.Scan(&one.Row, &one.Step, &one.User, &one.Answers, &one.Labels, &one.At); err != nil {
			return nil, err
		}
		page = append(page, one)
	}
	return page, rows.Err()
}

// ForgetRuns lets go of the runs that ended before a time, their answers
// staying with their workflow.
func (w *Writer) ForgetRuns(before time.Time) error {
	_, err := w.exec(`DELETE FROM workflow_runs WHERE status IN ('completed', 'failed', 'canceled') AND updated_at < ?
		AND id NOT IN (SELECT run FROM workflow_answers)`, before.Unix())
	return err
}

// Featured are the workflows at a conversation's top, in their order.
func (store *Store) Featured(ctx context.Context, conversation int64) ([]Workflow, error) {
	return store.workflows(ctx, `JOIN workflow_featured AS f ON f.workflow = w.id
		WHERE f.conversation = ? AND w.published IS NOT NULL AND w.deleted_at IS NULL ORDER BY f.position`, conversation)
}

// SetFeatured sets the workflows at a conversation's top.
func (w *Writer) SetFeatured(conversation int64, workflows []string) error {
	if _, err := w.exec(`DELETE FROM workflow_featured WHERE conversation = ?`, conversation); err != nil {
		return err
	}
	for at, workflow := range workflows {
		if _, err := w.exec(`INSERT INTO workflow_featured (conversation, workflow, position) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, conversation, workflow, at); err != nil {
			return err
		}
	}
	return nil
}
