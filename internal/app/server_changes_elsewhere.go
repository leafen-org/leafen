package app

import (
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/gorilla/websocket"
)

// A server whose data lives elsewhere takes no changes of its own: one whose
// data moved to another server that took its replica over (replica_owner.go),
// and a standby, which only follows its primary and, when it takes over,
// replaces its own data with the primary's — pages, comments, accounts and
// administrators alike (replica_standby.go). There is one writer of a pair's
// data; what a standby took before would go without a word as it took over
// (2026-12-02: a runbook copy, comments and a standby's own administrator
// were gone after a takeover). Reading, signing in, an app's screen opening
// (appScreenOpens), a person's own display settings and the backup settings,
// where the pair is looked after, still work; a refusal says where the data
// is, for a person, a script or an agent to go on there. A moved server answers a program's reads that way too
// (readTakenForData): what it holds is from before the move, and a script
// reading it would take it for the data (2026-12-02: a script at the office
// address read pages from before the takeover with no word).

// serverAway is why this server's data lives elsewhere, and where.
type serverAway struct {
	// standby: following a primary; else moved.
	standby bool
	// where is the other server's address, "" unknown.
	where string
	// name is the server's own name, which a moved server's data carried
	// along to the server that took it over.
	name string
}

// serverAwayOf is why this server takes no changes of its own, nil when it
// does. A moved server that follows the server that took its data, as its
// standby, is a standby.
func serverAwayOf(app core.App) *serverAway {
	if standby, primary := standbyFollowing(app); standby {
		return &serverAway{standby: true, where: webOrigin(primary)}
	}
	fence := readReplicaFence(app.DataDir())
	if fence == nil {
		return nil
	}
	away := &serverAway{where: webOrigin(fence.MovedTo)}
	if settings, err := loadAdministratorSettings(app); err == nil { // dropped read: the name only adds to the words; unread, they name the address alone
		away.name = strings.TrimSpace(settings.ServerName)
	}
	return away
}

// serverChangesElsewhere says this server takes no changes of its own: its
// data moved, or it is a standby. Read on every live write too.
func serverChangesElsewhere(app core.App) bool {
	if dataMovedAway(app) {
		return true
	}
	standby, _ := standbyFollowing(app)
	return standby
}

// The standby setting is read on every change, so it is looked at again only
// every second, and at once after it changes (forgetStandbyFollowing).
var standbyFollowingCache struct {
	mu      sync.Mutex
	dir     string
	at      time.Time
	standby bool
	primary string
}

// standbyFollowing says whether this server follows a primary as its
// standby, and the primary's address.
func standbyFollowing(app core.App) (bool, string) {
	if app == nil {
		return false, ""
	}
	standbyFollowingCache.mu.Lock()
	defer standbyFollowingCache.mu.Unlock()
	dir := app.DataDir()
	if standbyFollowingCache.dir != dir || time.Since(standbyFollowingCache.at) > time.Second {
		stored, err := loadScheduledBackup(app)
		// dropped read: unread, the last answer stands, as the settings' busy read leaves the replica as it goes
		if err != nil && standbyFollowingCache.dir == dir {
			return standbyFollowingCache.standby, standbyFollowingCache.primary
		}
		standbyFollowingCache.dir, standbyFollowingCache.at = dir, time.Now()
		standbyFollowingCache.standby, standbyFollowingCache.primary = err == nil && stored.StandbyEnabled, stored.StandbyPrimaryOrigin
		if runner, ok := app.Store().Get(replicationRunnerStoreKey).(*replicationRunner); ok && standbyFollowingCache.standby {
			standbyFollowingCache.primary = firstNonEmpty(runner.standbyStatus().PrimaryOrigin, standbyFollowingCache.primary)
		}
	}
	return standbyFollowingCache.standby, standbyFollowingCache.primary
}

func forgetStandbyFollowing() {
	standbyFollowingCache.mu.Lock()
	standbyFollowingCache.at = time.Time{}
	standbyFollowingCache.mu.Unlock()
}

// message says where the data is and that nothing here is kept.
func (away serverAway) message() string {
	if away.standby {
		if away.where != "" {
			return "This server is the standby of " + away.where + ": it follows that server and takes over if it stops answering, " +
				"its own data then replaced by that server's, so it takes no changes of its own. Make them at " + away.where + "."
		}
		return "This server is a standby: it follows its primary and takes over if the primary stops answering, " +
			"its own data then replaced by the primary's, so it takes no changes of its own. Make them on the primary."
	}
	if away.where != "" {
		return "This server's data moved to another server, now at " + away.where +
			": what this server holds is from before the move, and changes here aren't kept. Go on at " + away.where + "."
	}
	if away.name != "" {
		return "This server's data moved to another server, which goes on as “" + away.name +
			"”: what this server holds is from before the move, and changes here aren't kept. Go on at that server's Leafen address."
	}
	return "This server's data moved to another server: what this server holds is from before the move, and changes here " +
		"aren't kept. Go on at the Leafen address of the server that took it over."
}

