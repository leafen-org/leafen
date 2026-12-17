package app

import (
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/gorilla/websocket"
)

// A browser's socket can send no Authorization header, so the screens carry
// their sign-in in a WebSocket subprotocol the server agrees to — "leafen",
// then "leafen.token.<token>" — never in the socket's address, which a
// browser's console line for a dropped connection, a proxy's and a server's
// access logs keep whole, and which a sign-in that lasts long outlives in
// them. The server answers "leafen" alone, never the token. An address's
// ?token= is still read for a screen loaded before (request_log_redaction.go
// keeps it out of this server's own log).

const (
	socketSubprotocol      = "leafen"
	socketTokenSubprotocol = socketSubprotocol + ".token."
)

// socketSubprotocols are the subprotocols a socket the screens open agrees to.
var socketSubprotocols = []string{socketSubprotocol}

// socketToken is the sign-in a socket's request carries: its Authorization
// header, its token subprotocol or, from a screen loaded before, its
// address's token.
func socketToken(request *http.Request) string {
	if token := bearerToken(request); token != "" {
		return token
	}
	for _, protocol := range websocket.Subprotocols(request) {
		if token, found := strings.CutPrefix(protocol, socketTokenSubprotocol); found && token != "" {
			return token
		}
	}
	return request.URL.Query().Get("token")
}

// closeSocketLoggedOut closes a socket whose sign-in ended, which every
// socket the screens open says one way, whenever the server finds it: as a
// policy violation, "logged out" (shared-web/src/socketSignIn.ts
// SOCKET_LOGGED_OUT). The screen then doesn't open it again.
func closeSocketLoggedOut(conn *websocket.Conn) {
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "logged out"),
		time.Now().Add(10*time.Second))
}

// refuseSocketSignIn answers a socket that comes with a sign-in that ended,
// or none: opened and closed so at once. A browser tells its screen nothing
// of an opening refused by its status but that the connection was lost, and
// one refused 401 was opened again and again while the screen was in view. A
// sign-in the database failed to read (err) is answered busy, to be asked
// again; a request that isn't a socket's is refused by its status.
func refuseSocketSignIn(event *core.RequestEvent, upgrader *websocket.Upgrader, err error) error {
	if storageFailure(err) {
		return apiErrorFrom(event, http.StatusServiceUnavailable, errorCodeServerBusy, "Leafen couldn't check the login; try again.", err)
	}
	if !websocket.IsWebSocketUpgrade(event.Request) {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	conn, err := upgrader.Upgrade(event.Response, event.Request, nil)
	if err != nil {
		return nil
	}
	defer conn.Close()
	closeSocketLoggedOut(conn)
	// What the screen sent as it opened is read until its own close comes:
	// left unread, the connection resets and the close is lost on the way.
	conn.SetReadLimit(socketLoggedOutReadLimit)
	_ = conn.SetReadDeadline(time.Now().Add(socketLoggedOutWait))
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return nil
		}
	}
}

const (
	socketLoggedOutReadLimit = 64 << 10
	socketLoggedOutWait      = 2 * time.Second
)
