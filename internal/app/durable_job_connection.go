package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A copy or a move asked for through a connection — an agent's MCP call, a
// key's or a Notion-compatible connection's — that a durable job makes after
// the call (a page's copy, blocks moved or copied, pages moved to another
// workspace) names that connection in what it writes, as the call's own
// writes do: the versions in page history, and the organization's audit
// lines, "〈person〉(〈connection〉 통해)" and their via/client in the CSV.
// The job's admission keeps the connection in its payload (withJobConnection,
// jobConnectionPayload), and the runner runs the job against an app whose
// transactions name it (durableJobConnectionApp).

// withJobConnection adds to a job's payload the connection its call writes
// through, if any.
func withJobConnection(connection pageHistoryConnection, payload map[string]any) map[string]any {
	if connection.Name != "" {
		payload["connectionName"], payload["connectionId"] = connection.Name, connection.ID
		if connection.App {
			payload["connectionApp"] = true
		}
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

// durableJobConnectionApp is the app a job runs against: one naming the
// connection its call came through, or app itself for one asked for in
// Leafen's own screens.
func durableJobConnectionApp(app core.App, jobID string) core.App {
	raw := ""
	// dropped read: names the job's connection only; unread, its writes name its person alone
	if err := app.DB().NewQuery(`SELECT [[payload_json]] FROM {{leafen_jobs}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": jobID}).Row(&raw); err != nil {
		return app
	}
	payload := struct {
		Name string `json:"connectionName"`
		ID   string `json:"connectionId"`
		App  bool   `json:"connectionApp"`
	}{}
	if json.Unmarshal([]byte(raw), &payload) != nil || payload.Name == "" {
		return app
	}
	return connectionNamedApp{App: app, connection: pageHistoryConnection{Name: payload.Name, ID: payload.ID, App: payload.App}}
}
