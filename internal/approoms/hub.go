// Package approoms is apps' realtime rooms, the page plugins' and the app
// platform's alike: a shared Y.Doc, who is there and stateless signals on a
// ygo server of their own that keeps nothing — a room is gone once it
// empties. A screen asks its server for a ticket bound to the app, the place
// (an organization, or the server), the room and the person — or a guest —
// and joins with it; the frame has no origin, so the ticket, never a cookie,
// lets it in. A room holds at most the people the app declared, and a
// message to the server goes to the app: its worker answers the whole room,
// or the room's loop — a game's referee — reads it.
package approoms

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	ygowebsocket "github.com/reearth/ygo/provider/websocket"
	"golang.org/x/time/rate"
)

const (
	// TicketLife is how long a ticket admits a socket.
	TicketLife = 10 * time.Minute
	// LoopQueue is how many messages wait for a room's loop; past it the newest go.
	LoopQueue = 256
	// LoopBatch is the most messages a loop reads at once.
	LoopBatch = 64
	// LoopsMax is the most loops a server runs at once.
	LoopsMax = 32
)

// GuestTokenHash is how a guest's link and session tokens are kept: their
// hash, never the tokens.
func GuestTokenHash(token string) string {
	digest := sha256.Sum256([]byte("leafen-app-guest\x00" + token))
	return hex.EncodeToString(digest[:])
}

// GuestName is who a guest is, by the session they opened with a link — never
// the link's token, which everyone it was handed to shares: each guest is
// one of their own in a room, in what they keep and in what is said of them.
func GuestName(sessionToken string) string {
	return "guest:" + GuestTokenHash(sessionToken)[:16]
}

// Sender is who sent a room's message, as the server knows them: the person
// whose ticket the socket came with, or the guest.
type Sender struct {
	Person string `json:"person,omitempty"`
	Guest  string `json:"guest,omitempty"`
	Name   string `json:"name"`
}

// Message is a message a room sent the server, with its sender.
type Message struct {
	Text string
	From Sender
}

// Grant is what a ticket admits: the app, its place, the room, who; for a
// guest the link they came by and when their session ends.
type Grant struct {
	App, Space, Room string
	Sender           Sender
	GuestLink        string
	Expires          time.Time
	SessionEnds      time.Time
}

// Limits are what an app declared of its rooms: the people a room seats,
// the guests it takes, and the rooms it keeps open.
type Limits struct{ People, Guests, Rooms int }

// ErrRefused is a socket or a ticket refused, with why.
var ErrRefused = errors.New("the room refused")

// Hub is the rooms of the apps on a server.
type Hub struct {
	mu      sync.Mutex
	server  *ygowebsocket.Server
	tickets map[string]Grant
	peers   map[string]int
	guests  map[string]int
	owners  map[string]Grant
	sockets map[*socket]Grant
	loops   map[string]chan Message

	// Heard is told each message a room sends the server; a room with a loop
	// hands it to the loop instead. Began is told a room's first person
	// came, Emptied that its last left.
	Heard          func(name string, grant Grant, message Message)
	Began, Emptied func(name string, grant Grant)
}

// New makes a server's rooms, bounded as the page plugins' are.
func New() *Hub {
	server := ygowebsocket.NewServer()
	server.MaxRooms = 2000
	server.MaxPeersPerRoom = 200
	server.MaxMessageBytes = 256 << 10
	server.MessageRateLimit = rate.Limit(50)
	server.MessageRateBurst = 100
	server.MaxAwarenessClientsPerRoom = 400
	server.MaxAwarenessBytesPerRoom = 4 << 20
	server.AwarenessExpiry = 30 * time.Second
	// Where a socket may come from is asked by whoever serves it.
	server.AllowedOrigins = []string{"*"}
	hub := &Hub{server: server, tickets: map[string]Grant{}, peers: map[string]int{}, guests: map[string]int{}, owners: map[string]Grant{},
		sockets: map[*socket]Grant{}, loops: map[string]chan Message{}}
	server.Authorize = func(request *http.Request) (ygowebsocket.ConnectionConfig, bool) {
		sender, ok := request.Context().Value(senderKey{}).(Sender)
		return ygowebsocket.ConnectionConfig{Identity: sender}, ok
	}
	server.OnStateless = func(info ygowebsocket.StatelessInfo) {
		if info.IsBroadcast {
			return
		}
		hub.mu.Lock()
		grant, owned := hub.owners[info.Room]
		loop := hub.loops[info.Room]
		hub.mu.Unlock()
		sender, _ := info.Identity.(Sender)
		message := Message{Text: info.Payload, From: sender}
		switch {
		case !owned:
		case loop != nil:
			select {
			case loop <- message:
			default:
				// A loop that falls this far behind loses the newest messages.
			}
		case hub.Heard != nil:
			go hub.Heard(info.Room, grant, message)
		}
	}
	return hub
}

type senderKey struct{}

// Name is a room's name on the server: the app, a digest of its place and
// the app's own name for it.
func Name(app, space, room string) string {
	digest := sha256.Sum256([]byte(space))
	return "app." + app + "." + hex.EncodeToString(digest[:8]) + "." + room
}

