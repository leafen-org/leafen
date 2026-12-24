// Package realtime is the messenger's live line to the people and bots
// connected to it, the same as the Slack-compatible real-time messaging: one
// websocket per connection, opened with a short-lived ticket that rtm.connect
// hands out, which carries Slack-shaped events ("hello", "message",
// "reaction_added", "user_typing", …) as JSON objects with a "type".
//
// A browser cannot put its sign-in on a websocket's opening request, so the
// ticket stands for it: rtm.connect, called signed in, makes one for the
// caller, and the websocket's address carries it. A ticket opens one
// connection, once, within a minute.
package realtime

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"reflect"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/guard"
)

const (
	// ticketLife is how long a ticket waits to be used.
	ticketLife = time.Minute
	// queueLength is how many events wait for a slow connection before the
	// messenger closes it; the client connects again and catches up.
	queueLength = 256
	// pingEvery keeps a quiet connection open through proxies and finds a
	// dead one.
	pingEvery = 30 * time.Second
	// writeWait is how long one write may take.
	writeWait = 10 * time.Second
	// readLimit is the largest message a client may send: a presence_sub
	// naming followMost people, of IDs as long as any, fits in it.
	readLimit = 128 << 10
	// CheckEvery is how often an open connection asks again whether its
	// person may still act, as every Web API call asks.
	CheckEvery = 30 * time.Second
	// ClosedInactive is the close code of a connection whose person may no
	// longer act: their account switched off, suspended or deleted.
	ClosedInactive = 4001
)

// Event is one Slack-shaped event; its "type" names it.
type Event map[string]any

// Hub is the messenger's set of live connections on one server.
type Hub struct {
	mu          sync.Mutex
	connections map[string]map[*connection]struct{}
	// held are how many connections each person holds, opening or open,
	// by their account ID (admit.go).
	held    map[string]int
	tickets map[string]ticket
	// MayAct says whether a person may still act: asked as a connection
	// opens and again every CheckEvery while it is open, an account
	// switched off, suspended or deleted loses its connections, as its Web
	// API calls stop; nil lets everyone.
	MayAct func(ctx context.Context, accountID string) (bool, error)
	// SessionAlive says whether the sign-in a connection was opened with
	// still signs its person in: asked with MayAct, a sign-in logged out
	// (that one alone, the person's others staying), expired or ended loses
	// the connections it opened; nil lets every sign-in stay.
	SessionAlive func(ctx context.Context, person account.Identity) (bool, error)
	// Received is told what a connection sends besides a ping (a typing
	// notice, for one); nil ignores it.
	Received func(person account.Identity, event Event)
	// Heard is told each event sent to people, for whatever else hears of
	// it (the apps); it must not wait. nil for nothing.
	Heard func(event Event)
	// Shown is what some of the people an event is for hear in its place, by
	// their account IDs — nil for nothing at all —; those it doesn't name
	// hear it as it is. Asked as the event is sent, before it is queued, so
	// it may read; nil leaves every event as it is.
	Shown func(accountIDs []string, event Event) map[string]Event
	// Presence is who is active, and whom they may follow.
	Presence *Presence
	upgrader websocket.Upgrader
	now      func() time.Time
	// checkEvery is how often an open connection's person is asked about
	// again (CheckEvery, shorter in a test).
	checkEvery time.Duration
	// lately is when each person was last sent each kind of event, and began
	// when the hub was made (lately.go).
	lately map[string]map[string]time.Time
	began  time.Time
	// asked are what wakes a person's connections to ask again at once (asked.go).
	asked map[string]map[chan struct{}]struct{}
}

type ticket struct {
	person       account.Identity
	expires      time.Time
	alwaysActive bool
}

type connection struct {
	person account.Identity
	queue  chan []byte
	closed chan struct{}
	once   sync.Once
	// inactive is set before closed when the person may no longer act, so
	// the close says so.
	inactive bool
	// alwaysActive keeps the person active as long as the connection is open:
	// one of a library that doesn't say what they do (see Presence).
	alwaysActive bool
	// follows are the people whose presence the connection asked to hear of.
	follows map[string]struct{}
	// watches are the files open on the connection's screen, by their IDs.
	watches map[string]struct{}
}

// New makes a hub.
func New() *Hub {
	return &Hub{
		connections: map[string]map[*connection]struct{}{},
		held:        map[string]int{},
		tickets:     map[string]ticket{},
		upgrader:    websocket.Upgrader{ReadBufferSize: 4096, WriteBufferSize: 4096},
		now:         time.Now,
		checkEvery:  CheckEvery,
		lately:      map[string]map[string]time.Time{},
		began:       time.Now(),
		Presence:    newPresence(),
	}
}

