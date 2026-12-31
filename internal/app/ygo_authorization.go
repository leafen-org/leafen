package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/gorilla/websocket"
	ygowebsocket "github.com/reearth/ygo/provider/websocket"

	"leafen.org/leafen/internal/roomclosing"
)

const errorCodeYgoRoomInvalidationFailed = "LEAFEN_YGO_ROOM_INVALIDATION_FAILED"

type workspaceRoomInvalidator interface {
	InvalidateWorkspace(workspaceID string) error
}

type ygoRoomAuthorization struct {
	app        core.App
	server     *ygowebsocket.Server
	settlement *ygoPersistenceSettlementOwner

	mu                     sync.Mutex
	changed                chan struct{}
	workspaceDrains        map[string]*ygoWorkspaceDrain
	roomBindings           map[string]ygoRoomBinding
	roomRequestCounts      map[string]int
	workspaceRequestCounts map[string]int
	requestBindings        map[*http.Request]ygoRequestBinding
	activeRooms            map[string]map[string]struct{}
	personSockets          map[string]int
	refusals               collaborationRefusalLog
	recheck                *ygoAccessRecheck
	// dlpPolicies are the DLP policies read for workspaces, by workspace
	// (ygo_dlp_write_check.go).
	dlpPolicies sync.Map
}

func (a *ygoRoomAuthorization) bindPersistenceSettlement(owner *ygoPersistenceSettlementOwner) {
	a.settlement = owner
}

type ygoRoomBinding struct {
	workspaceID string
}

type ygoRequestBinding struct {
	workspaceID string
	roomID      string
}

type ygoWorkspaceDrain struct {
	done chan struct{}
	err  error
}

func newYgoRoomAuthorization(app core.App, server *ygowebsocket.Server) *ygoRoomAuthorization {
	return &ygoRoomAuthorization{
		app:                    app,
		server:                 server,
		changed:                make(chan struct{}),
		workspaceDrains:        map[string]*ygoWorkspaceDrain{},
		roomBindings:           map[string]ygoRoomBinding{},
		roomRequestCounts:      map[string]int{},
		workspaceRequestCounts: map[string]int{},
		requestBindings:        map[*http.Request]ygoRequestBinding{},
		activeRooms:            map[string]map[string]struct{}{},
		personSockets:          map[string]int{},
		recheck:                newYgoAccessRecheck(),
	}
}