// Issue gives a ticket for a grant, ending with the guest's session if sooner.
func (hub *Hub) Issue(grant Grant, now time.Time) (string, time.Time) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	for key, kept := range hub.tickets {
		if !kept.Expires.After(now) {
			delete(hub.tickets, key)
		}
	}
	data := make([]byte, 30)
	_, _ = rand.Read(data)
	ticket := "lrt_" + base64.RawURLEncoding.EncodeToString(data)
	grant.Expires = now.Add(TicketLife)
	if grant.GuestLink != "" && grant.SessionEnds.Before(grant.Expires) {
		grant.Expires = grant.SessionEnds
	}
	hub.tickets[ticket] = grant
	return ticket, grant.Expires
}

// Refusal says why one more person can't join a room now, "" when they can.
func (hub *Hub) Refusal(name, app string, limits Limits, guest bool) string {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return hub.refusalLocked(name, app, limits, guest)
}

func (hub *Hub) refusalLocked(name, app string, limits Limits, guest bool) string {
	if hub.peers[name] >= limits.People {
		return fmt.Sprintf("The room is full: it seats %d.", limits.People)
	}
	if guest && hub.guests[name] >= limits.Guests {
		return fmt.Sprintf("The room takes no more guests: it takes %d.", limits.Guests)
	}
	if hub.peers[name] == 0 {
		open := 0
		for _, owner := range hub.owners {
			if owner.App == app {
				open++
			}
		}
		if open >= limits.Rooms {
			return "The app has as many rooms open as it may."
		}
	}
	return ""
}

// Serve admits a socket by the ticket in its address into the room it names,
// within what admit says the app takes — refusing it with admit's error.
func (hub *Hub) Serve(response http.ResponseWriter, request *http.Request, room string, admit func(Grant) (Limits, error)) error {
	hub.mu.Lock()
	grant, ok := hub.tickets[request.URL.Query().Get("ticket")]
	hub.mu.Unlock()
	if !ok || !grant.Expires.After(time.Now()) {
		return fmt.Errorf("%w: the room ticket isn't valid", ErrRefused)
	}
	name := Name(grant.App, grant.Space, grant.Room)
	if room != name {
		return fmt.Errorf("%w: the ticket is for another room", ErrRefused)
	}
	limits, err := admit(grant)
	if err != nil {
		return err
	}
	guest := grant.GuestLink != ""
	hub.mu.Lock()
	if reason := hub.refusalLocked(name, grant.App, limits, guest); reason != "" {
		hub.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrRefused, reason)
	}
	hub.peers[name]++
	first := hub.peers[name] == 1
	held := &socket{ResponseWriter: response}
	hub.sockets[held] = grant
	if guest {
		hub.guests[name]++
	}
	hub.owners[name] = grant
	hub.mu.Unlock()
	if first && hub.Began != nil {
		hub.Began(name, grant)
	}
	if guest {
		ends := time.AfterFunc(time.Until(grant.SessionEnds), held.close)
		defer ends.Stop()
	}
	defer func() {
		hub.mu.Lock()
		hub.peers[name]--
		delete(hub.sockets, held)
		if guest {
			if hub.guests[name]--; hub.guests[name] <= 0 {
				delete(hub.guests, name)
			}
		}
		empty := hub.peers[name] <= 0
		if empty {
			delete(hub.peers, name)
			delete(hub.owners, name)
		}
		hub.mu.Unlock()
		if empty && hub.Emptied != nil {
			hub.Emptied(name, grant)
		}
	}()
	request.SetPathValue("room", name)
	hub.server.ServeHTTP(held, request.WithContext(contextWith(request, grant.Sender)))
	return nil
}

// Close cuts the sockets a test says: every one of an app's, or a guest link's.
func (hub *Hub) Close(cut func(Grant) bool) {
	hub.mu.Lock()
	sockets := []*socket{}
	for held, grant := range hub.sockets {
		if cut(grant) {
			sockets = append(sockets, held)
		}
	}
	hub.mu.Unlock()
	for _, held := range sockets {
		held.close()
	}
}

// Broadcast sends a stateless message to everyone in a room.
func (hub *Hub) Broadcast(name, text string) error {
	return hub.server.BroadcastStateless(name, text)
}

// Peers is how many are in a room now.
func (hub *Hub) Peers(name string) int {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return hub.peers[name]
}

// OpenLoop gives a room a loop's queue of the messages sent to the server;
// false when the server runs as many loops as it may, or the room has one.
func (hub *Hub) OpenLoop(name string) (chan Message, bool) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if _, open := hub.loops[name]; open || len(hub.loops) >= LoopsMax {
		return nil, false
	}
	queue := make(chan Message, LoopQueue)
	hub.loops[name] = queue
	return queue, true
}

// CloseLoop ends a room's loop: messages go to Heard again.
func (hub *Hub) CloseLoop(name string) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	delete(hub.loops, name)
}

// socket keeps the connection a socket took over so it can be cut on its own.
type socket struct {
	http.ResponseWriter
	mu   sync.Mutex
	conn net.Conn
	cut  bool
}

func (held *socket) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffer, err := http.NewResponseController(held.ResponseWriter).Hijack()
	if err != nil {
		return conn, buffer, err
	}
	held.mu.Lock()
	defer held.mu.Unlock()
	held.conn = conn
	if held.cut {
		_ = conn.Close()
	}
	return conn, buffer, nil
}

func (held *socket) close() {
	held.mu.Lock()
	defer held.mu.Unlock()
	held.cut = true
	if held.conn != nil {
		_ = held.conn.Close()
	}
}

func contextWith(request *http.Request, sender Sender) context.Context {
	return context.WithValue(request.Context(), senderKey{}, sender)
}
