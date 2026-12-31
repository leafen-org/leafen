package app

import (
	"context"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/gorilla/websocket"
)

// The change check's wait goes over a socket:
// over plain HTTP/1.1 a browser keeps six connections to a
// server, so six tabs each holding a waiting check took them all and every
// other request of those tabs waited the 25 seconds out; a socket doesn't
// count toward them. The server says {"changed":true} when the person's page
// list or sharing moved, {"notified":true} when a notice came,
// {"layout":<revision>} when their sidebar layout changed and
// {"people":true} when the workspace's People did, {"workspaces":true} when
// a workspace of the person's was renamed or given another icon
// (workspace_look_follow.go), {"server":true} to an administrator (an SSO
// connection's too) when the server's settings changed
// (server_settings_follow.go), whose open settings
// then read them again, {"apps":true} to everyone when the server's apps or
// who may use them changed (apps_changed_follow.go), whose open app lists and
// app places then read them again, {"standing":true} to everyone when whether
// the server takes changes moved (server_standing_follow.go), whose band then
// reads it again, {"account":true} when the person's own preferences
// changed elsewhere (account_preferences_follow.go), which their screen then
// reads again, {"connections":true} when their MCP connections' settings
// changed (mcp_connections_follow.go), whose open token page then reads them
// again, {"sharing":true} when a page's sharing there changed
// (page_sharing_follow.go), whose open share window then reads it again, and
// {"graphs":[…]} when a page whose content
// its sidebar draws changed (workspace_change_graphs.go), and the screen then
// asks its short check as before, reads the layout again unless it has that
// revision, reads its workspaces again, or reads those pages again. Like a
// page's socket it carries its token in a subprotocol (socket_sign_in.go),
// opens only from the app's own pages, and counts toward the person's live
// sockets (collaborationSocketsPerPerson). As it opens it says what its
// screen missed since it started, or since it last heard, where the screen
// asks (workspace_change_missed.go, workspace_change_heard.go).

const workspaceChangeSocketPath = "/workspaces/{workspaceId}/change-socket"

// Its origin is checked before it opens, as a page socket's is.
// Of the subprotocols it agrees to, "leafen.missed" first: a screen that
// offers it hears what it missed as it opens.
var workspaceChangeSocketUpgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true },
	Subprotocols: append([]string{socketMissedSubprotocol}, socketSubprotocols...)}

func registerWorkspaceChangeSocketRoute(event *core.ServeEvent) {
	keepMarksFromNow()
	event.Router.GET(apiRoot+workspaceChangeSocketPath, serveWorkspaceChangeSocket)
	registerServerSettingsFollow(event)
}

