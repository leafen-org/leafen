package app

import (
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether an administration request kept its own line in the server audit
// log is told by the request, never by the clock (2026-12-11: two changes an
// agent sent one after the other in the same millisecond read the first
// one's line as the second's, and the second change kept none). A route that
// keeps its own line says so as it does (keptOwnAuditLine); one in another
// module, which can't, is known by the lines its administrator's request
// added after it began — read by the tables' own row order, which no two
// requests share — while no other administration request of theirs runs
// beside it. Two of one administrator's requests at once can't tell their
// lines apart that way, so then a route that said nothing keeps a line: a
// change is never left out of the log.

const (
	administratorKeptOwnLineKey  = "leafenAdministratorKeptOwnLine"
	administratorAuditWindowsKey = "leafenAdministratorAuditWindows"
)

// keptOwnAuditLine says, for an administration request, that its route kept
// its own line in the server audit log.
func keptOwnAuditLine(event *core.RequestEvent) {
	event.Set(administratorKeptOwnLineKey, true)
}

// administratorAuditWindow is one administration request's span: the last
// rows of the audit log as it began, and of the page plugins' own record,
// and whether another request of the same administrator ran in it.
type administratorAuditWindow struct {
	settingsRow, accountRow, pluginRow int64
	shared                             bool
}

type administratorAuditWindows struct {
	mu   sync.Mutex
	open map[string]map[*administratorAuditWindow]struct{}
}

func administratorAuditWindowsOf(app core.App) *administratorAuditWindows {
	return app.Store().GetOrSet(administratorAuditWindowsKey, func() any {
		return &administratorAuditWindows{open: map[string]map[*administratorAuditWindow]struct{}{}}
	}).(*administratorAuditWindows)
}

// openAdministratorAuditWindow begins a request's span; the function it
// answers ends it.
func openAdministratorAuditWindow(app core.App, actorID string) (*administratorAuditWindow, func()) {
	window := &administratorAuditWindow{}
	// dropped read: a request whose start isn't known keeps its own line (sharedAuditWindow)
	if err := app.DB().NewQuery(`SELECT
		(SELECT COALESCE(MAX(rowid), 0) FROM {{leafen_server_settings_audit_events}}),
		(SELECT COALESCE(MAX(rowid), 0) FROM {{leafen_administrator_account_audit_events}}),
		(SELECT COALESCE(MAX(rowid), 0) FROM {{leafen_app_audit_events}})`).
		Row(&window.settingsRow, &window.accountRow, &window.pluginRow); err != nil {
		window.shared = true
	}
	windows := administratorAuditWindowsOf(app)
	windows.mu.Lock()
	defer windows.mu.Unlock()
	open := windows.open[actorID]
	if open == nil {
		open = map[*administratorAuditWindow]struct{}{}
		windows.open[actorID] = open
	}
	for other := range open {
		other.shared, window.shared = true, true
	}
	open[window] = struct{}{}
	return window, func() {
		windows.mu.Lock()
		defer windows.mu.Unlock()
		delete(open, window)
		if len(open) == 0 {
			delete(windows.open, actorID)
		}
	}
}

// keptItsOwnLine says whether the request's route kept its own line. What a
// page plugin's own record has of the request had its line looked at there
// (notePluginChange): with none beside it, it left everything as it was.
func (window *administratorAuditWindow) keptItsOwnLine(event *core.RequestEvent, actorID string) bool {
	if kept, _ := event.Get(administratorKeptOwnLineKey).(bool); kept {
		return true
	}
	if window.shared {
		return false
	}
	var kept int
	// dropped read: unread, the change keeps a line of its own here
	_ = event.App.DB().NewQuery(`SELECT
		EXISTS (SELECT 1 FROM {{leafen_server_settings_audit_events}} WHERE rowid > {:settingsRow} AND [[actor_id]] = {:actor})
		OR EXISTS (SELECT 1 FROM {{leafen_administrator_account_audit_events}} WHERE rowid > {:accountRow} AND [[actor_id]] = {:actor})
		OR EXISTS (SELECT 1 FROM {{leafen_app_audit_events}} WHERE rowid > {:pluginRow} AND [[actor_id]] = {:actor})`).
		Bind(dbx.Params{"settingsRow": window.settingsRow, "accountRow": window.accountRow, "pluginRow": window.pluginRow, "actor": actorID}).Row(&kept)
	return kept == 1
}
