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
// leafen_call), another tab or device, or the command line — and so do an
// SSO connection's administrator's, their connection's. The change sockets
// of those who hold the settings say {"server":true}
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

// noteServerSettingsWrite tells the screens of those who hold the server's
// settings once a change through the administration's routes went through:
// those who hold them after it, and those who held them before it — one the
// change made no longer an SSO connection's administrator, or whose
// connection went, drops it from their open screen.
func noteServerSettingsWrite(event *core.RequestEvent) error {
	method := event.Request.Method
	if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions ||
		!strings.HasPrefix(event.Request.URL.Path, apiRoot+"/admin/") {
		return event.Next()
	}
	// dropped read: tells the open screens only; unread, they show the change at their next read
	before, _ := serverSettingsHolders(event.App)
	err := event.Next()
	if err != nil {
		return err
	}
	if status := event.Status(); status >= http.StatusOK && status < http.StatusMultipleChoices {
		noteServerSettingsChanged(event.App)
		noteServerSettingsChangedTo(event.App, before)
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
// a transaction), the waits of those who hold the server's settings on every
// server watch: their change sockets say so within about a second.
func noteServerSettingsChanged(app core.App) {
	// Who holds them is read now, in the change's own transaction.
	holders, err := serverSettingsHolders(app)
	// dropped read: tells the open screens only; unread, they show the change at their next read
	if err != nil {
		return
	}
	noteServerSettingsChangedTo(app, holders)
}

// serverSettingsHolders are those whose screens show the server's settings:
// its administrators, all of them, and its SSO connections' administrators,
// their connections' part (2026-12-22: a connection's administrator's open
// connection kept the login button's name another administrator had
// changed).
func serverSettingsHolders(app core.App) ([]string, error) {
	holders := []string{}
	err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_administrators}}
		UNION SELECT [[user_id]] FROM {{leafen_sso_connection_administrators}}`).Column(&holders)
	return holders, err
}

// noteServerSettingsChangedTo tells these accounts' screens, once the change
// commits: an account made a server administrator, or one no longer, among
// them — their open settings read again whether they administer the server
// and show or drop its sections (2026-12-09: a demoted administrator's open
// window kept the server's sections, each saying only to try again).
func noteServerSettingsChangedTo(app core.App, accounts []string) {
	if len(accounts) == 0 {
		return
	}
	people := make(map[string]struct{}, len(accounts))
	for _, id := range accounts {
		people[id] = struct{}{}
	}
	note := func() {
		markWaiters(func(waiter *workspacePageListWaiter) {
			if _, administrator := people[waiter.userID]; administrator {
				waiter.server = true
			}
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
