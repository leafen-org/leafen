package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a call asks a durable job to do after it — an import, a page's copy,
// blocks or pages moved, a page made a wiki — is written as the call's own
// writes are when it came through a connection: an agent's MCP call, a key's,
// an app's or a Notion-compatible connection's. The versions in page history
// and the organization's audit lines name that connection ("〈person〉
// (〈connection〉 통해)" and their via/client in the CSV), and the versions are
// the app's run's whose call it was (page_history_app_runs.go), so that what
// an app did lists them and takes them back. The job's admission keeps the
// connection in its payload (jobPayload), and each window of it runs on a
// runner whose app and context name it (durableJobRunner.through).
//
// Only copies and moves said it, and none their run: a body an app wrote as
// Markdown read as its person's own, and undoing the run left it there.

// jobConnection is the connection a job's call came through, as its payload
// keeps it. A payload held as a struct embeds it, so written again it stays.
type jobConnection struct {
	ConnectionName string `json:"connectionName,omitempty"`
	ConnectionID   string `json:"connectionId,omitempty"`
	ConnectionApp  bool   `json:"connectionApp,omitzero"`
	ConnectionRun  string `json:"connectionRun,omitempty"`
	// ConnectionSettled says that what the job sends outside its person was
	// asked about as its call came in, or that its connection had read nothing
	// from outside by then (mcp_outside_words.go): it goes on whatever the
	// connection reads meanwhile. One without it is stopped where it would send.
	ConnectionSettled bool `json:"connectionSettled,omitzero"`
	// ConnectionAfter says the agent had read what came from outside within a
	// day of the call: what the job's writes set off is held to what its
	// person said yes to (outside_automations_kept.go), settled or not.
	ConnectionAfter bool `json:"connectionAfter,omitzero"`
	// ConnectionAgent is the agent that made what the call came by, where it
	// didn't come by the agent's own connection, and ConnectionWay what that
	// is (outside_made_ways.go).
	ConnectionAgent string      `json:"connectionAgent,omitempty"`
	ConnectionWay   madeWayKind `json:"connectionWay,omitempty"`
}

func jobConnectionFrom(connection pageHistoryConnection) jobConnection {
	if connection.Name == "" && connection.agent == "" {
		return jobConnection{}
	}
	settled, after := connection.settled, connection.after
	if !connection.job {
		settled, after = connection.outside == nil || connection.outside.settled, connection.outside != nil
	}
	kept := jobConnection{ConnectionName: connection.Name, ConnectionID: connection.ID, ConnectionApp: connection.App, ConnectionRun: connection.AppRun,
		ConnectionSettled: settled && connection.agent != "", ConnectionAfter: after && connection.agent != ""}
	if connection.way != "" {
		kept.ConnectionAgent, kept.ConnectionWay = connection.agent, connection.way
	}
	return kept
}

// connection is the one kept, none where its name wasn't: a payload may keep
// an ID of its own under the same key.
func (kept jobConnection) connection() pageHistoryConnection {
	if kept.ConnectionName == "" && kept.ConnectionAgent == "" {
		return pageHistoryConnection{}
	}
	agent := kept.ConnectionAgent
	if own, keyed := strings.CutPrefix(kept.ConnectionID, "mcp:"); agent == "" && keyed && !kept.ConnectionApp {
		agent = own
	}
	connection := pageHistoryConnection{App: kept.ConnectionApp, AppRun: kept.ConnectionRun, agent: agent, way: kept.ConnectionWay, job: true, settled: kept.ConnectionSettled,
		after: kept.ConnectionAfter}
	if kept.ConnectionName != "" {
		connection.Name, connection.ID = kept.ConnectionName, kept.ConnectionID
	}
	return connection
}

// jobPayload is a new job's payload with the connection app's writes go
// through, if any.
func jobPayload(app core.App, payload any) ([]byte, error) {
	encoded, err := json.Marshal(payload)
	kept := jobConnectionFrom(pageHistoryConnectionOf(app))
	if err != nil || kept == (jobConnection{}) {
		return encoded, err
	}
	through, err := json.Marshal(kept)
	if err != nil || string(encoded) == "{}" {
		return through, err
	}
	return slices.Concat(encoded[:len(encoded)-1], []byte(","), through[1:]), nil
}

// withJobConnection adds to a job's payload the connection its call writes
// through, if any.
func withJobConnection(connection pageHistoryConnection, payload map[string]any) map[string]any {
	kept := jobConnectionFrom(connection)
	for key, value := range map[string]string{"connectionName": kept.ConnectionName, "connectionId": kept.ConnectionID, "connectionRun": kept.ConnectionRun,
		"connectionAgent": kept.ConnectionAgent, "connectionWay": string(kept.ConnectionWay)} {
		if value != "" {
			payload[key] = value
		}
	}
	if kept.ConnectionApp {
		payload["connectionApp"] = true
	}
	if kept.ConnectionSettled {
		payload["connectionSettled"] = true
	}
	if kept.ConnectionAfter {
		payload["connectionAfter"] = true
	}
	return payload
}

// jobConnectionPayload is a payload holding only the connection app's writes
// go through, "{}" for none.
func jobConnectionPayload(app core.App) string {
	encoded, _ := json.Marshal(withJobConnection(pageHistoryConnectionOf(app), map[string]any{}))
	return string(encoded)
}

// connectionNamedApp is an app whose transactions name a connection for the
// versions and audit lines they record, as a call's own do (userKeyApp).
type connectionNamedApp struct {
	core.App
	connection pageHistoryConnection
}

func (app connectionNamedApp) RunInTransaction(fn func(txApp core.App) error) error {
	return app.App.RunInTransaction(func(txApp core.App) error {
		return withPageHistoryConnection(txApp, app.connection, func() error { return fn(txApp) })
	})
}

type jobConnectionContextKey struct{}

// through is the runner a window of a job runs on, and its context: ones
// naming the connection its call came through, or r's own for a job asked for
// in Leafen's own screens. A runner's own state, its loop and its requests,
// stays r's: the look-ups that ask for more work find it by the app.
func (r *durableJobRunner) through(ctx context.Context, job storedJob) (*durableJobRunner, context.Context) {
	kept := jobConnection{}
	if json.Unmarshal([]byte(job.PayloadJSON), &kept) != nil {
		return r, ctx
	}
	connection := kept.connection()
	if connection.Name == "" && connection.agent == "" {
		return r, ctx
	}
	return &durableJobRunner{
		app: connectionNamedApp{App: r.app, connection: connection}, clock: r.clock, ygo: r.ygo, rooms: r.rooms, wake: r.wake,
		notionProviderAdmission: r.notionProviderAdmission, databaseAutomationDeliveryProvider: r.databaseAutomationDeliveryProvider, windows: r.windows,
	}, context.WithValue(ctx, jobConnectionContextKey{}, connection)
}

// writes is the context of a content change the runner makes for its job
// where the call for it takes none, naming the job's connection.
func (r *durableJobRunner) writes() context.Context {
	return context.WithValue(context.Background(), jobConnectionContextKey{}, pageHistoryConnectionOf(r.app))
}
