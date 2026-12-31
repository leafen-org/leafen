package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An open collaboration socket keeps the access it was admitted with only
// while that access holds. Each socket is checked again by the same rules
// that admitted it: when a session is revoked, when a page moves to or out
// of the trash, as soon as the access revision shows a permission, a
// membership or a page's place changed, and every few seconds for anything
// else. A socket whose session no longer holds, whose page it may no longer
// open, or whose page changed between editable and read-only is closed; the
// editor reconnects under its current access. A writable socket's every write
// is also gated: once the access revision moved past what the socket was last
// checked at, it is checked again before the write is applied, so a write
// that reaches the server after a permission change is committed is refused.

const (
	ygoRoomAuthorizationStoreKey = "leafenYgoRoomAuthorization"
	ygoAccessRecheckInterval     = 10 * time.Second
	// How often open sockets look at the access revision; one row is read.
	ygoAccessRevisionPollInterval = 500 * time.Millisecond
)

// ygoRoomAccess is what a socket was admitted with.
type ygoRoomAccess struct {
	UserID      string
	SessionID   string
	WorkspaceID string
	ReadOnly    bool
	// ViewOnly is someone who may only view or comment: they aren't among the
	// people on the page. Someone a lock or
	// the trash holds off editing still is.
	ViewOnly bool
	// RowPage is a database item's body rather than a page.
	RowPage bool
}

// ygoOpenSocket is one collaboration request, admitted or not yet.
type ygoOpenSocket struct {
	cancel   context.CancelFunc
	token    string
	room     string
	access   ygoRoomAccess
	admitted bool
	// The access revision the socket's access was last found to hold at.
	checkedRevision int64
}

type ygoAccessRecheck struct {
	mu      sync.Mutex
	sockets map[*http.Request]*ygoOpenSocket
	wake    chan struct{}
	cancel  context.CancelFunc
	done    chan struct{}
}

func newYgoAccessRecheck() *ygoAccessRecheck {
	return &ygoAccessRecheck{sockets: map[*http.Request]*ygoOpenSocket{}, wake: make(chan struct{}, 1)}
}

// evaluateRoomAccess applies the admission rules to a signed-in person's
// token for a room.
func (a *ygoRoomAuthorization) evaluateRoomAccess(userID, token, room string) (ygoRoomAccess, bool) {
	// A person's key opens the room too, within its workspaces and what its
	// scope allows, while its own page and their organizations let it use the
	// API (authenticateUserKey, which judged it as it came); the socket is
	// checked again by the key as by a session.
	if strings.HasPrefix(token, userKeyPrefix) {
		key, found, err := findUserKey(a.app, token)
		if err != nil || !found || key.OwnerID != userID {
			return ygoRoomAccess{}, false
		}
		if !key.takesAPI() {
			return ygoRoomAccess{}, false
		}
		access, ok := a.evaluateRoomAccessAs(userID, "key:"+key.ConnectionID, room)
		if !ok || !slices.Contains(key.WorkspaceIDs, access.WorkspaceID) {
			return ygoRoomAccess{}, false
		}
		scope, err := userKeyEffectiveScope(a.app, key, []string{access.WorkspaceID})
		// dropped read: unread, the room is refused, the narrower side; the socket asks again
		if err != nil || scope < userKeyScopeRead {
			return ygoRoomAccess{}, false
		}
		denial, err := userKeyPolicyDenial(a.app, key, scope, []string{access.WorkspaceID})
		// dropped read: unread, the room is refused, the narrower side; the socket asks again
		if err != nil || denial != "" {
			return ygoRoomAccess{}, false
		}
		access.ReadOnly = access.ReadOnly || scope < userKeyScopeContent
		if !access.ReadOnly && !key.ofApp() {
			// A socket has no one to ask: what an agent writes where people from
			// outside read, after it read what came from there, goes by a request
			// (outside_readers.go), and the room is for reading.
			access.ReadOnly, err = roomWritesOutside(a.app, key.ConnectionID, access.WorkspaceID, room)
			// dropped read: unread, the room is refused, the narrower side; the socket asks again
			if err != nil {
				return ygoRoomAccess{}, false
			}
		}
		return access, true
	}
	sessionID, state, err := admittedBrowserSession(a.app, token, userID)
	// dropped read: unread, the room is refused, the narrower side; the socket asks again
	if err != nil {
		return ygoRoomAccess{}, false
	}
	// A held sign-in opens no room before its first steps (account_link_sign_in.go).
	if held, err := signInHeld(a.app, state.Method, sessionID, userID); err != nil || held {
		return ygoRoomAccess{}, false
	}
	countPreviousSessionToken(a.app, sessionID, state)
	return a.evaluateRoomAccessOnLogin(userID, sessionID, state.MadeBy, room)
}

