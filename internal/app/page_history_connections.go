package app

import (
	"context"
	"ganigeorgiev.com/pocketbase/dbx"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A version a public connection or an MCP client makes names the connection
// beside the person ("〈이름〉이(가) ChatGPT를 통해" on a change made through
// a connection, the person alone on one made in the app). The name is the
// one the connection
// had when it made the change. A personal access token acts as its person
// and names nothing.
//
// The connection rides on the request's context. A transaction that writes
// for such a request names it for the versions it records, and recording
// reads it by the transaction, so the write paths beneath need not carry it.

const (
	maxPageHistoryConnectionNameRunes = 100
)

// pageHistoryConnection is the connection a version was made through: its
// name as it was then, and which connection it is, so its changes can be
// found again however it is renamed.
type pageHistoryConnection struct {
	Name string
	ID   string
	// AppRun is the app's run a key's call writes for (page_history_app_runs.go).
	AppRun string
	// App marks an app's connection — one registered with Leafen, granted the
	// native API or installed here — rather than an agent's or a token's.
	App bool
	// agent is the agent's connection the call answers to for what it reads
	// from outside and sends there (mcp_outside_words.go): its own, or the one
	// that made what it came by, which way says (outside_made_ways.go); "" for
	// a person's call and an app's.
	agent string
	way   madeWayKind
	// outside is the call's, for what it would send outside.
	outside *outsideTurn
	// job marks a job's, and settled one whose call was asked already, or
	// had nothing to be asked for (jobConnection.ConnectionSettled).
	job, settled bool
	// after says of a job's that its agent had read what came from outside
	// within a day of the call (jobConnection.ConnectionAfter).
	after bool
}

// pageHistoryConnectionName is the connection a request writes through: its
// MCP client's, its key's, its public connection's or its personal access
// token's (2026-10-16: a token's changes named only its person, though the
// organization's audit log names the token); for a person's own request, the
// service whose screen saved a file, if it says one; none for the app. A
// connection without a name reads as its kind.
func pageHistoryConnectionName(app core.App, ctx context.Context) pageHistoryConnection {
	if ctx == nil {
		return pageHistoryConnection{}
	}
	connection := connectionWritingThrough(app, ctx)
	if way, made := ctx.Value(madeWayKey{}).(madeWay); made && connection.agent == "" && !connection.job {
		connection.agent, connection.way, connection.outside = way.Agent, way.Kind, outsideTurnOf(ctx)
	}
	return connection
}

func connectionWritingThrough(app core.App, ctx context.Context) pageHistoryConnection {
	if authority, ok := ctx.Value(mcpAuthorityContextKey{}).(mcpAuthority); ok {
		return agentPageHistoryConnection(authority.ClientName, "MCP", authority.ConnectionID, outsideTurnOf(ctx))
	}
	if key, ok := ctx.Value(userKeyContextKey{}).(userKeyAuthority); ok {
		connection := userKeyPageHistoryConnection(key, outsideTurnOf(ctx))
		connection.AppRun = appRunIDOf(ctx)
		return connection
	}
	if connection, ok := ctx.Value(jobConnectionContextKey{}).(pageHistoryConnection); ok {
		return connection
	}
	if token, ok := ctx.Value(personalAccessTokenContextKey{}).(notionOAuthBearerIdentity); ok {
		var name string
		// dropped read: names a change's connection only; unread, it goes unnamed
		if err := app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_notion_personal_access_tokens}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": token.GrantID}).Row(&name); err != nil {
			return pageHistoryConnection{}
		}
		return pageHistoryConnection{Name: pageHistoryConnectionLabel(name, "API"), ID: "pat:" + token.GrantID}
	}
	identity, ok := connectionAuthorFrom(ctx)
	if !ok {
		// A person's own save from a service's screen names the service (page_file_service_save.go).
		service, _ := pageFileServiceOf(ctx)
		return service
	}
	grant, found, err := findNotionOAuthGrantByID(app, notionConnectionGrant(identity))
	// dropped read: names a change's connection only; unread, it goes unnamed
	if err != nil || !found {
		return pageHistoryConnection{}
	}
	return pageHistoryConnection{Name: pageHistoryConnectionLabel(grant.ClientName, "API"), ID: "notion:" + grant.ID}
}

