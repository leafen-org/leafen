package app

import (
	"context"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/gorilla/websocket"
)

// The socket a signed-in screen of the server holds while it is in view —
// every app's (shared-web/src/openOnServer.ts) — so the server counts its
// person as having the server open (personOnline), as a page's socket and
// the workspace's change socket do: the service chooser, the account page,
// a service's screens and an app's frame hold no other, nor do the pages and
// the server management page for a person with no workspace. It carries what
// a service tells the person's screens that hear of it, that something of
// theirs there changed (person_open_tell.go); the server pings it to keep it
// through proxies, and closes it as its sign-in ends (sign_ins_ended_tell.go),
// or at once where it ended before (socket_sign_in.go). Like the
// other sockets it carries its token in a subprotocol (socket_sign_in.go),
// opens only from the app's own pages, and counts toward the person's live
// sockets (collaborationSocketsPerPerson). Its address and what it carries
// are its contract's (contracts/open-screen-wire.json). A page's first one
// hears, as its screens first say what they hear of, what changed for them
// before (person_open_missed.go).

// personOpenSocketBeat is how often the socket is pinged and its sign-in
// read again: well inside a proxy's idle minute, and how long a sign-in that
// ended still counts.
const personOpenSocketBeat = 25 * time.Second

// Of the subprotocols it agrees to, "leafen.missed" first: a screen that
// offers it hears what it missed as it first says what it hears of.
var personOpenSocketUpgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true },
	Subprotocols: append([]string{socketMissedSubprotocol}, socketSubprotocols...)}

func registerPersonOpenSocketRoute(event *core.ServeEvent) {
	event.Router.GET(apiRoot+personOpenSocketPath, servePersonOpenSocket)
}

func servePersonOpenSocket(event *core.RequestEvent) error {
	if !socketOriginAllowed(event.Request, socketOriginsOf(event.App)) {
		return apiError(event, http.StatusForbidden, errorCodePermissionDenied, "This page can't hold the server open.")
	}
	rooms, _ := event.App.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization)
	if rooms == nil {
		return apiError(event, http.StatusServiceUnavailable, errorCodeServerBusy, "Leafen is still starting; try again shortly.")
	}
	signIn, err := rooms.socketSignInOf(socketToken(event.Request))
	if err != nil {
		return refuseSocketSignIn(event, &personOpenSocketUpgrader, err)
	}
	release, _, admitted := rooms.admitPersonSocket(event.Request)
	if !admitted {
		event.Response.Header().Set("Retry-After", collaborationSocketRetryAfter)
		return apiError(event, http.StatusTooManyRequests, errorCodeRateLimited,
			"Too many live connections for one person. Close some tabs, or try again shortly.")
	}
	defer release()
	conn, err := personOpenSocketUpgrader.Upgrade(event.Response, event.Request, nil)
	if err != nil {
		return nil
	}
	defer conn.Close()
	ctx, cancel := context.WithCancel(event.Request.Context())
	defer cancel()
	screen := openScreenOf(signIn.user.Id)
	defer screen.leave()
	screen.asksMissed = conn.Subprotocol() == socketMissedSubprotocol
	// The screen says only which services' changes it hears of; reading hears it close too.
	conn.SetReadLimit(openScreenSaidBytes)
	go func() {
		// A defect in reading ends this socket alone (panic_guard.go).
		defer cancel()
		runGuarded(event.App, "person socket", func() {
			for {
				_, message, err := conn.ReadMessage()
				if err != nil {
					return
				}
				screen.heard(message)
			}
		})
	}()
	beat := time.NewTicker(personOpenSocketBeat)
	defer beat.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-screen.toldNow:
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			for _, service := range screen.takeTold() {
				if err := conn.WriteMessage(websocket.TextMessage, changedMessage(service)); err != nil {
					return nil
				}
			}
			continue
		case word := <-screen.missed:
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			for _, message := range missedMessages(word) {
				if err := conn.WriteMessage(websocket.TextMessage, message); err != nil {
					return nil
				}
			}
			continue
		case <-screen.asked:
		case <-beat.C:
		}
		if rooms.socketSignInEnded(signIn) {
			closeSocketLoggedOut(conn)
			return nil
		}
		if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second)); err != nil {
			return nil
		}
	}
}