// evaluateRoomAccessOnLogin is evaluateRoomAccessAs on a login: one an agent
// allowed only reads where that agent would be asked before it writes.
func (a *ygoRoomAuthorization) evaluateRoomAccessOnLogin(userID, sessionID, madeBy, room string) (ygoRoomAccess, bool) {
	access, ok := a.evaluateRoomAccessAs(userID, sessionID, room)
	if !ok || access.ReadOnly || madeBy == "" {
		return access, ok
	}
	var err error
	access.ReadOnly, err = roomWritesOutside(a.app, madeBy, access.WorkspaceID, room)
	// dropped read: unread, the room is refused, the narrower side; the socket asks again
	return access, err == nil
}

// recheckRoomAccess applies the admission rules again to an admitted socket:
// a person's holds while the sign-in it was admitted on does, whatever token
// that sign-in moved on to since (auth_session_token_rotation.go); a key's
// is checked by the key again.
func (a *ygoRoomAuthorization) recheckRoomAccess(admitted ygoRoomAccess, token, room string) (ygoRoomAccess, bool) {
	if strings.HasPrefix(token, userKeyPrefix) {
		return a.evaluateRoomAccess(admitted.UserID, token, room)
	}
	state, err := openAuthSessionState(a.app, admitted.SessionID, admitted.UserID)
	// dropped read: unread, the room is refused, the narrower side; the socket asks again
	if err != nil {
		return ygoRoomAccess{}, false
	}
	return a.evaluateRoomAccessOnLogin(admitted.UserID, admitted.SessionID, state.MadeBy, room)
}

// evaluateRoomAccessAs is what a sign-in, a session or a key, may do in the room.
func (a *ygoRoomAuthorization) evaluateRoomAccessAs(userID, sessionID, room string) (ygoRoomAccess, bool) {
	if room == "" || len(room) > maxWorkspacePermissionIdentifierLength {
		return ygoRoomAccess{}, false
	}
	if a.settlement != nil && !a.settlement.allowsRoom(room) {
		return ygoRoomAccess{}, false
	}
	access := ygoRoomAccess{UserID: userID, SessionID: sessionID}
	// dropped read: unread, the room is refused, the narrower side; the socket asks again
	if rowPage, err := isDatabaseRowPageRoom(a.app, room); err != nil {
		return ygoRoomAccess{}, false
	} else if rowPage {
		// dropped read: unread, the room is refused, the narrower side; the socket asks again
		if leased, leaseErr := workspaceMarkdownReplacePageLeased(a.app, room, ""); leaseErr != nil || leased {
			return ygoRoomAccess{}, false
		}
		access.RowPage = true
		access.WorkspaceID, access.ReadOnly, err = authorizeDatabaseRowBodyRoom(a.app, userID, room)
		access.ViewOnly = access.ReadOnly
		// dropped read: unread, the room is refused, the narrower side; the socket asks again
		return access, err == nil
	}
	// Someone who can only view or comment on the page reads it through a
	// socket that takes no edits.
	viewOnly := false
	authorization, err := decidedBesideHeldDatabase(a.app, room, func(app core.App) (pageAuthorization, error) {
		return authorizePage(app, userID, room, permissionWorkspaceWrite)
	})
	if isPermissionDenied(err) {
		viewOnly = true
		authorization, err = authorizePage(a.app, userID, room, permissionWorkspaceRead)
	}
	if err != nil {
		return ygoRoomAccess{}, false
	}
	// dropped read: unread, the room is refused, the narrower side; the socket asks again
	if leased, leaseErr := workspaceMarkdownReplacePageLeased(a.app, room, ""); leaseErr != nil || leased {
		return ygoRoomAccess{}, false
	}
	// A page in the trash, or under one, stays readable but takes no edits
	// until it is restored, but for its maker's while it is a draft
	// (page_drafts.go); so does a locked page, unless this person has
	// unlocked it for themselves.
	trashed, err := pageTrashHoldsOff(a.app, room, userID)
	// dropped read: unread, the room is refused, the narrower side; the socket asks again
	if err != nil {
		return ygoRoomAccess{}, false
	}
	locked, err := pageLockedFor(a.app, authorization.Page, userID)
	// dropped read: unread, the room is refused, the narrower side; the socket asks again
	if err != nil {
		return ygoRoomAccess{}, false
	}
	access.WorkspaceID, access.ReadOnly, access.ViewOnly = authorization.Workspace.WorkspaceID, trashed || locked || viewOnly, viewOnly
	return access, true
}

