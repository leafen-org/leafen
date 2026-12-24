package messenger

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/reearth/ygo/crdt"
	ygowebsocket "github.com/reearth/ygo/provider/websocket"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/roomclosing"
)

// canvasRooms is where people edit a canvas together: a room for each open
// canvas, by its file's ID, over a live connection of its own
// (/messenger/canvases/<ID>, the Yjs websocket protocol), its document kept
// in the messenger's file. A connection comes in with a ticket its person's
// call was given (canvases.connect) and may write or only read as the canvas
// is given to them; it ends as soon as that changes, they may no longer act
// or their sign-in ends, and the screen asks for another to come back in
// with what it may do then.
type canvasRooms struct {
	web    *web
	server *ygowebsocket.Server
	mu     sync.Mutex
	open   map[*canvasSocket]struct{}
	// held are how many connections each person holds, by their ID.
	held map[string]int
	// tickets wait to be used, each once, within a minute; passes are those
	// for a room another server keeps (canvas_proxy.go).
	tickets map[string]canvasTicket
	passes  map[string]canvasPass
	// settling are the canvases whose words and title wait to be read again.
	settling map[string]*time.Timer
	// editing are the canvases whose update lines wait (canvas_said.go).
	editing map[string]*canvasEdit
	// sizes are how large the open canvases are at most (canvas_size.go).
	sizes map[string]*canvasSize
	// trying has edits tried on a copy one at a time: each takes as much
	// memory as its canvas and all the edit might come to.
	trying sync.Mutex
}

type canvasTicket struct {
	me      caller
	id      string
	expires time.Time
}

// canvasSocket is one screen's connection to a canvas.
type canvasSocket struct {
	me     caller
	file   store.File
	access string
	end    context.CancelCauseFunc
	// host is the server keeping the canvas, "" for one kept here: what its
	// person may do with it there is the host's to say.
	host string
}

// closed ends a canvas's connection with a code its screen understands.
type closed struct {
	code   int
	reason string
}

func (end closed) Error() string            { return end.reason }
func (end closed) CloseCode() (int, string) { return end.code, end.reason }

const (
	// canvasTicketLife is how long a ticket waits to be used.
	canvasTicketLife = time.Minute
	// closedAccess is the close code of a connection whose person's way to
	// the canvas changed: the screen asks again what they may do.
	closedAccess = 4003
	// settleAfter is how long after an edit a canvas's title and words are
	// read again from its document.
	settleAfter = time.Second
	// mostCanvasEdit is the largest change one screen sends at once: a whole
	// book pasted in.
	mostCanvasEdit = 4 << 20
	// mostCanvasMessage is the largest the server sends or takes of a canvas
	// otherwise: all of one, as a screen opens it.
	mostCanvasMessage = 16 << 20
)

func newCanvasRooms(w *web) *canvasRooms {
	rooms := &canvasRooms{web: w, open: map[*canvasSocket]struct{}{}, held: map[string]int{}, tickets: map[string]canvasTicket{}, passes: map[string]canvasPass{}, settling: map[string]*time.Timer{},
		editing: map[string]*canvasEdit{}, sizes: map[string]*canvasSize{}}
	server := ygowebsocket.NewServerWithPersistence(canvasKeeper{rooms})
	server.Authorize = rooms.authorize
	server.RoomIdleTimeout = time.Minute
	server.MaxMessageBytes = mostCanvasEdit
	server.MaxUpdateBytes = mostCanvasMessage
	server.PeerWriteQueueBytes = mostCanvasMessage
	// One person's screens together, however many canvases they open.
	server.KeyWriteQueueBytes = 2 * mostCanvasMessage
	server.AwarenessExpiry = time.Minute
	server.MaxAwarenessClientsPerRoom = 1000
	server.MaxAwarenessBytesPerRoom = 4 << 20
	server.MaxPendingItems = mostWaitingParts
	server.OnLoadDocument = rooms.opened
	server.OnUnloadDocument = rooms.shut
	server.OnPeerUpdate = rooms.takeEdit
	rooms.server = server
	return rooms
}

// ticket makes a ticket for a person to open a canvas once with: a browser's
// socket carries no sign-in of its own.
func (rooms *canvasRooms) ticket(me caller, id string) (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	value := base64.RawURLEncoding.EncodeToString(random)
	now := time.Now()
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	for key, old := range rooms.tickets {
		if now.After(old.expires) {
			delete(rooms.tickets, key)
		}
	}
	rooms.tickets[value] = canvasTicket{me: me, id: id, expires: now.Add(canvasTicketLife)}
	return value, nil
}

