package app

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// The server's settings an administrator has open — remote access,
// backups, mail, sign-in, its accounts and apps — follow a change made
// elsewhere while they are open: by an agent (its own request or
// leafen_call), another tab or device, or the command line. The change
// sockets of the server's administrators say {"server":true}
// (workspace_change_socket.go), and their open settings read what they show
// again (serverSettingsEvents.ts). Two things say a setting changed: a
// change through the administration's routes that went through — the one
// path every screen, agent and tab takes — and remote access's own state
// moving, however it was asked (the remote access tool, the command line's
// `leafen address` and `leafen tailscale`, which the running server follows)
// or by itself, as it comes up, goes down or tries again (server_tunnel.go).
// (2026-11-29: an agent turned remote access on while its section was open,
// and the section said "off" until the settings were opened again.)

// It runs outside every writer of the answer (response_json_charset.go): the
// status it reads is the one sent, where a writer inside may hold the answer
// until it ends (the compression's, the error form's).
func registerServerSettingsFollow(event *core.ServeEvent) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: "leafenServerSettingsFollow", Priority: responseJSONCharsetPriority - 1, Func: noteServerSettingsWrite,
	})
}

// noteServerSettingsWrite tells the administrators' screens once a change
// through the administration's routes went through.
func noteServerSettingsWrite(event *core.RequestEvent) error {
	err := event.Next()
	method := event.Request.Method
	if err != nil || method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions ||
		!strings.HasPrefix(event.Request.URL.Path, apiRoot+"/admin/") {
		return err
	}
	if status := event.Status(); status >= http.StatusOK && status < http.StatusMultipleChoices {
		noteServerSettingsChanged(event.App)
	}
	return err
}

// noteServerSettingsChangedSoon tells them from a goroutine, for a caller
// holding a lock the read of who administers the server mustn't wait under.
func noteServerSettingsChangedSoon(app core.App) {
	if app != nil {
		go runGuarded(app, "server settings change", func() { noteServerSettingsChanged(app) })
	}
}

// noteServerSettingsChanged marks, once the change commits (at once outside
// a transaction), the waits of the server's administrators on every server
// watch: their change sockets say so within about a second.
func noteServerSettingsChanged(app core.App) {
	// Who administers it is read now, in the change's own transaction.
	administrators, err := serverAdministrators(app)
	// dropped read: tells the administrators' open screens only; unread, they show the change at their next read
	if err != nil || len(administrators) == 0 {
		return
	}
	noteServerSettingsChangedTo(app, administrators)
}

// noteServerSettingsChangedTo tells these accounts' screens, once the change
// commits: an account made a server administrator, or one no longer, among
// them — their open settings read again whether they administer the server
// and show or drop its sections (2026-12-09: a demoted administrator's open
// window kept the server's sections, each saying only to try again).
func noteServerSettingsChangedTo(app core.App, accounts []string) {
	people := make(map[string]struct{}, len(accounts))
	for _, id := range accounts {
		people[id] = struct{}{}
	}
	note := func() {
		workspacePageListWatches.Range(func(_, watch any) bool {
			w := watch.(*workspacePageListWatch)
			w.mu.Lock()
			for waiter := range w.waiters {
				if _, administrator := people[waiter.userID]; administrator {
					waiter.server = true
				}
			}
			w.mu.Unlock()
			return true
		})
	}
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				note()
			}
			return nil
		})
		return
	}
	note()
}