// openSocket registers a collaboration request so its socket can be closed
// by cancelling the request.
func (a *ygoRoomAuthorization) openSocket(request *http.Request) (*http.Request, func()) {
	ctx, cancel := context.WithCancel(request.Context())
	request = request.WithContext(ctx)
	a.recheck.mu.Lock()
	a.recheck.sockets[request] = &ygoOpenSocket{cancel: cancel}
	a.recheck.mu.Unlock()
	return request, func() {
		a.recheck.mu.Lock()
		delete(a.recheck.sockets, request)
		a.recheck.mu.Unlock()
		cancel()
	}
}

func (a *ygoRoomAuthorization) admitSocket(request *http.Request, token, room string, access ygoRoomAccess, revision int64) {
	a.recheck.mu.Lock()
	defer a.recheck.mu.Unlock()
	if socket := a.recheck.sockets[request]; socket != nil {
		socket.token, socket.room, socket.access, socket.admitted = token, room, access, true
		socket.checkedRevision = revision
	}
}

// accessStillHolds tells whether a socket's current access is the one it
// was admitted with.
func accessStillHolds(admitted, current ygoRoomAccess, ok bool) bool {
	return ok && current.SessionID == admitted.SessionID &&
		current.WorkspaceID == admitted.WorkspaceID && current.ReadOnly == admitted.ReadOnly &&
		current.ViewOnly == admitted.ViewOnly
}

// writeGate admits a writable socket's write only while its access holds.
// The access revision is read with each write; when it moved since the
// socket was last checked, the socket is checked again first, and one that
// may no longer write is closed and the write dropped.
func (a *ygoRoomAuthorization) writeGate(request *http.Request) func() bool {
	return func() bool {
		// A server whose data moved to another, or a standby whose own data
		// the primary's replaces, takes no live edit either.
		awaitReplicaOwner(request.Context(), a.app)
		if serverChangesElsewhere(a.app) {
			return false
		}
		// Nor does one that can't reach its backup place, where its standby may
		// take over. What it drops is sent again once it takes changes: the
		// socket closes then, and the writer's copy syncs as it comes back.
		if replicationPaused(a.app) {
			return false
		}
		// Copy/move fences are durable jobs, outside the access revision.
		// An already admitted socket must observe the fence on every write.
		a.recheck.mu.Lock()
		held := a.recheck.sockets[request]
		room, workspaceID := "", ""
		if held != nil {
			room, workspaceID = held.room, held.access.WorkspaceID
		}
		a.recheck.mu.Unlock()
		if room == "" {
			return false
		}
		// Nor one whose workspace is moving or moved to another server.
		if _, moved := workspaceMovedTo(a.app, workspaceID); moved && !workspaceMoveGathering(workspaceID) {
			return false
		}
		fenced, fenceErr := roomWritesHeld(a.app, room)
		// dropped read: unread, the writes are held back as under a fence and stay in the writer's copy, the safe side
		if fenceErr != nil || fenced {
			// What a fence drops stays in the writer's copy, so the socket
			// closes with it: the writer opens the room again once the page
			// takes edits (it isn't let in while fenced), and its sync sends
			// the write then. Kept open, the socket would never send it again.
			if fenced && held != nil {
				held.cancel()
			}
			return false
		}
		revision, err := currentAccessRevision(a.app)
		// dropped read: unread, the writes are held back and stay in the writer's copy, the safe side
		if err != nil {
			return false
		}
		a.recheck.mu.Lock()
		socket := a.recheck.sockets[request]
		if socket == nil || !socket.admitted {
			a.recheck.mu.Unlock()
			return false
		}
		if socket.checkedRevision == revision {
			a.recheck.mu.Unlock()
			return true
		}
		token, room, access := socket.token, socket.room, socket.access
		a.recheck.mu.Unlock()
		current, ok := a.recheckRoomAccess(access, token, room)
		if !accessStillHolds(access, current, ok) {
			socket.cancel()
			return false
		}
		a.recheck.mu.Lock()
		if socket.checkedRevision < revision {
			socket.checkedRevision = revision
		}
		a.recheck.mu.Unlock()
		return true
	}
}

