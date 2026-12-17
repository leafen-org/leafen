package store

import (
	"context"
	"database/sql"
	"errors"
)

// stepAgentSessions keeps agents' sessions, as Slack's (agents.sessions.*):
// a thread one or more agents work in, or a whole code channel (thread 0),
// its title and who began it, and each agent's status there; and the code
// channels themselves — the agent whose channel it is, the session it was
// made for, where it came from, and what its header and composer show.
const stepAgentSessions = `
CREATE TABLE agent_sessions (
	conversation INTEGER NOT NULL REFERENCES conversations(pk) ON DELETE CASCADE,
	thread INTEGER NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	initiator INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	PRIMARY KEY (conversation, thread)
) STRICT, WITHOUT ROWID;
CREATE TABLE agent_session_agents (
	conversation INTEGER NOT NULL,
	thread INTEGER NOT NULL,
	app TEXT NOT NULL,
	bot INTEGER NOT NULL,
	status TEXT NOT NULL CHECK (status IN ('active', 'processing', 'suspended', 'closed')),
	until INTEGER NOT NULL DEFAULT 0,
	looks TEXT NOT NULL DEFAULT '{}',
	PRIMARY KEY (conversation, thread, app),
	FOREIGN KEY (conversation, thread) REFERENCES agent_sessions(conversation, thread) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE TABLE agent_channels (
	conversation INTEGER PRIMARY KEY REFERENCES conversations(pk) ON DELETE CASCADE,
	app TEXT NOT NULL,
	bot INTEGER NOT NULL,
	session_id TEXT NOT NULL DEFAULT '',
	origin INTEGER NOT NULL DEFAULT 0,
	origin_ts INTEGER NOT NULL DEFAULT 0,
	pr_status TEXT NOT NULL DEFAULT '',
	context_bar TEXT NOT NULL DEFAULT '[]',
	resource TEXT NOT NULL DEFAULT '{}',
	commands TEXT NOT NULL DEFAULT '{}'
) STRICT;
CREATE UNIQUE INDEX agent_channels_session ON agent_channels(app, session_id) WHERE session_id != '';
`

// AgentSession is a session and its agents' statuses.
type AgentSession struct {
	Conversation, Thread int64
	Title                string
	Initiator            int64
	CreatedAt            int64
	Agents               []AgentState
}

// AgentState is one agent's status in a session: until is when processing
// stops counting (Unix seconds), looks the name and picture it shows there.
type AgentState struct {
	App    string
	Bot    int64
	Status string
	Until  int64
	Looks  string
}

func (store *Store) AgentSessionOf(ctx context.Context, conversation, thread int64) (AgentSession, error) {
	one := AgentSession{Conversation: conversation, Thread: thread}
	err := store.db.QueryRowContext(ctx, `SELECT title, initiator, created_at FROM agent_sessions WHERE conversation = ? AND thread = ?`, conversation, thread).
		Scan(&one.Title, &one.Initiator, &one.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	if err != nil {
		return one, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT app, bot, status, until, looks FROM agent_session_agents WHERE conversation = ? AND thread = ? ORDER BY app`, conversation, thread)
	if err != nil {
		return one, err
	}
	defer rows.Close()
	for rows.Next() {
		state := AgentState{}
		if err := rows.Scan(&state.App, &state.Bot, &state.Status, &state.Until, &state.Looks); err != nil {
			return one, err
		}
		one.Agents = append(one.Agents, state)
	}
	return one, rows.Err()
}

// OpenAgentSession begins a session where there is none; created says it did.
func (w *Writer) OpenAgentSession(conversation, thread int64, title string, initiator, at int64) (bool, error) {
	result, err := w.exec(`INSERT INTO agent_sessions (conversation, thread, title, initiator, created_at) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		conversation, thread, title, initiator, at)
	if err != nil {
		return false, err
	}
	made, err := result.RowsAffected()
	return made > 0, err
}

func (w *Writer) SetAgentSessionTitle(conversation, thread int64, title string) error {
	_, err := w.exec(`UPDATE agent_sessions SET title = ? WHERE conversation = ? AND thread = ?`, title, conversation, thread)
	return err
}

func (w *Writer) SetAgentState(conversation, thread int64, state AgentState) error {
	_, err := w.exec(`INSERT INTO agent_session_agents (conversation, thread, app, bot, status, until, looks) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (conversation, thread, app) DO UPDATE SET bot = excluded.bot, status = excluded.status, until = excluded.until, looks = excluded.looks`,
		conversation, thread, state.App, state.Bot, state.Status, state.Until, state.Looks)
	return err
}

// AgentChannel is a code channel: the agent whose it is and what it shows.
type AgentChannel struct {
	Conversation int64
	App          string
	Bot          int64
	SessionID    string
	Origin       int64
	OriginTS     int64
	PRStatus     string
	ContextBar   string
	Resource     string
	Commands     string
}

const agentChannelColumns = `conversation, app, bot, session_id, origin, origin_ts, pr_status, context_bar, resource, commands`

func scanAgentChannel(row interface{ Scan(...any) error }) (AgentChannel, error) {
	one := AgentChannel{}
	err := row.Scan(&one.Conversation, &one.App, &one.Bot, &one.SessionID, &one.Origin, &one.OriginTS, &one.PRStatus, &one.ContextBar, &one.Resource, &one.Commands)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

func (store *Store) AgentChannelOf(ctx context.Context, conversation int64) (AgentChannel, error) {
	return scanAgentChannel(store.db.QueryRowContext(ctx, `SELECT `+agentChannelColumns+` FROM agent_channels WHERE conversation = ?`, conversation))
}

func (store *Store) AgentChannelBySession(ctx context.Context, app, session string) (AgentChannel, error) {
	return scanAgentChannel(store.db.QueryRowContext(ctx, `SELECT `+agentChannelColumns+` FROM agent_channels WHERE app = ? AND session_id = ?`, app, session))
}

func (w *Writer) AddAgentChannel(one AgentChannel) error {
	_, err := w.exec(`INSERT INTO agent_channels (`+agentChannelColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, one.Conversation, one.App, one.Bot, one.SessionID,
		one.Origin, one.OriginTS, one.PRStatus, or(one.ContextBar, "[]"), or(one.Resource, "{}"), or(one.Commands, "{}"))
	return err
}

// SetAgentChannel keeps what a code channel's header and composer show.
func (w *Writer) SetAgentChannel(one AgentChannel) error {
	_, err := w.exec(`UPDATE agent_channels SET pr_status = ?, context_bar = ?, resource = ?, commands = ? WHERE conversation = ?`,
		one.PRStatus, or(one.ContextBar, "[]"), or(one.Resource, "{}"), or(one.Commands, "{}"), one.Conversation)
	return err
}

func or(value, otherwise string) string {
	if value == "" {
		return otherwise
	}
	return value
}

// IsAgentChannel says whether a conversation, by its ID, is a code channel.
func (store *Store) IsAgentChannel(ctx context.Context, id string) bool {
	found := 0
	_ = store.db.QueryRowContext(ctx, `SELECT 1 FROM agent_channels JOIN conversations ON conversations.pk = agent_channels.conversation WHERE conversations.id = ?`, id).Scan(&found)
	return found == 1
}

// AgentChannelsOf are the code channels an app is the agent of.
func (store *Store) AgentChannelsOf(ctx context.Context, app string) ([]AgentChannel, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+agentChannelColumns+` FROM agent_channels WHERE app = ?`, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []AgentChannel{}
	for rows.Next() {
		one, err := scanAgentChannel(rows)
		if err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}