func (away serverAway) code() string {
	if away.standby {
		return errorCodeServerStandby
	}
	return errorCodeServerMoved
}

// refuse answers a request with where the data is, in its place's own form
// (refusal_own_form.go).
func (away serverAway) refuse(event *core.RequestEvent) error {
	return refuseInOwnForm(event, awayRefusal(away.code(), away.message(), away.where))
}

// awayRefusal is a refusal of a server that takes no changes of its own: 503,
// with the code and where to go (goTo, "" when none) as data a script reads
// at the Notion-compatible API.
func awayRefusal(code, message, goTo string) serverRefusal {
	return serverRefusal{status: http.StatusServiceUnavailable, code: code, message: message,
		notionData: map[string]any{"leafen_code": code, "go_to": goTo}, position: diagnosticSourcePosition(1)}
}

func notionAPIRequest(path string) bool {
	return path == notionAPIRoot || strings.HasPrefix(path, notionAPIRoot+"/")
}

// readTakenForData is whether a read is a program's, which at a moved server
// would take what it reads for the data: the Notion-compatible API's; one
// signed in by an app password, a file program's — on a service's paths for
// them, at an app's endpoints; and one made with a key — a script's, an
// outside program's OAuth token, an agent's operations through Leafen's MCP
// (leafen_call's, as its tools: mcpCallKeptApart), an app session a key
// opened, an app's own code run inside — but where the pair is looked after
// and a move is followed. The screens read on, signed in, as a band over them
// says where to go: the documents', and an installed app's, whose host page
// holds the person's token for it (appScreenKey) under the same band; and so
// does a request with no credential at all: a screen's own files, a link
// anyone may open.
func readTakenForData(event *core.RequestEvent) bool {
	path := event.Request.URL.Path
	if notionAPIRequest(path) {
		return true
	}
	if password, _, _ := requestLimitAppPassword(event.Request); password != "" {
		return true
	}
	key, keyed := userKeyOf(event)
	program := keyed && !appScreenKey(event, key)
	if _, mounted := serviceOfRoute(path); mounted {
		return program
	}
	return program && !changeAllowedWhileStopped(path) && !strings.HasPrefix(path, apiRoot+"/admin/server-move/")
}

// appScreenKey is whether a call's key is an installed app's screen's: the
// short-lived token its host page holds for the person at it, sent from
// outside — not one for a session a connection's key opened, and not a call
// this server makes inside, for an agent or for the app's own code.
func appScreenKey(event *core.RequestEvent, key userKeyAuthority) bool {
	if _, inner := event.Request.Context().Value(userKeyInternalContextKey{}).(userKeyAuthority); inner {
		return false
	}
	return key.AppInstallID != "" && key.AppOpenedBy == "" && !key.AppAccount && key.MCP == nil
}

// appScreenOpens is an installed app's screen opening for the person signed
// in at it, which a server that takes no changes of its own still opens, as
// it signs people in: the screen then reads, as the documents' do, under the
// band that says where to go. A session a key opens is a program's.
func appScreenOpens(event *core.RequestEvent) bool {
	path := event.Request.URL.Path
	if _, keyed := userKeyOf(event); keyed || event.Request.Method != http.MethodPost {
		return false
	}
	install, found := strings.CutPrefix(path, apiRoot+"/installed-apps/")
	install, opens := strings.CutSuffix(install, "/sessions")
	return found && opens && install != "" && !strings.Contains(install, "/")
}

