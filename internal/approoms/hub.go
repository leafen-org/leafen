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
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	ygowebsocket "github.com/reearth/ygo/provider/websocket"
	"golang.org/x/time/rate"

	"leafen.org/leafen/internal/tryapps"
)

const (
	// TicketLife is how long a ticket admits a socket.
	TicketLife = 10 * time.Minute
	// LoopQueue is how many messages wait for a room's loop; past it the newest go.
	LoopQueue = 256
	// LoopBatch is the most messages a loop reads at once.
	LoopBatch = 64
	// LoopsMax is the most loops a server runs at once, on one with the
	// memory for them; one that plans for less runs fewer (SetLoops).
	LoopsMax = 32
	// SocketBytesPerSecond and SocketByteBurst bound what one socket sends,
	// beside its count of messages, as a page's editing is bounded: past it
	// the socket is closed, to come back.
	SocketBytesPerSecond = 8 << 20
	SocketByteBurst      = 64 << 20
	// WaitingBytes is the most a room keeps waiting for a screen that reads
	// slower than the room sends, sixteen of the largest messages; past it
	// the screen is cut off, to come back for the room as it is.
	WaitingBytes = 4 << 20
	// WaitingBytesPerPerson is the most kept waiting for one person's or
	// guest's screens together, however many rooms they open.
	WaitingBytesPerPerson = 2 * WaitingBytes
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
// guest the link they came by, "" for one who came by the app's address, and
// when their session ends.
type Grant struct {
	App, Space, Room string
	Sender           Sender
	GuestLink        string
	// Site is the website on whose page a guest has the app open, "" for any
	// other: they are there while it may hold the app.
	Site        string
	Expires     time.Time
	SessionEnds time.Time
	// Open says a guest is let in because the app is open to anyone with its
	// address, rather than by the room's own link: the room they open counts
	// among the guests' (guest_rooms.go), against each of Counted.
	Open    bool
	Counted []Counted
	// Strange says a guest came by no one's invitation but the app's: by its
	// address, or by a link of its own (Strangers).
	Strange bool
	// Again is the ticket the same screen came in by before its connection
	// dropped: it takes its place in the room back (standing.go).
	Again string
	// Reads says a pass let them only read (passed.go), Kept that the room's
	// document is kept, and Life which one it is: a document made anew since
	// is another, which this grant doesn't admit to.
	Reads, Kept bool
	Life        string
}

// Guest says the grant is a guest's, a person with no account.
func (grant Grant) Guest() bool { return grant.Sender.Guest != "" }

// ByAddress says the grant is a guest's who is there by the app's address:
// who came by it, or by an invite link to another room.
func (grant Grant) ByAddress() bool { return grant.Guest() && (grant.Open || grant.GuestLink == "") }

// whose is whose the grant is, for what counts by person (WaitingKey).
func (grant Grant) whose() string { return WaitingKey(grant.Sender.Person, grant.Sender.Guest) }

// Limits are what an app declared of its rooms: the people a room seats,
// the guests it takes, the rooms it keeps open, and whether each has a loop.
type Limits struct {
	People, Guests, Rooms int
	Loop                  bool
}

// ErrRefused is a socket or a ticket refused, with why, and ErrOver one that
// comes back to a room that closed meanwhile.
var (
	ErrRefused = errors.New("the room refused")
	ErrOver    = fmt.Errorf("%w: the room closed", ErrRefused)
)

// Hub is the rooms of the apps on a server.
type Hub struct {
	mu     sync.Mutex
	server *ygowebsocket.Server
	// passed is the server of the rooms only a pass opens (passed.go), and
	// Keeper keeps the documents of those that are kept.
	passed *ygowebsocket.Server
	Keeper Keeper
	// Stopped, when set, says the server takes no changes of its own now: no
	// document of theirs is written in then, by a delete neither.
	Stopped func() bool
	tickets *Tickets[Grant]
	peers   map[string]int
	guests  map[string]int
	owners  map[string]Grant
	// visits are the apps' workers at rooms' documents (document.go).
	visits  map[string]*visit
	sockets map[*socket]Grant
	// stands is what each room that stands is besides who is in it, and
	// restored what the rooms that stood as the server stopped were, for
	// those who come back to them until restoring ends (standing.go).
	stands    map[string]*standing
	restored  map[string]Stands
	restoring time.Time
	// held are how many sockets each person or guest's session holds, by
	// WaitingKey (admit.go).
	held  map[string]int
	loops map[string]chan Message
	// loopsMost is how many loops the server runs at once.
	loopsMost int
	// guestsView is how the rooms' guests are shown who is there (shown.go).
	guestsView *ygowebsocket.AwarenessView
	// Seen is when each guest was last in their room, or asked for something.
	Seen *GuestsSeen

	// Heard is told each message a room sends the server, as it is read off
	// the sender's socket: it returns at once, the message put in its app's
	// line (Inbox). A room with a loop hands it to the loop instead. Began is
	// told a room's first person came, Emptied that it closed: its last left,
	// and no one's place is kept. Changed is told a room opened, closed or is
	// listed otherwise, by its name (Standing).
	Heard          func(name string, grant Grant, message Message)
	Began, Emptied func(name string, grant Grant)
	Changed        func(name string)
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
	server.PeerWriteQueueBytes = WaitingBytes
	server.KeyWriteQueueBytes = WaitingBytesPerPerson
	server.AwarenessExpiry = 30 * time.Second
	// Where a socket may come from is asked by whoever serves it.
	server.AllowedOrigins = []string{"*"}
	hub := &Hub{server: server, tickets: NewTickets[Grant](), peers: map[string]int{}, guests: map[string]int{}, owners: map[string]Grant{},
		sockets: map[*socket]Grant{}, stands: map[string]*standing{}, restored: map[string]Stands{}, held: map[string]int{}, loops: map[string]chan Message{}, loopsMost: LoopsMax, Seen: NewGuestsSeen(),
		guestsView: guestsView()}
	server.MessageByteRateLimit, server.MessageByteBurst = SocketBytesPerSecond, SocketByteBurst
	server.Authorize = func(request *http.Request) (ygowebsocket.ConnectionConfig, bool) {
		held, ok := request.Context().Value(socketKey{}).(*socket)
		if !ok {
			return ygowebsocket.ConnectionConfig{}, false
		}
		return hub.lets(held), true
	}
	server.OnStateless = hub.stateless
	hub.passed = hub.newPassedServer()
	hub.passed.Authorize = server.Authorize
	return hub
}

// stateless hands a message a room sent the server to its loop, or to Heard.
func (hub *Hub) stateless(info ygowebsocket.StatelessInfo) {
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
		hub.Heard(info.Room, grant, message)
	}
}