// take uses a ticket up: whose it is, for the canvas it was made for.
func (rooms *canvasRooms) take(value, id string) (caller, bool) {
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	found, ok := rooms.tickets[value]
	delete(rooms.tickets, value)
	return found.me, ok && found.id == id && time.Now().Before(found.expires)
}

type canvasSocketKey struct{}

// ServeHTTP lets a person's screen into a canvas's room.
func (rooms *canvasRooms) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	if pass, ok := rooms.takePass(request.URL.Query().Get("ticket"), request.PathValue("room")); ok {
		rooms.pass(response, request, pass)
		return
	}
	me, ok := rooms.take(request.URL.Query().Get("ticket"), request.PathValue("room"))
	// A person of a server this canvas's channel is shared with, joined by
	// that server, has no sign-in here.
	if !ok || me.remote == "" && !rooms.web.live.MayStay(me.account) {
		http.Error(response, "invalid_auth", http.StatusUnauthorized)
		return
	}
	leave := rooms.admit(response, me)
	if leave == nil {
		return
	}
	defer leave()
	file, access, err := rooms.web.canvasByID(request.Context(), me, request.PathValue("room"))
	if err != nil {
		http.Error(response, "canvas_not_found", http.StatusNotFound)
		return
	}
	ctx, end := context.WithCancelCause(request.Context())
	defer end(nil)
	socket := &canvasSocket{me: me, file: file, access: access, end: end}
	defer rooms.enter(ctx, socket)()
	rooms.server.ServeHTTP(response, request.WithContext(context.WithValue(ctx, canvasSocketKey{}, socket)))
}

// enter puts a connection among those asked again whether they may stay —
// one to a room here and one passed to another server's alike —, until the
// function it answers is called.
func (rooms *canvasRooms) enter(ctx context.Context, socket *canvasSocket) (leave func()) {
	rooms.mu.Lock()
	rooms.open[socket] = struct{}{}
	rooms.mu.Unlock()
	guard.Go("canvas connection watched", func() { rooms.watch(ctx, socket) })
	return func() {
		rooms.mu.Lock()
		delete(rooms.open, socket)
		rooms.mu.Unlock()
	}
}

func (rooms *canvasRooms) authorize(request *http.Request) (ygowebsocket.ConnectionConfig, bool) {
	socket, ok := request.Context().Value(canvasSocketKey{}).(*canvasSocket)
	if !ok {
		return ygowebsocket.ConnectionConfig{}, false
	}
	return ygowebsocket.ConnectionConfig{
		ReadOnly:            socket.access == "read",
		ReadOnlyPresence:    true,
		OwnAwareness:        true,
		AwarenessState:      socket.named,
		PersistenceMetadata: socket.me.user.PK,
		Name:                "canvas " + socket.file.ID,
		WriteQueueKey:       socket.me.user.ID,
	}, true
}

// named puts who a screen's person is on what it says of itself to the
// others, whatever it wrote there.
func (socket *canvasSocket) named(state []byte) []byte {
	said := map[string]any{}
	if json.Unmarshal(state, &said) != nil {
		return nil
	}
	said["user"] = map[string]any{"id": socket.me.user.ID}
	kept, err := json.Marshal(said)
	if err != nil {
		return nil
	}
	return kept
}

func (rooms *canvasRooms) check(ctx context.Context, socket *canvasSocket) {
	switch {
	case socket.me.remote != "" && socket.host == "":
		if access, err := socket.me.data.FileAccess(ctx, socket.me.user.PK, socket.file.PK); err != nil || access != socket.access {
			socket.end(closed{closedAccess, "access_changed"})
		}
		return
	// Another server's person passed on to a third server is that server's
	// to say of (federation_tabs.go), as what they may do in the canvas is
	// the third's.
	case socket.me.remote == "" && !rooms.stays(ctx, socket):
		return
	}
	if socket.host != "" {
		// Connected still, and with them in something shared with it.
		known, err := socket.me.data.RemoteServerByID(ctx, socket.host)
		if shares, failed := socket.me.data.SharesWith(ctx, socket.host, socket.me.user.PK); err != nil || failed != nil || !known.Connected() || !shares {
			socket.end(closed{closedAccess, "access_changed"})
		}
		return
	}
	access, err := socket.me.data.FileAccess(ctx, socket.me.user.PK, socket.file.PK)
	if err != nil || access != socket.access {
		socket.end(closed{closedAccess, "access_changed"})
	}
}

