package app

import (
	"net/http"
	"net/url"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/liveline"
)

// A screen's live connections go by plain requests where a proxy before the
// server stops WebSockets (internal/liveline). The door stands in front of
// the server's routes: what a screen says on a line that is open passes none
// of them, as a WebSocket's messages don't, so it isn't counted by the
// request limits, takes none of the server's turns (request_admission.go) and
// is no request in the log. What begins — the first request of a screen, and
// the WebSocket each line opens within the server — passes them all.

const liveLineStoreKey = "leafen.liveLine"

func liveLineDoorOf(app core.App) *liveline.Door {
	door, _ := app.Store().Get(liveLineStoreKey).(*liveline.Door)
	return door
}

// serveLiveLineDoor puts the door in front of the server, once whatever else
// stands there does: a line opens a WebSocket at the same front.
func serveLiveLineDoor(event *core.ServeEvent) {
	if event.Server == nil || event.Server.Handler == nil {
		return
	}
	door := liveline.NewDoor(event.Server.Handler)
	frames := newFrameRouteSet(frameRoutes())
	// A frame with no origin of its own opens a line only where it may open
	// a WebSocket: at its rooms (frame_routes.go).
	door.Reaches = func(origin, path string) bool {
		if origin != "null" {
			return true
		}
		target, err := url.ParseRequestURI(path)
		return err == nil && frames.has(&http.Request{Method: http.MethodGet, URL: target, Host: "inside"})
	}
	// Whoever comes by it found WebSockets stopped there (server_address_live.go).
	door.Begins = func(address string) { serverTunnelOf(event.App).noteLiveStopped(address, liveByRequests) }
	event.App.Store().Set(liveLineStoreKey, door)
	event.Server.Handler = door.Front(event.Server.Handler)
}

// stopLiveLines closes the lines as the server stops, while it still answers.
func stopLiveLines(app core.App) {
	if door := liveLineDoorOf(app); door != nil {
		door.Stop()
	}
}

func registerLiveLineRoutes(event *core.ServeEvent) {
	event.Router.POST(liveline.Path, func(request *core.RequestEvent) error {
		door := liveLineDoorOf(request.App)
		if door == nil {
			return apiError(request, http.StatusServiceUnavailable, errorCodeServerBusy, serverBusyMessage)
		}
		door.Meet(request.Response, request.Request)
		return nil
	})
	event.Router.GET(liveline.Path, serveLiveLineTry)
	registerWebSocketStoppedAnswer(event)
	registerSocketsAtOwnAddress(event) // socket_own_address.go
}

var liveLineTryUpgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

// serveLiveLineTry opens a WebSocket and closes it: whether one opens here at
// all is what a screen asks by it, whose own didn't, and one whose lines go
// by the door, to come back from it. It says nothing, so anyone may ask.
func serveLiveLineTry(event *core.RequestEvent) error {
	conn, err := liveLineTryUpgrader.Upgrade(event.Response, event.Request, nil)
	if err != nil {
		return nil
	}
	serverTunnelOf(event.App).noteLiveOpened(event.Request.URL.Query().Get("at"))
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(10*time.Second))
	return conn.Close()
}

const (
	errorCodeWebSocketStopped = "LEAFEN_WEBSOCKET_STOPPED"
	webSocketStoppedMessage   = "This is a WebSocket address, and the request came without its Upgrade header: a proxy in front of the server " +
		"stops WebSocket connections. Turn on WebSocket support for this address in that proxy."
)

// webSocketStopped is whether a request was a WebSocket's opening until a
// proxy on its way took off what makes it one: Upgrade and Connection are the
// connection's own headers, which a proxy not told to carry them drops, and
// passes the rest on as it came. Nothing but a WebSocket's opening has a key.
func webSocketStopped(request *http.Request) bool {
	return request.Header.Get("Sec-WebSocket-Key") != "" && !websocket.IsWebSocketUpgrade(request)
}

// registerWebSocketStoppedAnswer says why to a WebSocket a proxy stopped,
// whatever it was opened to: a program that holds one (an app's socket mode)
// has no other way, and was told only that its request was a bad one.
func registerWebSocketStoppedAnswer(event *core.ServeEvent) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: "leafenWebSocketStopped", Priority: apis.DefaultPanicRecoverMiddlewarePriority + 2,
		Func: func(request *core.RequestEvent) error {
			if !webSocketStopped(request.Request) {
				if websocket.IsWebSocketUpgrade(request.Request) && !liveline.Within(request.Request) {
					serverTunnelOf(request.App).noteLiveOpened(request.Request.Header.Get("Origin"))
				}
				return request.Next()
			}
			request.Response.Header().Set("Upgrade", "websocket")
			if request.Request.URL.Path == liveline.Path {
				// A screen trying whether one opens yet, every few minutes: its answer, and no failure to log.
				// It says where, and the settings' what it found at the door besides (web/src/lib/addressLive.ts).
				way, asked := liveByRequests, request.Request.URL.Query()
				if asked.Get("door") == "none" {
					way = liveByNone
				}
				serverTunnelOf(request.App).noteLiveStopped(asked.Get("at"), way)
				return request.JSON(http.StatusUpgradeRequired, map[string]any{"error": map[string]any{
					"code": errorCodeWebSocketStopped, "message": webSocketStoppedMessage}})
			}
			return refuseInOwnForm(request, serverRefusal{status: http.StatusUpgradeRequired, code: errorCodeWebSocketStopped,
				message: webSocketStoppedMessage, position: diagnosticSourcePosition(0)})
		},
	})
}