// recheckOpenSockets closes the sockets whose access no longer holds as
// admitted.
func (a *ygoRoomAuthorization) recheckOpenSockets() {
	a.recheck.mu.Lock()
	sockets := make([]*ygoOpenSocket, 0, len(a.recheck.sockets))
	for _, socket := range a.recheck.sockets {
		if socket.admitted {
			sockets = append(sockets, socket)
		}
	}
	a.recheck.mu.Unlock()
	for _, socket := range sockets {
		// One whose check meets a defect closes, its access not known to
		// hold, and the rest are checked all the same (panic_guard.go).
		holds := false
		runGuarded(a.app, "access recheck", func() {
			current, ok := a.recheckRoomAccess(socket.access, socket.token, socket.room)
			holds = accessStillHolds(socket.access, current, ok)
		})
		if !holds {
			socket.cancel()
		}
	}
}

func (a *ygoRoomAuthorization) hasAdmittedSockets() bool {
	a.recheck.mu.Lock()
	defer a.recheck.mu.Unlock()
	for _, socket := range a.recheck.sockets {
		if socket.admitted {
			return true
		}
	}
	return false
}

func (a *ygoRoomAuthorization) wakeAccessRecheck() {
	select {
	case a.recheck.wake <- struct{}{}:
	default:
	}
}

// StartAccessRecheck checks open sockets whenever woken and every few
// seconds.
func (a *ygoRoomAuthorization) StartAccessRecheck() {
	a.recheck.mu.Lock()
	defer a.recheck.mu.Unlock()
	if a.recheck.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.recheck.cancel, a.recheck.done = cancel, make(chan struct{})
	go runGuardedLoop(ctx, a.app, "access recheck runner", a.recheck.done, func(ctx context.Context, done chan struct{}) {
		defer close(done)
		ticker := time.NewTicker(ygoAccessRecheckInterval)
		defer ticker.Stop()
		poll := time.NewTicker(ygoAccessRevisionPollInterval)
		defer poll.Stop()
		// dropped read: unread, the first look reads a change and rechecks
		// the open rooms, as after one.
		seen, _ := currentAccessRevision(a.app)
		for {
			select {
			case <-ctx.Done():
				return
			case <-a.recheck.wake:
			case <-ticker.C:
			case <-poll.C:
				if !a.hasAdmittedSockets() {
					continue
				}
				revision, err := currentAccessRevision(a.app)
				// dropped read: unread, this look is skipped and the next one looks again
				if err != nil || revision == seen {
					continue
				}
				seen = revision
			}
			a.recheckOpenSockets()
		}
	})
}

func (a *ygoRoomAuthorization) ShutdownAccessRecheck(ctx context.Context) error {
	a.recheck.mu.Lock()
	cancel, done := a.recheck.cancel, a.recheck.done
	a.recheck.cancel, a.recheck.done = nil, nil
	a.recheck.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("collaboration access recheck shutdown: %w", ctx.Err())
	}
}

// recheckCollaborationAccessAfterCommit checks open sockets once the
// current change is committed: a revoked session or a page that moved to
// or out of the trash.
func recheckCollaborationAccessAfterCommit(app core.App) {
	wake := func() {
		if authorization, ok := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization); ok {
			authorization.wakeAccessRecheck()
		}
	}
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				wake()
			}
			return nil
		})
		return
	}
	wake()
}