// stays ends the connection of someone here who may no longer be here, and
// says whether they may.
func (rooms *canvasRooms) stays(ctx context.Context, socket *canvasSocket) bool {
	if !rooms.web.live.MayStay(socket.me.account) {
		socket.end(closed{realtime.ClosedInactive, "account_inactive"})
		return false
	}
	if paused, err := socket.me.data.AccessPaused(ctx, socket.me.workspace.Org, socket.me.user.PK); err != nil || paused {
		socket.end(closed{realtime.ClosedInactive, "access_paused"})
		return false
	}
	if rooms.web.people.secondFactorKept(ctx, socket.me) != nil {
		socket.end(closed{realtime.ClosedInactive, "two_factor_setup_required"})
		return false
	}
	return true
}

// recheck asks at once about every connection to a canvas, as who may open
// it changed.
func (rooms *canvasRooms) recheck(id string) {
	rooms.mu.Lock()
	sockets := []*canvasSocket{}
	for socket := range rooms.open {
		if socket.file.ID == id {
			sockets = append(sockets, socket)
		}
	}
	rooms.mu.Unlock()
	for _, socket := range sockets {
		rooms.check(context.Background(), socket)
	}
}

// recheckPasses asks at once about the connections passed to a server's
// rooms, as this one was cut off from it.
func (rooms *canvasRooms) recheckPasses(host string) {
	rooms.mu.Lock()
	sockets := []*canvasSocket{}
	for socket := range rooms.open {
		if socket.host == host {
			sockets = append(sockets, socket)
		}
	}
	rooms.mu.Unlock()
	for _, socket := range sockets {
		rooms.check(context.Background(), socket)
	}
}

// recheckPerson asks at once about a person's connections to any canvas, as
// the conversations they are in changed.
func (rooms *canvasRooms) recheckPerson(user int64) {
	rooms.mu.Lock()
	sockets := []*canvasSocket{}
	for socket := range rooms.open {
		if socket.me.user.PK == user {
			sockets = append(sockets, socket)
		}
	}
	rooms.mu.Unlock()
	for _, socket := range sockets {
		rooms.check(context.Background(), socket)
	}
}

// change edits a canvas as the caller, in its room, so whoever has it open
// sees it at once; it is kept once this answers. One deleted before it was
// is answered as any canvas that isn't there.
func (rooms *canvasRooms) change(ctx context.Context, me caller, file store.File, changes []canvasdoc.Change) error {
	return goneCanvas(rooms.bring(ctx, me, file, changes))
}

// bring does change's work; store.ErrNotFound for a canvas no longer there.
func (rooms *canvasRooms) bring(ctx context.Context, me caller, file store.File, changes []canvasdoc.Change) error {
	var refused error
	rooms.settleOthers(ctx, me.data, file, me.user.PK)
	size := rooms.sizeOf(file.ID)
	size.edit.Lock()
	err := rooms.server.Apply(ctx, file.ID, func(doc *crdt.Doc, transact func(func(*crdt.Transaction))) {
		fragment := doc.GetXmlFragment(canvasdoc.Fragment)
		// No other edit comes between, while size.edit is held.
		changes := canvasdoc.WithNames(doc, changes)
		transact(func(txn *crdt.Transaction) {
			for _, change := range changes {
				if refused = canvasdoc.Apply(fragment, txn, change); refused != nil {
					return
				}
			}
		})
	})
	// How large it is now is measured as a screen's next edit comes.
	rooms.keepSize(size, canvasdoc.Size{}, false)
	size.edit.Unlock()
	if refused != nil {
		return refused
	}
	if err != nil && !errors.Is(err, ygowebsocket.ErrNoChanges) {
		return err
	}
	if !rooms.server.FlushRoom(ctx, file.ID) {
		return errors.New("messenger: a canvas's change wasn't kept")
	}
	if err := me.data.Write(ctx, func(w *store.Writer) error {
		return w.AddCanvasUpdates(file.PK, nil, me.user.PK, rooms.web.now())
	}); err != nil {
		return err
	}
	rooms.settle(file.ID)
	rooms.noteEdit(file.ID, me.user.PK)
	return nil
}