// admit decides whether a socket may join its page's room, and how, or how
// it is refused (collaboration_room_refusal.go).
func (a *ygoRoomAuthorization) admit(request *http.Request) (ygowebsocket.ConnectionConfig, *collaborationRoomRefusal) {
	token := socketToken(request)
	user, connection, err := a.socketPerson(token)
	if err != nil {
		a.refusals.note(a.app, request, "", http.StatusUnauthorized, errorCodeUnauthorized, "session")
		if storageFailure(err) {
			return ygowebsocket.ConnectionConfig{}, collaborationRoomTryAgain
		}
		return ygowebsocket.ConnectionConfig{}, collaborationRoomLoggedOut
	}
	// The socket carries its token outside the HTTP session middleware
	// (socket_sign_in.go), so it admits the token through the same
	// open-session read.
	room := strings.TrimSpace(request.PathValue("room"))
	// The revision is read before the access, so a change committed between
	// the two is checked again at the socket's first write.
	revision, err := currentAccessRevision(a.app)
	// dropped read: noted as the server's failure above (500); the socket asks again
	if err != nil {
		a.refusals.note(a.app, request, user.Id, http.StatusInternalServerError, errorCodeUnauthorized, "access_revision")
		return ygowebsocket.ConnectionConfig{}, collaborationRoomTryAgain
	}
	access, ok := a.evaluateRoomAccess(user.Id, token, room)
	if !ok {
		a.refusals.note(a.app, request, user.Id, http.StatusUnauthorized, errorCodePermissionDenied, "room_access")
		return ygowebsocket.ConnectionConfig{}, collaborationRoomRefused
	}
	// A draft opened on a sign-in other than its maker's is kept when left
	// (page_drafts.go); unnoted, the socket asks again.
	if err := notePageDraftOpened(a.app, room, access.SessionID); err != nil {
		a.refusals.note(a.app, request, user.Id, http.StatusInternalServerError, errorCodePageUpdateFailed, "draft_open")
		return ygowebsocket.ConnectionConfig{}, collaborationRoomTryAgain
	}
	if !a.trackAuthorizedRequest(request, room, access.WorkspaceID) {
		a.refusals.note(a.app, request, user.Id, http.StatusUnauthorized, errorCodePermissionDenied, "room_closing")
		return ygowebsocket.ConnectionConfig{}, collaborationRoomTryAgain
	}
	a.admitSocket(request, token, room, access, revision)
	// Opening a page or an item is a read for the read log (read_log.go).
	kind := "page"
	if access.RowPage {
		kind = "row"
	}
	recordContentReads(a.app, access.WorkspaceID, connectionContentReader(user.Id, connection),
		[]contentRead{{Kind: kind, ID: room, How: contentReadOpen}})
	// Opening a page themselves reads the discussions they have now been in (comment_discussions_seen.go).
	if connection.ID == "" && !strings.HasPrefix(access.SessionID, "key:") {
		noteDiscussionsSeenAfterOpen(a.app, user.Id, access.WorkspaceID, room, access.RowPage)
	}
	// Someone a lock or the trash holds off editing is still among the people
	// on the page, though it refuses their writes; someone who may only read
	// isn't: the others learn only that someone
	// is here (collaboration_reader_presence.go).
	// The document reaches them as they may read it (collaboration_reader_mentions.go).
	// The server's warnings about the connection name the person, and the
	// agent connection it came through, with what it sent (a peer the
	// inbound limits close).
	name := "user " + user.Id
	if connection.ID != "" {
		name += " connection " + connection.ID
	}
	writer := ygoPersistenceActor{ActorID: user.Id, Connection: connection}
	config := ygowebsocket.ConnectionConfig{
		ReadOnly:            access.ReadOnly,
		ReadOnlyPresence:    access.ReadOnly,
		PersistenceMetadata: writer,
		Identity:            writer,
		OutboundUpdate:      collaborationReaderUpdates(a.app, user.Id),
		Name:                name,
		// What waits for their connections is bounded for them all together
		// (collaboration_resource.go).
		WriteQueueKey: user.Id,
		// The server says who they are, and they move no cursor but their own.
		OwnAwareness:   true,
		AwarenessState: namedPresenceState(user),
	}
	if access.ViewOnly {
		config.AwarenessState = readerPresenceState
	}
	if !access.ReadOnly {
		config.WriteGate = a.writeGate(request)
	}
	return config, nil
}

func (a *ygoRoomAuthorization) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	// The packaged client's own page opens rooms as the server's own does, and
	// so does a page at an earlier address of the server (socket_earlier_origins.go).
	if !socketOriginAllowed(request, socketOriginsOf(a.app)) {
		a.refusals.note(a.app, request, "", http.StatusForbidden, errorCodePermissionDenied, "origin")
		http.Error(response, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return
	}
	releasePerson, person, admitted := a.admitPersonSocket(request)
	if !admitted {
		a.refusals.note(a.app, request, person, http.StatusTooManyRequests, errorCodeRateLimited, "person_limit")
		if websocket.IsWebSocketUpgrade(request) {
			collaborationRoomCrowded.refuse(response, request)
			return
		}
		response.Header().Set("Content-Type", "application/json")
		response.Header().Set("Retry-After", collaborationSocketRetryAfter)
		response.WriteHeader(http.StatusTooManyRequests)
		_, _ = response.Write([]byte(`{"error":{"code":"` + errorCodeRateLimited + `","message":"Too many live page connections for one person. Close some tabs, or try again shortly."}}`))
		return
	}
	defer releasePerson()
	request, closeSocket := a.openSocket(request)
	defer closeSocket()
	defer a.finishRequest(request)
	config, refusal := a.admit(request)
	if refusal != nil {
		refusal.refuse(response, request)
		return
	}
	a.serveAdmitted(response, admittedRoom(request, config))
}

// collaborationSocketsPerPerson is how many live page connections one person
// may hold at once: each open page or item holds one, so three devices with
// ten tabs of two or three rooms each stay well inside it, while one person
// can't hold the server's connections, goroutines and buffers by opening
// sockets without end (2026-10-18). Over it, a new socket is refused and
// those already open go on.
const (
	collaborationSocketsPerPerson = 100
	collaborationSocketRetryAfter = "30"
)