func serveWorkspaceChangeSocket(event *core.RequestEvent) error {
	asked := time.Now()
	if !socketOriginAllowed(event.Request, socketOriginsOf(event.App)) {
		return apiError(event, http.StatusForbidden, errorCodePermissionDenied, "This page can't open the workspace's changes.")
	}
	rooms, _ := event.App.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization)
	if rooms == nil {
		return apiError(event, http.StatusInternalServerError, errorCodeWorkspaceChangeProbeFailed, "Couldn't follow the workspace's changes.")
	}
	signIn, err := rooms.socketSignInOf(socketToken(event.Request))
	if err != nil {
		return refuseSocketSignIn(event, &workspaceChangeSocketUpgrader, err)
	}
	user, workspaceID := signIn.user, strings.TrimSpace(event.Request.PathValue("workspaceId"))
	signIn.follows = []string{workspaceID}
	if !signIn.reaches(workspaceID) {
		return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
	}
	if _, member := workspacePageListSince(event.App, user.Id, workspaceID); !member {
		if _, err := readGuestWorkspaceChangeSnapshot(event.App, user.Id, workspaceID, true); err != nil {
			return refusalUnlessStorage(err, func() error {
				return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
			})
		}
	}
	release, _, admitted := rooms.admitPersonSocket(event.Request)
	if !admitted {
		event.Response.Header().Set("Retry-After", collaborationSocketRetryAfter)
		return apiError(event, http.StatusTooManyRequests, errorCodeRateLimited,
			"Too many live connections for one person. Close some tabs, or try again shortly.")
	}
	defer release()
	conn, err := workspaceChangeSocketUpgrader.Upgrade(event.Response, event.Request, nil)
	if err != nil {
		return nil
	}
	defer conn.Close()
	ctx, cancel := context.WithCancel(event.Request.Context())
	defer cancel()
	watch := workspacePageListWatchFor(event.App)
	// Its waiter stays registered while it is open, so what comes between
	// two waits ends the next (workspacePageListWatch.hold).
	waiter := watch.hold(workspaceID, user.Id)
	defer watch.release(waiter)
	if !tellMissedOnOpening(event.App, conn, watch, waiter, event.Request, asked) {
		return nil
	}
	// The screen says only which pages' content its sidebar draws
	// (workspace_change_graphs.go); a read ends when it closes.
	conn.SetReadLimit(workspaceChangeSocketReadLimit)
	go func() {
		// A defect in reading ends this socket alone (panic_guard.go).
		defer cancel()
		runGuarded(event.App, "workspace change socket", func() {
			for {
				kind, message, err := conn.ReadMessage()
				if err != nil {
					return
				}
				if kind == websocket.TextMessage {
					watch.takeWatchedGraphsWord(event.App, waiter, message)
				}
			}
		})
	}()
	// What of the guest's the screen was last told of, read at its first wait
	// and kept from one to the next so a change between them isn't missed;
	// a member's page list mark likewise, read as the socket opens and then
	// as each wait ends (2026-11-15: read again as each wait began, a page
	// made while the socket told of the last change or rested was taken as
	// already told of, and never reached the open sidebar).
	var seenByGuest *guestSeen
	since, member := workspacePageListSince(event.App, user.Id, workspaceID)
	// A screen that hears what it missed is told how far it has heard, with
	// each word or, nothing changing, every so often alone (workspace_change_heard.go);
	// one that doesn't, a tab open since an older release, is pinged as often.
	// Either way the socket is never quiet as long as the minute a proxy
	// closes it after.
	hears, heardLast := conn.Subprotocol() == socketMissedSubprotocol, time.Time{}
	for ctx.Err() == nil {
		started := time.Now()
		var end workspacePageListWaitEnd
		guestChanged := false
		if member {
			end = watch.waitHeld(ctx, event.App, waiter, since, true, 0, false, firstWaitShort(workspacePageListWaitLimit, hears && heardLast.IsZero()))
		} else {
			if seenByGuest == nil {
				first := readGuestSeen(event.App, user.Id, workspaceID)
				seenByGuest = &first
			}
			end, guestChanged = waitGuestWorkspaceChange(ctx, event.App, watch, waiter, seenByGuest,
				firstWaitShort(workspaceGuestNoticeWait, hears && heardLast.IsZero()))
		}
		if ctx.Err() != nil {
			return nil
		}
		notified, layout := end.notified, end.layout
		after, stillMember := workspacePageListSince(event.App, user.Id, workspaceID)
		// The person's workspaces changing is a change too: the screen asks,
		// and its menu lists them as they are now.
		changed := member != stillMember || (member && after != since) || guestChanged || end.joined || end.favorites
		// People changed: an open People list reads itself again (a guest's has none).
		people := end.people && stillMember
		since, member = after, stillMember
		tells := changed || notified || layout != 0 || people || end.workspaces || end.server || end.apps || end.standing || end.account ||
			end.connections || end.sharing || len(end.graphs) > 0
		// A sign-in of the person's ended, or the wait ran out: if this
		// socket's own sign-in is gone, the screen is told to look again,
		// finds it gone and shows the sign-in screen, and the socket closes
		// as logged out (2026-11-05: an administrator's "로그아웃" left the
		// person's open screen as it was; 2026-12-15: the token alone was
		// read, which a sign-in that ended still had, so its socket went on
		// hearing that something changed).
		if (end.signInEnded || !tells) && rooms.socketSignInEnded(signIn) {
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			_ = conn.WriteJSON(map[string]bool{"changed": true, "notified": false})
			closeSocketLoggedOut(conn)
			return nil
		}
		if tells {
			said := map[string]any{"changed": changed, "notified": notified}
			if len(end.graphs) > 0 {
				said["graphs"] = end.graphs
			}
			if layout != 0 {
				said["layout"] = layout
			}
			if people {
				said["people"] = true
			}
			if end.workspaces {
				said["workspaces"] = true
			}
			if end.server {
				said["server"] = true
			}
			if end.apps {
				said["apps"] = true
			}
			if end.standing {
				said["standing"] = true
			}
			if end.account {
				said["account"] = true
			}
			if end.connections {
				said["connections"] = true
			}
			if end.sharing {
				said["sharing"] = true
			}
			heardLast = end.at
			if hears {
				said["heard"] = heardAt(end.at)
			}
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteJSON(said); err != nil {
				return nil
			}
		} else if end.at.Sub(heardLast) >= changeSocketHeardAlone {
			heardLast = end.at
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if hears {
				err = conn.WriteJSON(map[string]string{"heard": heardAt(end.at)})
			} else {
				err = conn.WriteMessage(websocket.PingMessage, nil)
			}
			if err != nil {
				return nil
			}
		} else if time.Since(started) < time.Second {
			// A wait ended early with nothing to tell: another sign-in of the
			// person's ended. It rests a moment rather than spin.
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		}
	}
	return nil
}