// Ticket makes a ticket for a person to open one connection with;
// alwaysActive says the connection won't tell when they do something, so
// they count as active while it is open.
func (hub *Hub) Ticket(person account.Identity, alwaysActive bool) (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	value := base64.RawURLEncoding.EncodeToString(random)
	hub.mu.Lock()
	defer hub.mu.Unlock()
	now := hub.now()
	for key, old := range hub.tickets {
		if now.After(old.expires) {
			delete(hub.tickets, key)
		}
	}
	hub.tickets[value] = ticket{person: person, expires: now.Add(ticketLife), alwaysActive: alwaysActive}
	return value, nil
}

// take uses a ticket up, answering it.
func (hub *Hub) take(value string) (ticket, bool) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	found, ok := hub.tickets[value]
	delete(hub.tickets, value)
	if !ok || hub.now().After(found.expires) {
		return ticket{}, false
	}
	return found, true
}

// Send queues an event for every connection of each of the people named by
// their account IDs. A connection that cannot keep up is closed.
func (hub *Hub) Send(accountIDs []string, event Event) {
	if hub.Heard != nil {
		hub.Heard(event)
	}
	own := hub.shown(accountIDs, event)
	hub.mu.Lock()
	defer hub.mu.Unlock()
	hub.keepLately(accountIDs, event, own)
	hub.sendEach(accountIDs, event, own, func(*connection) bool { return true })
}

// shown is what those of some accounts who hear another of an event hear
// (Shown), by account.
func (hub *Hub) shown(accountIDs []string, event Event) map[string]Event {
	if hub.Shown == nil || len(accountIDs) == 0 {
		return nil
	}
	return hub.Shown(accountIDs, event)
}

// sendEach queues an event on those of some people's connections that take it,
// and in its place, for those who hear another of it (own), that one — nothing
// for nil —, each written once however many hear it; the hub held.
func (hub *Hub) sendEach(accountIDs []string, event Event, own map[string]Event, takes func(*connection) bool) {
	to, others := []*connection{}, map[uintptr]*heardApart{}
	for _, id := range accountIDs {
		theirs, apart := own[id]
		if apart && theirs == nil {
			continue
		}
		for conn := range hub.connections[id] {
			if !takes(conn) {
				continue
			}
			if !apart {
				to = append(to, conn)
				continue
			}
			same := reflect.ValueOf(theirs).Pointer()
			if others[same] == nil {
				others[same] = &heardApart{event: theirs}
			}
			others[same].to = append(others[same].to, conn)
		}
	}
	sendTo(to, event)
	for _, one := range others {
		sendTo(one.to, one.event)
	}
}

// heardApart is what some connections hear in an event's place.
type heardApart struct {
	event Event
	to    []*connection
}

// sendTo queues an event for some connections, the hub held, so every one
// of them hears events in the same order — without the server's own keys.
func sendTo(to []*connection, event Event) {
	if len(to) == 0 {
		return
	}
	data, err := json.Marshal(told(event))
	if err != nil {
		return
	}
	for _, conn := range to {
		select {
		case conn.queue <- data:
		default:
			conn.close()
		}
	}
}

// Drop closes every connection of a person at once, as their account goes
// — the next check would close them too.
func (hub *Hub) Drop(accountID string) {
	hub.mu.Lock()
	var gone []*connection
	for conn := range hub.connections[accountID] {
		gone = append(gone, conn)
	}
	hub.mu.Unlock()
	for _, conn := range gone {
		conn.endInactive()
	}
}

// MayStay asks whether a person whose connection is open may go on with it —
// they may act and their sign-in still signs them in; an answer that doesn't
// come is a no, as it is when a connection opens. Another kind of connection
// of the messenger's (a canvas's) asks the same.
func (hub *Hub) MayStay(person account.Identity) bool {
	if hub.MayAct == nil && hub.SessionAlive == nil {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), writeWait)
	defer cancel()
	if hub.MayAct != nil {
		mayAct, err := hub.MayAct(ctx, person.UserID)
		if err != nil || !mayAct {
			return false
		}
	}
	return hub.signedIn(ctx, person)
}

// signedIn says whether a person's sign-in still signs them in; an answer
// that doesn't come is a no.
func (hub *Hub) signedIn(ctx context.Context, person account.Identity) bool {
	if hub.SessionAlive == nil {
		return true
	}
	alive, err := hub.SessionAlive(ctx, person)
	return err == nil && alive
}

// Connected says whether a person has a live connection now.
func (hub *Hub) Connected(accountID string) bool {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return len(hub.connections[accountID]) > 0
}