// admitPersonSocket counts a socket against its person until it closes. A
// socket whose person can't be read goes on, to be refused by Authorize.
func (a *ygoRoomAuthorization) admitPersonSocket(request *http.Request) (func(), string, bool) {
	token := socketToken(request)
	user, _, err := a.socketPerson(token)
	if err != nil || user == nil {
		return func() {}, "", true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.personSockets[user.Id] >= collaborationSocketsPerPerson {
		return nil, user.Id, false
	}
	a.personSockets[user.Id]++
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.personSockets[user.Id]--; a.personSockets[user.Id] <= 0 {
			delete(a.personSockets, user.Id)
		}
	}, user.Id, true
}

func (a *ygoRoomAuthorization) trackAuthorizedRequest(
	request *http.Request,
	roomID string,
	workspaceID string,
) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.trackAuthorizedRoomLocked(roomID, workspaceID) {
		return false
	}
	if _, exists := a.requestBindings[request]; exists {
		return false
	}
	a.requestBindings[request] = ygoRequestBinding{workspaceID: workspaceID, roomID: roomID}
	a.roomRequestCounts[roomID]++
	a.workspaceRequestCounts[workspaceID]++
	a.signalChangedLocked()
	return true
}

func (a *ygoRoomAuthorization) trackAuthorizedRoom(roomID string, workspaceID string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.trackAuthorizedRoomLocked(roomID, workspaceID)
}

func (a *ygoRoomAuthorization) trackAuthorizedRoomLocked(roomID string, workspaceID string) bool {
	if _, draining := a.workspaceDrains[workspaceID]; draining {
		return false
	}
	if binding, exists := a.roomBindings[roomID]; exists && binding.workspaceID != workspaceID {
		return false
	}
	a.roomBindings[roomID] = ygoRoomBinding{workspaceID: workspaceID}
	return true
}

func (a *ygoRoomAuthorization) finishRequest(request *http.Request) {
	a.mu.Lock()
	binding, exists := a.requestBindings[request]
	if !exists {
		a.mu.Unlock()
		return
	}
	delete(a.requestBindings, request)
	a.roomRequestCounts[binding.roomID]--
	if a.roomRequestCounts[binding.roomID] == 0 {
		delete(a.roomRequestCounts, binding.roomID)
		a.removeActiveRoomLocked(binding.workspaceID, binding.roomID)
		delete(a.roomBindings, binding.roomID)
	}
	a.workspaceRequestCounts[binding.workspaceID]--
	if a.workspaceRequestCounts[binding.workspaceID] == 0 {
		delete(a.workspaceRequestCounts, binding.workspaceID)
	}
	a.signalChangedLocked()
	a.mu.Unlock()
}

func (a *ygoRoomAuthorization) OnFirstPeer(_ context.Context, roomID string) {
	a.mu.Lock()
	binding, exists := a.roomBindings[roomID]
	if exists {
		rooms := a.activeRooms[binding.workspaceID]
		if rooms == nil {
			rooms = map[string]struct{}{}
			a.activeRooms[binding.workspaceID] = rooms
		}
		rooms[roomID] = struct{}{}
		a.signalChangedLocked()
	}
	a.mu.Unlock()
	// Before the room sends its peer the states it holds, so the peer hears the
	// position with them (ygo_room_publication.go).
	if exists {
		announceGraphCursorOnRoomOpen(a.app, binding.workspaceID, roomID)
	}
}

// openRoomsOf is the rooms of a workspace open now.
func (a *ygoRoomAuthorization) openRoomsOf(workspaceID string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Sorted(maps.Keys(a.activeRooms[workspaceID]))
}

func (a *ygoRoomAuthorization) OnLastPeer(_ context.Context, roomID string) {
	a.mu.Lock()
	binding, exists := a.roomBindings[roomID]
	if exists && a.roomRequestCounts[roomID] == 0 {
		a.removeActiveRoomLocked(binding.workspaceID, roomID)
		delete(a.roomBindings, roomID)
	}
	a.signalChangedLocked()
	a.mu.Unlock()
}

func (a *ygoRoomAuthorization) InvalidateWorkspace(workspaceID string) error {
	a.mu.Lock()
	if drain, exists := a.workspaceDrains[workspaceID]; exists {
		a.mu.Unlock()
		<-drain.done
		return drain.err
	}
	drain := &ygoWorkspaceDrain{done: make(chan struct{})}
	a.workspaceDrains[workspaceID] = drain
	a.signalChangedLocked()
	a.mu.Unlock()

	err := a.drainWorkspace(workspaceID)
	if err != nil {
		// Callers may go on: the rooms' sockets were cut, and a socket whose
		// access was lowered is closed by the access recheck in any case.
		a.app.Logger().Warn("leafen collaboration rooms not closed; their sockets were cut", "workspace", workspaceID, "error", err)
	}
	a.mu.Lock()
	drain.err = err
	delete(a.workspaceDrains, workspaceID)
	close(drain.done)
	a.signalChangedLocked()
	a.mu.Unlock()
	return err
}

