package app

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// A server's mark says which server an answer is from. Another server may
// come to answer at an address for a while — a new install started at the
// port, an empty volume mounted by mistake — and it takes no sign-in of the
// one before: to a device its "Login required" read as its own server ending
// the sign-in, so every open window forgot it, and stayed signed out once
// its server was back. The mark is made from the server's own number
// (server_identity.go), so it stays through backups, restores and moves, and
// doesn't tell the number. Every answer of the API and the services carries
// it, a refusal's too, a sign-in's token names the server that gave it
// (newBrowserSessionToken), and the health check says it in its body as well,
// where a proxy leaves out headers it doesn't know. A device lets a sign-in go
// only for an answer of the server that gave it (shared-web/src/serverHere.ts).

const (
	serverMarkHeader = "X-Leafen-Server"
	// serverMarkClaim names the server that gave a sign-in's token.
	serverMarkClaim    = "server"
	serverMarkStoreKey = "leafen.serverMark"
	serverMarkBytes    = 12
)

func serverMarkFor(serverID string) string {
	digest := sha256.Sum256([]byte("leafen-server-mark/1\n" + serverID))
	return base64.RawURLEncoding.EncodeToString(digest[:serverMarkBytes])
}

// currentServerMark is this server's mark, read once and kept at hand; "" when
// the number can't be read, asked again next time.
func currentServerMark(app core.App) string {
	if mark, _ := app.Store().Get(serverMarkStoreKey).(string); mark != "" {
		return mark
	}
	serverID, err := loadServerID(app)
	// dropped read: an answer or a token without the mark is taken as before marks were
	if err != nil || serverID == "" {
		return ""
	}
	mark := serverMarkFor(serverID)
	app.Store().Set(serverMarkStoreKey, mark)
	return mark
}

// forgetServerMark has the mark read anew, as the number changed.
func forgetServerMark(app core.App) {
	app.Store().Remove(serverMarkStoreKey)
}

// registerServerMark puts the mark on every answer of the API and the
// services, before anything may refuse the request.
func registerServerMark(event *core.ServeEvent) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: "leafenServerMark", Priority: apis.DefaultPanicRecoverMiddlewarePriority - 2,
		Func: func(request *core.RequestEvent) error {
			if serverMarked(request.Request) {
				if mark := currentServerMark(request.App); mark != "" {
					request.Response.Header().Set(serverMarkHeader, mark)
				}
			}
			return request.Next()
		},
	})
}

func serverMarked(request *http.Request) bool {
	return strings.HasPrefix(request.URL.Path, "/api/") || serviceRoute(request.URL.Path)
}