// agentPageHistoryConnection is an agent's own connection, by the name it has.
func agentPageHistoryConnection(name, fallback, id string, outside *outsideTurn) pageHistoryConnection {
	return pageHistoryConnection{Name: pageHistoryConnectionLabel(name, fallback), ID: "mcp:" + id, agent: id, outside: outside}
}

// userKeyPageHistoryConnection is a key's connection: an agent's, or an app's.
func userKeyPageHistoryConnection(key userKeyAuthority, outside *outsideTurn) pageHistoryConnection {
	connection := agentPageHistoryConnection(key.Name, "API", key.ConnectionID, outside)
	if connection.App = key.ofApp(); connection.App {
		connection.agent = ""
	}
	return connection
}

// pageHistoryConnectionKind is what kind of connection made a version: an
// integration — a Notion-compatible connection or a personal access token,
// which the screens name alone, as its bot — or an
// agent connected as its person, named beside them; "" for the app.
func pageHistoryConnectionKind(connectionID string) string {
	switch {
	case strings.HasPrefix(connectionID, "notion:"), strings.HasPrefix(connectionID, "pat:"):
		return "integration"
	case strings.HasPrefix(connectionID, "mcp:"):
		return "agent"
	}
	return ""
}

func pageHistoryConnectionLabel(name, fallback string) string {
	runes := []rune(strings.TrimSpace(name))
	if len(runes) == 0 {
		return fallback
	}
	return string(runes[:min(len(runes), maxPageHistoryConnectionNameRunes)])
}

// pageHistoryConnections holds, by open transaction, the connection the
// versions it records name.
var pageHistoryConnections sync.Map

// namePageHistoryConnection makes the versions txApp records name the
// connection ctx writes through, and carry its call's moment
// (page_history_moments.go), until the returned release; a transaction
// already naming one keeps it.
func namePageHistoryConnection(txApp core.App, ctx context.Context) func() {
	// What it leaves to do once kept is done for the same call (page_metadata_settle.go).
	releaseCall := holdTransactionCall(txApp, ctx)
	releaseMoment := holdPageHistoryCallMoment(txApp, ctx)
	release := func() {
		releaseMoment()
		releaseCall()
	}
	connection := pageHistoryConnectionName(txApp, ctx)
	held, _ := pageHistoryConnections.Load(txApp)
	named, _ := held.(pageHistoryConnection)
	if named.Name != "" || connection.Name == "" && (connection.agent == "" || named.agent != "") {
		return release
	}
	pageHistoryConnections.Store(txApp, connection)
	return func() {
		restorePageHistoryConnection(txApp, held)
		release()
	}
}

// restorePageHistoryConnection has txApp name what it named before, or nothing.
func restorePageHistoryConnection(txApp core.App, before any) {
	if before == nil {
		pageHistoryConnections.Delete(txApp)
		return
	}
	pageHistoryConnections.Store(txApp, before)
}

// withPageHistoryConnection makes the versions fn records in txApp name the
// connection, for one socket's update in a batch of several.
func withPageHistoryConnection(txApp core.App, connection pageHistoryConnection, fn func() error) error {
	if connection.Name == "" && connection.agent == "" {
		return fn()
	}
	previous, _ := pageHistoryConnections.Load(txApp)
	pageHistoryConnections.Store(txApp, connection)
	defer restorePageHistoryConnection(txApp, previous)
	return fn()
}

// pageHistoryConnectionOf is the connection the versions app records name.
func pageHistoryConnectionOf(app core.App) pageHistoryConnection {
	if keyed, ok := app.(userKeyApp); ok {
		return pageHistoryConnectionName(keyed.App, keyed.ctx)
	}
	if named, ok := app.(connectionNamedApp); ok {
		return named.connection
	}
	held, _ := pageHistoryConnections.Load(app)
	connection, _ := held.(pageHistoryConnection)
	return connection
}

// userKeyApp is the app a call made with a key runs against: each of its
// transactions names the key's connection for the versions it records.
type userKeyApp struct {
	core.App
	ctx context.Context
}

func (app userKeyApp) RunInTransaction(fn func(txApp core.App) error) error {
	return app.App.RunInTransaction(func(txApp core.App) error {
		defer namePageHistoryConnection(txApp, app.ctx)()
		return fn(txApp)
	})
}

// ofApp is whether the key is an app's, outside Leafen or installed in it.
func (key userKeyAuthority) ofApp() bool { return key.OutsideApp || key.AppInstallID != "" }