// refuseChangesWhenMoved answers a change with where the data is once it
// lives elsewhere, and a program's read at a moved server the same way; a
// primary that can't reach its backup place, where its standby may take over,
// takes changes again once it can. What reads is the server's one rule of it
// (requestReads): a read sent as a POST, a service's own reads.
func refuseChangesWhenMoved(event *core.RequestEvent) error {
	method, path := event.Request.Method, event.Request.URL.Path
	reading := requestReads(event.Request)
	if reading && (method == http.MethodOptions || !dataMovedAway(event.App) || !readTakenForData(event)) {
		return event.Next()
	}
	if !reading && !changeAllowedWhileStopped(path) && !appScreenOpens(event) {
		if replicaOwnerUnknown(event.App) && !mcpCallKeptApart(event, false) {
			awaitReplicaOwner(event.Request.Context(), event.App)
		}
		// Counted before it is asked below whether changes are taken: one a
		// handover doesn't refuse, it waits for (replica_handover_taken.go). A
		// line opened to write over, a canvas's, isn't one: it stays open for
		// hours, and what comes over it is taken or not as it comes.
		if changes := changesUnderWayOf(event.App); changes != nil && !websocket.IsWebSocketUpgrade(event.Request) {
			defer changes.begin(event)()
		}
	}
	away := serverAwayOf(event.App)
	if reading {
		if away == nil || away.standby {
			return event.Next()
		}
		return away.refuse(event)
	}
	if away == nil {
		if replicationPaused(event.App) && !changeAllowedWhileStopped(path) && !appScreenOpens(event) && !mcpCallKeptApart(event, false) {
			why := "This server can't reach its backup place, where its standby may take over; changes wait until it can."
			if serverHandingOver(event.App) {
				why = "This server is switching to its standby; changes wait until it has."
			}
			return refuseInOwnForm(event, awayRefusal(errorCodeServerPaused, why, ""))
		}
		return event.Next()
	}
	if changeAllowedWhileStopped(path) || appScreenOpens(event) || (away.standby && standbyOwnSetting(path)) || mcpCallKeptApart(event, !away.standby) {
		return event.Next()
	}
	return away.refuse(event)
}

// standbyOwnSetting is a standby's own way of being reached from outside,
// which its primary and the apps use to reach it while it follows; the
// primary's replaces it as it takes over. A moved server runs none at all.
func standbyOwnSetting(path string) bool {
	return path == apiRoot+serverTunnelPath || strings.HasPrefix(path, apiRoot+serverTunnelPath+"/")
}

// changeAllowedWhileStopped is a change a moved, standby or paused server
// still takes: signing in, an agent's too (its connection, a key, OAuth) and
// another device's by a one-time code from a signed-in one (2026-12-16: a
// standby signed a person in and refused the code their phone would sign in
// with), a person's own display settings, the backup settings, and counting
// the server's usage for its settings (2026-12-02: a standby's settings said
// they couldn't count it).
func changeAllowedWhileStopped(path string) bool {
	return strings.Contains(path, "/auth-with-") || strings.Contains(path, "/auth-refresh") ||
		strings.HasPrefix(path, apiRoot+"/auth/") || strings.HasPrefix(path, apiRoot+"/admin/backups/") ||
		path == apiRoot+"/account/device-codes" || strings.HasPrefix(path, apiRoot+"/account/device-codes/") ||
		path == apiRoot+"/admin/reports" ||
		strings.HasPrefix(path, apiRoot+"/mcp/") || strings.HasPrefix(path, "/oauth/") ||
		path == apiRoot+"/account/display-preferences" || path == apiRoot+accountStartScreenPath || path == apiRoot+"/account/language"
}

// mcpReadOnlyBySurface keeps each MCP surface's tools marked read-only, for
// the refusal above to tell a call that only reads (newMCPHTTPHandler).
var mcpReadOnlyBySurface [2]atomic.Pointer[map[string]bool]

func keepMCPReadOnlyTools(surface mcpToolSurface, readOnly map[string]bool) {
	if int(surface) < len(mcpReadOnlyBySurface) {
		mcpReadOnlyBySurface[surface].Store(&readOnly)
	}
}

// mcpCallKeptApart says whether an MCP request goes on at a server that takes
// no changes of its own: the protocol's own messages, and calls only of
// leafen_call — whose operation meets this refusal again as its own request,
// and a tool it names is judged as that tool (mcpCallMayWrite) — and of tools
// that only read. A moved server lets through only the pair's own read-only
// tools among those: what the rest read is from before the move (an agent
// reading a standby's state was refused, 2026-12-02).
func mcpCallKeptApart(event *core.RequestEvent, moved bool) bool {
	path := event.Request.URL.Path
	surface := mcpToolSurfaceStrict
	switch path {
	case nativeMCPPath:
		surface = mcpToolSurfaceNative
	case mcpRoutePath, mcpSSERoutePath:
	default:
		return false
	}
	allowed := map[string]bool{"leafen_call": true, "leafen_standby": true, "leafen_server_move": true}
	if kept := mcpReadOnlyBySurface[surface].Load(); kept != nil && !moved {
		for name, readOnly := range *kept {
			allowed[name] = allowed[name] || readOnly
		}
	}
	mayWrite, _ := mcpCallMayWrite(event.Request, allowed)
	return !mayWrite
}