// ServeHTTP opens a connection for the ticket in the request's "ticket".
// Browsers may open one only from the server's own pages (the upgrader's
// origin check); bots send no Origin and pass.
func (hub *Hub) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	used, ok := hub.take(request.URL.Query().Get("ticket"))
	if !ok {
		http.Error(response, "invalid_auth", http.StatusUnauthorized)
		return
	}
	person := used.person
	if hub.MayAct != nil {
		mayAct, err := hub.MayAct(request.Context(), person.UserID)
		if err != nil || !mayAct {
			http.Error(response, "account_inactive", http.StatusForbidden)
			return
		}
	}
	if !hub.signedIn(request.Context(), person) {
		http.Error(response, "invalid_auth", http.StatusUnauthorized)
		return
	}
	leave := hub.admit(response, person.UserID)
	if leave == nil {
		return
	}
	defer leave()
	socket, err := hub.upgrader.Upgrade(response, request, nil)
	if err != nil {
		return
	}
	conn := &connection{person: person, queue: make(chan []byte, queueLength), closed: make(chan struct{}), alwaysActive: used.alwaysActive}
	hub.mu.Lock()
	if hub.connections[person.UserID] == nil {
		hub.connections[person.UserID] = map[*connection]struct{}{}
	}
	hub.connections[person.UserID][conn] = struct{}{}
	// Said as the connection begins to hear, so nothing falls between the two.
	hello, _ := json.Marshal(hub.hello(conn))
	conn.queue <- hello
	hub.mu.Unlock()
	defer func() {
		hub.mu.Lock()
		delete(hub.connections[person.UserID], conn)
		if len(hub.connections[person.UserID]) == 0 {
			delete(hub.connections, person.UserID)
		}
		hub.mu.Unlock()
		hub.leaveOne(person.UserID)
		conn.close()
		_ = socket.Close()
	}()

	hub.arrive(person, conn)
	guard.Go("live connection written", func() { hub.write(socket, conn) })
	hub.read(socket, conn)
}

// read handles what the client sends until it goes: a ping gets its pong, a
// tickle says its person did something, presence_sub and presence_query name
// whose presence it asks about, file_sub the files its screen has open;
// anything else goes to Received.
func (hub *Hub) read(socket *websocket.Conn, conn *connection) {
	socket.SetReadLimit(readLimit)
	_ = socket.SetReadDeadline(time.Now().Add(2 * pingEvery))
	socket.SetPongHandler(func(string) error {
		return socket.SetReadDeadline(time.Now().Add(2 * pingEvery))
	})
	for {
		_, data, err := socket.ReadMessage()
		if err != nil {
			return
		}
		_ = socket.SetReadDeadline(time.Now().Add(2 * pingEvery))
		event := Event{}
		if json.Unmarshal(data, &event) != nil {
			continue
		}
		switch event["type"] {
		case "ping":
			pong := Event{"type": "pong"}
			if id, ok := event["id"]; ok {
				pong["reply_to"] = id
			}
			conn.put(pong)
			continue
		case "tickle":
			hub.tickle(conn.person.UserID)
			continue
		case "presence_sub", "presence_query":
			hub.follow(conn, namedIDs(event), event["type"] == "presence_sub")
			continue
		case "file_sub":
			hub.watch(conn, namedIDs(event))
			continue
		}
		if hub.Received != nil {
			hub.Received(conn.person, event)
		}
	}
}

// namedIDs are the IDs a client's event names.
func namedIDs(event Event) []string {
	named, _ := event["ids"].([]any)
	ids := make([]string, 0, len(named))
	for _, one := range named {
		if id, ok := one.(string); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// write sends a connection's queued events and keeps it alive.
func (hub *Hub) write(socket *websocket.Conn, conn *connection) {
	ticker := time.NewTicker(pingEvery)
	defer ticker.Stop()
	check := time.NewTicker(hub.checkEvery)
	defer check.Stop()
	asked, leave := hub.Asked(conn.person.UserID)
	defer leave()
	stay := func() {
		if !hub.MayStay(conn.person) {
			conn.endInactive()
		}
	}
	for {
		select {
		case <-conn.closed:
			code, reason := websocket.CloseGoingAway, ""
			if conn.isInactive() {
				code, reason = ClosedInactive, "account_inactive"
			}
			_ = socket.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(writeWait))
			_ = socket.Close()
			return
		case <-check.C:
			stay()
		case <-asked:
			stay()
		case data := <-conn.queue:
			_ = socket.SetWriteDeadline(time.Now().Add(writeWait))
			if socket.WriteMessage(websocket.TextMessage, data) != nil {
				conn.close()
				return
			}
		case <-ticker.C:
			if socket.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait)) != nil {
				conn.close()
				return
			}
		}
	}
}

// put queues an event for the connection, dropping it if its queue is full.
func (conn *connection) put(event Event) {
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	select {
	case conn.queue <- data:
	default:
	}
}

func (conn *connection) close() {
	conn.once.Do(func() { close(conn.closed) })
}

// endInactive closes a connection whose person may no longer act, its close
// saying why.
func (conn *connection) endInactive() {
	conn.once.Do(func() {
		conn.inactive = true
		close(conn.closed)
	})
}

// isInactive is read after closed, which the write that set it comes before.
func (conn *connection) isInactive() bool {
	return conn.inactive
}