// close ends a canvas's room, as it was deleted.
func (rooms *canvasRooms) close(id string) {
	rooms.mu.Lock()
	if timer := rooms.settling[id]; timer != nil {
		timer.Stop()
		delete(rooms.settling, id)
	}
	rooms.mu.Unlock()
	if err := roomclosing.Close(rooms.server, id); err != nil {
		rooms.cut(id)
		guard.Logged().Warn("messenger: a canvas's room not closed; its screens were cut off", "canvas", id, "error", err)
	}
}

// cut ends the connections to a canvas whose room couldn't be closed: their
// screens ask again what they may do.
func (rooms *canvasRooms) cut(id string) {
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	for socket := range rooms.open {
		if socket.host == "" && socket.file.ID == id {
			socket.end(closed{closedAccess, "access_changed"})
		}
	}
}

// closeAll ends every canvas's room; the screens come back in.
func (rooms *canvasRooms) closeAll() {
	for _, id := range rooms.server.Rooms() {
		rooms.close(id)
	}
}

// settleSoon reads a canvas's title and words again a moment after an edit;
// edits coming one after another are read together, at most settleAfter
// after the first.
func (rooms *canvasRooms) settleSoon(id string) {
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	if rooms.settling[id] == nil {
		rooms.settling[id] = guard.After(settleAfter, "canvas settled", func() { rooms.settle(id) })
	}
}

// settleOthers settles a canvas at once before a person's edit comes after
// someone else's, so the version the other was making stays theirs.
func (rooms *canvasRooms) settleOthers(ctx context.Context, data *store.Store, file store.File, by int64) {
	if by == 0 {
		return
	}
	if record, err := data.CanvasOf(ctx, file.PK); err == nil && record.EditedBy != 0 && record.EditedBy != by {
		rooms.settle(file.ID)
	}
}

// settle reads what a canvas's document says of itself — its title, its
// words — and keeps it with its file, telling whoever it reaches when the
// title changed.
func (rooms *canvasRooms) settle(id string) {
	rooms.mu.Lock()
	if timer := rooms.settling[id]; timer != nil {
		timer.Stop()
		delete(rooms.settling, id)
	}
	rooms.mu.Unlock()
	data := rooms.web.service.Data()
	if data == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	file, err := data.FileByID(ctx, id)
	if err != nil || file.Deleted {
		return
	}
	// Who edited it is read first: an edit kept in between is then taken for
	// theirs, never theirs for the next one's (filesStanding).
	record, err := data.CanvasOf(ctx, file.PK)
	if err != nil {
		return
	}
	state, err := data.CanvasState(ctx, file.PK)
	if err != nil {
		return
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return
	}
	standing, _, err := filesStanding(ctx, data, file, canvas, record.EditedBy)
	if err != nil {
		return
	}
	title, words, renamed := canvasdoc.TitleText(canvas.Title), canvasdoc.Words(canvas.Blocks), false
	rooms.tellMentions(ctx, data, file, canvas, record.EditedBy)
	alerts, err := rooms.web.canvasCaught(ctx, data, file, record.EditedBy, record.Words, words)
	guard.Failed("canvas looked over", err)
	if err := data.Write(ctx, func(w *store.Writer) error {
		if renamed, err = w.SettleCanvas(file.PK, title, words, state, rooms.web.now()); err != nil {
			return err
		}
		if err := w.HoldInCanvas(file.PK, standing); err != nil {
			return err
		}
		return keepCaught(w, file, alerts)
	}); err != nil {
		return
	}
	if len(alerts) > 0 {
		rooms.web.fileCaught(ctx, data, file, alerts)
	}
	// Apps hear every change of it, as Slack's file_change; the screens, a
	// new title.
	var accounts []string
	if renamed {
		if accounts, err = data.FileAccounts(ctx, file.PK); err != nil {
			accounts = nil
		}
	}
	said := rooms.web.fileSaid(fileChangeEvent, id)
	said.File.Title = &title
	changed := fileEvent(said)
	rooms.web.placeFileEvent(ctx, data, file, "", nil, changed)
	rooms.web.live.Send(accounts, changed)
	if renamed {
		rooms.web.tellServers(ctx, data, id, changed)
	}
}
