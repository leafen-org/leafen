package store

import (
	"context"
	"database/sql"
	"errors"
)

// What an app said of itself as an agent (its manifest's agent_view) when it
// was last switched off as one, kept so that switching it on again brings it
// back, as Slack's app settings do: an app's manifest has no agent_view while
// it is none.

// stepKeptAgents keeps each app's agent_view as it was when it was taken off.
const stepKeptAgents = `
CREATE TABLE app_kept_agents (
	app TEXT PRIMARY KEY REFERENCES apps(id),
	agent_view TEXT NOT NULL,
	kept_at INTEGER NOT NULL
) STRICT;
`

// KeepAgent keeps what an app said of itself as an agent (JSON) as it stops
// being one.
func (w *Writer) KeepAgent(app, view string, at int64) error {
	_, err := w.exec(`INSERT INTO app_kept_agents (app, agent_view, kept_at) VALUES (?, ?, ?)
		ON CONFLICT (app) DO UPDATE SET agent_view = excluded.agent_view, kept_at = excluded.kept_at`, app, view, at)
	return err
}

// KeptAgent is what an app last said of itself as an agent before it stopped
// being one, "" for nothing kept.
func (store *Store) KeptAgent(ctx context.Context, app string) (string, error) {
	view := ""
	err := store.db.QueryRowContext(ctx, `SELECT agent_view FROM app_kept_agents WHERE app = ?`, app).Scan(&view)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return view, err
}