type socketKey struct{}

// WaitingKey is whose screens' waiting bytes count together: a person's, or
// a guest's session.
func WaitingKey(person, guest string) string {
	switch {
	case person != "":
		return "person:" + person
	case guest != "":
		return "guest:" + guest
	}
	return ""
}

// Name is a room's name on the server: the app, a digest of its place and
// the app's own name for it.
func Name(app, space, room string) string {
	digest := sha256.Sum256([]byte(space))
	return "app." + app + "." + hex.EncodeToString(digest[:8]) + "." + room
}

// Issue gives a ticket for a grant, ending with the guest's session if sooner.
func (hub *Hub) Issue(grant Grant, now time.Time) (string, time.Time) {
	data := make([]byte, 30)
	_, _ = rand.Read(data)
	ticket := "lrt_" + base64.RawURLEncoding.EncodeToString(data)
	grant.Expires = now.Add(TicketLife)
	if grant.Guest() && grant.SessionEnds.Before(grant.Expires) {
		grant.Expires = grant.SessionEnds
	}
	holder, most := grant.App+"\x00"+grant.Sender.Person, PersonTickets
	if grant.Guest() {
		holder, most = grant.App+"\x00guest:"+grant.Sender.Guest, GuestTickets
	}
	hub.tickets.Keep(ticket, holder, most, grant, now)
	return ticket, grant.Expires
}

// Refusal says why one more person can't join a room now, "" when they can.
func (hub *Hub) Refusal(name, app string, limits Limits, guest bool) string {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return hub.refusalLocked(name, app, limits, guest)
}