// firstWaitShort is a wait's limit: none for a socket's first where its
// screen is still to be told how far it has heard, which it then is at once.
func firstWaitShort(limit time.Duration, first bool) time.Duration {
	if first {
		return 0
	}
	return limit
}

// waitGuestWorkspaceChange is a guest screen's wait: its notices and layout,
// and what it may see there — the pages shared with it, and the workspace's
// pages as its ten-second check followed them (its change snapshot). It ends
// early once anyone's sharing changes on the server, so a page newly shared
// with the guest, or taken back, reaches their open sidebar within about a
// second; it says changed only when the guest's own
// snapshot moved from what was seen before (seen), at once when it already
// had (2026-11-11: with the socket open the guest's screen never asked, and
// newly shared pages showed only after a reload).
func waitGuestWorkspaceChange(
	ctx context.Context, app core.App, watch *workspacePageListWatch, waiter *workspacePageListWaiter, seen *guestSeen, limit time.Duration,
) (workspacePageListWaitEnd, bool) {
	workspaceID, userID := waiter.workspaceID, waiter.userID
	end := workspacePageListWaitEnd{at: time.Now()}
	// The access revision is read first: a change after it ends the wait,
	// and one before it the snapshot read after it already holds.
	access, accessErr := currentAccessRevision(app)
	if seen.moved(readGuestSeen(app, userID, workspaceID)) {
		return end, true
	}
	// dropped read: unread, the guest's list is taken as unreadable and read again at the next change
	end = watch.waitHeld(ctx, app, waiter, 0, false, access, accessErr == nil, limit)
	if ctx.Err() != nil {
		return end, false
	}
	return end, seen.moved(readGuestSeen(app, userID, workspaceID))
}

// guestSeen is a guest's change snapshot as last read, or that it couldn't be.
type guestSeen struct {
	snapshot workspaceChangeSnapshot
	readable bool
}

func readGuestSeen(app core.App, userID, workspaceID string) guestSeen {
	snapshot, err := readGuestWorkspaceChangeSnapshot(app, userID, workspaceID, true)
	// The server's access revision moves for sharing anywhere; the rest of
	// the snapshot says what of the guest's did.
	snapshot.AccessRevision = 0
	// dropped read: unread, the guest's list is taken as unreadable and read again at the next change
	return guestSeen{snapshot: snapshot, readable: err == nil}
}

// moved says whether now differs from what was seen, which it then becomes.
func (seen *guestSeen) moved(now guestSeen) bool {
	if now == *seen {
		return false
	}
	*seen = now
	return true
}