// drainWorkspace closes each open room of the workspace; a room the server
// can't close has its sockets cut, and doesn't keep the others open
// (2026-10-13: the first failure left the rest).
func (a *ygoRoomAuthorization) drainWorkspace(workspaceID string) error {
	var failures error
	// Requests still being let into a room are waited for only so long
	// (2026-10-17: a request that never finished held a member removal open);
	// past that the drain ends with a failure, as a room that couldn't close
	// does, and the access recheck closes what joins late.
	deadline := time.Now().Add(ygoWorkspaceDrainLimit)
	for {
		a.mu.Lock()
		roomID, hasRoom := a.nextActiveRoomLocked(workspaceID)
		if !hasRoom && a.workspaceRequestCounts[workspaceID] == 0 {
			a.mu.Unlock()
			if failures != nil {
				return fmt.Errorf("%s: %w", errorCodeYgoRoomInvalidationFailed, failures)
			}
			return nil
		}
		changed := a.changed
		a.mu.Unlock()

		if !hasRoom {
			select {
			case <-changed:
			case <-time.After(time.Until(deadline)):
				failures = errors.Join(failures, fmt.Errorf("room requests still open after %s", ygoWorkspaceDrainLimit))
				return fmt.Errorf("%s: %w", errorCodeYgoRoomInvalidationFailed, failures)
			}
			continue
		}
		if err := roomclosing.Close(a.server, roomID); err != nil {
			failures = errors.Join(failures, fmt.Errorf("room %s: %w", roomID, err))
			a.closeRoomSockets(roomID)
		}
		a.mu.Lock()
		a.removeActiveRoomLocked(workspaceID, roomID)
		if a.roomRequestCounts[roomID] == 0 {
			delete(a.roomBindings, roomID)
		}
		a.signalChangedLocked()
		a.mu.Unlock()
	}
}

var ygoWorkspaceDrainLimit = 10 * time.Second

// closeRoomSockets cuts the sockets of a room the server couldn't close, as
// the access recheck cuts one; their editors reconnect under their access.
func (a *ygoRoomAuthorization) closeRoomSockets(roomID string) {
	a.mu.Lock()
	requests := []*http.Request{}
	for request, binding := range a.requestBindings {
		if binding.roomID == roomID {
			requests = append(requests, request)
		}
	}
	a.mu.Unlock()
	a.recheck.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(requests))
	for _, request := range requests {
		if socket := a.recheck.sockets[request]; socket != nil {
			cancels = append(cancels, socket.cancel)
		}
	}
	a.recheck.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (a *ygoRoomAuthorization) nextActiveRoomLocked(workspaceID string) (string, bool) {
	for roomID := range a.activeRooms[workspaceID] {
		return roomID, true
	}
	return "", false
}

func (a *ygoRoomAuthorization) removeActiveRoomLocked(workspaceID string, roomID string) {
	rooms := a.activeRooms[workspaceID]
	delete(rooms, roomID)
	if len(rooms) == 0 {
		delete(a.activeRooms, workspaceID)
	}
}

func (a *ygoRoomAuthorization) signalChangedLocked() {
	close(a.changed)
	a.changed = make(chan struct{})
}

// socketPerson is who a socket's token signs in, and the connection a key's
// socket writes through.
func (a *ygoRoomAuthorization) socketPerson(token string) (*core.Record, pageHistoryConnection, error) {
	if !strings.HasPrefix(token, userKeyPrefix) {
		user, err := a.app.FindAuthRecordByToken(token, core.TokenTypeAuth)
		if err != nil {
			return user, pageHistoryConnection{}, err
		}
		// What is read on a login an agent allowed, that agent has read (outside_made_ways.go).
		way, err := madeWayOfLogin(a.app, token, user.Id)
		return user, pageHistoryConnection{agent: way.Agent, way: way.Kind}, err
	}
	key, found, err := findUserKey(a.app, token)
	if err == nil && !found {
		err = errAuthSessionInvalid
	}
	if err != nil {
		return nil, pageHistoryConnection{}, err
	}
	user, err := a.app.FindRecordById("users", key.OwnerID)
	return user, userKeyPageHistoryConnection(key, nil), err
}