// RefusalFor is Refusal for whom a grant is, who takes a place of theirs in
// the room back where they have one.
func (hub *Hub) RefusalFor(name string, grant Grant, limits Limits) string {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if dropped, kept := hub.placeLocked(name, grant); dropped != nil || kept != nil {
		return ""
	}
	return hub.refusalLocked(name, grant.App, limits, grant.Guest())
}

func (hub *Hub) refusalLocked(name, app string, limits Limits, guest bool) string {
	people, guests := hub.takenLocked(name)
	if people >= limits.People {
		return fmt.Sprintf("The room is full: it seats %d.", limits.People)
	}
	if guest && guests >= limits.Guests {
		return fmt.Sprintf("The room takes no more guests: it takes %d.", limits.Guests)
	}
	if people == 0 {
		open := 0
		for _, owner := range hub.owners {
			if owner.App == app {
				open++
			}
		}
		if open >= limits.Rooms {
			return "The app has as many rooms open as it may."
		}
		// A room of a loop's app is opened only with its loop: one with none
		// would take what people send and answer nothing. Its first person
		// takes the loop's place as they come in (holdLoopLocked). One whose
		// loop still runs, told to stop as it emptied, takes that loop back.
		if _, own := hub.loops[name]; limits.Loop && !own && len(hub.loops) >= hub.loopsMost {
			return fmt.Sprintf("The server runs as many rooms' loops as it may (%d): try again once a room empties.", hub.loopsMost)
		}
	}
	return ""
}

// Serve admits a socket by the ticket in its address into the room it names,
// within what admit says the app takes — refusing it with admit's error.
func (hub *Hub) Serve(response http.ResponseWriter, request *http.Request, room string, admit func(Grant) (Limits, error)) error {
	ticket := request.URL.Query().Get("ticket")
	grant, ok := hub.tickets.Grant(ticket)
	if !ok || !grant.Expires.After(tryapps.Now()) {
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
	held := &socket{ResponseWriter: response, name: name, ticket: ticket, grant: grant}
	first, err := hub.enter(held, limits)
	if err != nil {
		return err
	}
	// A ticket ended while it was let in (Close).
	if _, standing := hub.tickets.Grant(ticket); !standing {
		held.close()
	}
	if first && hub.Began != nil {
		hub.Began(name, grant)
	}
	if grant.Guest() {
		defer tryapps.When(grant.SessionEnds, held.close)()
		hub.Seen.Came("guest:"+grant.Sender.Guest, tryapps.Now())
		defer func() { hub.Seen.Left("guest:"+grant.Sender.Guest, tryapps.Now()) }()
	}
	defer hub.leave(held)
	request.SetPathValue("room", name)
	hub.serverOf(name).ServeHTTP(held, request.WithContext(context.WithValue(request.Context(), socketKey{}, held)))
	return nil
}

// Close ends what the grants a test says hold — every one of an app's, or a
// guest link's: their tickets and the sockets they came in by. The tickets go
// first: one who comes in meanwhile by such a ticket is in the room before
// its sockets are read here, or finds the ticket gone once they are (Serve).
func (hub *Hub) Close(ends func(Grant) bool) {
	hub.tickets.Drop(ends)
	hub.mu.Lock()
	sockets := []*socket{}
	for held, grant := range hub.sockets {
		if ends(grant) {
			sockets = append(sockets, held)
		}
	}
	closed := hub.letGoLocked(func(seat *keptSeat) bool { return ends(seat.grant) })
	hub.mu.Unlock()
	hub.told(closed)
	for _, held := range sockets {
		held.close()
	}
}

// Grants are what the tickets held now admit, and what those in the rooms, or
// whose place there is kept, came in by.
func (hub *Hub) Grants() []Grant {
	grants := hub.tickets.Grants()
	hub.mu.Lock()
	defer hub.mu.Unlock()
	for _, stands := range hub.stands {
		for _, seat := range stands.kept {
			grants = append(grants, seat.grant)
		}
	}
	return slices.AppendSeq(grants, maps.Values(hub.sockets))
}

// Broadcast sends a stateless message to everyone in a room.
func (hub *Hub) Broadcast(name, text string) error {
	return hub.serverOf(name).BroadcastStateless(name, text)
}

// Peers is how many are in a room now.
func (hub *Hub) Peers(name string) int {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return hub.peers[name]
}
