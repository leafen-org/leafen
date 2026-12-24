package realtime

import (
	"context"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/slackapi"
)

const (
	// idleAfter is how long after a person last did something on any of
	// their connections they count as away, ten minutes.
	idleAfter = 10 * time.Minute
	// leaveGrace keeps a person active a moment after their last connection
	// closes, so loading a page again doesn't show them away in between.
	leaveGrace = 8 * time.Second
)

// Standing is how a person stands now, as Slack's users.getPresence says
// it: active or not, and why not.
type Standing struct {
	Active       bool
	Online       bool
	ManualAway   bool
	AutoAway     bool
	Connections  int
	LastActivity time.Time
}

// tracked is what the hub keeps of a person who is connected now or was a
// moment ago.
type tracked struct {
	lastActive time.Time
	left       time.Time
	manualAway bool
	// told is what those who follow the person were last told.
	told bool
}

// Presence is who is active: a person is while they have done something on
// one of their connections lately (a "tickle", or a connection that says it
// is always active, as a bot's library's is) and haven't said they are
// away. A connection follows the people it names (presence_sub) and hears
// their presence_change; what a client of the real-time API sends and hears.
type Presence struct {
	mu     sync.Mutex
	people map[string]*tracked
	// Name is how events name a person (their Slack-shaped user ID), given
	// their account's ID.
	Name func(accountID string) string
	// MaySee keeps of the people a person asks to follow those they may see;
	// nil lets them see everyone.
	MaySee func(ctx context.Context, person account.Identity, users []string) []string
	// ManualAway says whether a person set themselves away, read as they
	// connect.
	ManualAway func(ctx context.Context, accountID string) bool
	idleAfter  time.Duration
	leaveGrace time.Duration
}

func newPresence() *Presence {
	return &Presence{people: map[string]*tracked{}, Name: func(id string) string { return id }, idleAfter: idleAfter, leaveGrace: leaveGrace}
}

// arrive starts (or goes on) keeping a person as one of their connections
// opens.
func (hub *Hub) arrive(person account.Identity, conn *connection) {
	manual := hub.Presence.ManualAway != nil && hub.Presence.ManualAway(context.Background(), person.UserID)
	presence := hub.Presence
	presence.mu.Lock()
	one := presence.people[person.UserID]
	if one == nil {
		one = &tracked{}
		presence.people[person.UserID] = one
	}
	one.manualAway = manual
	if conn.alwaysActive {
		one.lastActive = hub.now()
	}
	presence.mu.Unlock()
	hub.settle(person.UserID)
}

// leaveOne notes that one of a person's connections closed.
func (hub *Hub) leaveOne(accountID string) {
	presence := hub.Presence
	presence.mu.Lock()
	if one := presence.people[accountID]; one != nil {
		one.left = hub.now()
	}
	presence.mu.Unlock()
}

// tickle notes that a person did something just now.
func (hub *Hub) tickle(accountID string) {
	presence := hub.Presence
	presence.mu.Lock()
	if one := presence.people[accountID]; one != nil {
		one.lastActive = hub.now()
	}
	presence.mu.Unlock()
	hub.settle(accountID)
}

// SetManualAway puts a person away by their own word, or back to following
// what they do, and tells their own windows.
func (hub *Hub) SetManualAway(accountID string, away bool) {
	presence := hub.Presence
	presence.mu.Lock()
	if one := presence.people[accountID]; one != nil {
		one.manualAway = away
		if !away {
			one.lastActive = hub.now()
		}
	}
	presence.mu.Unlock()
	said := "active"
	if away {
		said = "away"
	}
	hub.Send([]string{accountID}, Event(slackapi.Fields(manualPresenceChangeWire{Type: manualPresenceChangeEvent, Presence: said})))
	hub.settle(accountID)
}

// Standing is how a person stands now.
func (hub *Hub) Standing(accountID string) Standing {
	connections, always := hub.connected(accountID)
	presence := hub.Presence
	presence.mu.Lock()
	defer presence.mu.Unlock()
	one := presence.people[accountID]
	if one == nil {
		return Standing{}
	}
	return presence.standing(one, connections, always, hub.now())
}

func (presence *Presence) standing(one *tracked, connections int, always bool, now time.Time) Standing {
	online := connections > 0 || now.Sub(one.left) < presence.leaveGrace
	busy := always || now.Sub(one.lastActive) < presence.idleAfter
	return Standing{Active: online && busy && !one.manualAway, Online: online, ManualAway: one.manualAway, AutoAway: online && !busy,
		Connections: connections, LastActivity: one.lastActive}
}

// connected is how many connections a person has and whether one of them is
// always active.
func (hub *Hub) connected(accountID string) (int, bool) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	always := false
	for conn := range hub.connections[accountID] {
		always = always || conn.alwaysActive
	}
	return len(hub.connections[accountID]), always
}

// settle tells those who follow a person when they became active or away.
func (hub *Hub) settle(accountID string) {
	connections, always := hub.connected(accountID)
	presence := hub.Presence
	presence.mu.Lock()
	one := presence.people[accountID]
	if one == nil {
		presence.mu.Unlock()
		return
	}
	active := presence.standing(one, connections, always, hub.now()).Active
	changed := active != one.told
	one.told = active
	if connections == 0 && !active {
		delete(presence.people, accountID)
	}
	name := presence.Name(accountID)
	presence.mu.Unlock()
	if changed {
		hub.sendFollowers(name, presenceChange(active, []string{name}))
	}
}

// Settle works everyone's presence out again: those who did nothing for a
// while, or whose last connection closed, become away. The messenger calls
// it every few seconds.
func (hub *Hub) Settle() {
	hub.Presence.mu.Lock()
	people := make([]string, 0, len(hub.Presence.people))
	for id := range hub.Presence.people {
		people = append(people, id)
	}
	hub.Presence.mu.Unlock()
	for _, id := range people {
		hub.settle(id)
	}
}

// presenceChange is the Events API's event: "user" for one, "users" for more.
func presenceChange(active bool, users []string) Event {
	event := presenceChangeWire{Type: presenceChangeEvent, Presence: "away"}
	if active {
		event.Presence = "active"
	}
	if len(users) == 1 {
		event.User = users[0]
	} else {
		event.Users = users
	}
	return Event(slackapi.Fields(event))
}

// follow makes a connection follow the people it named, instead of those it
// did before, and tells it how they stand (as presence_query does of people
// it needn't follow).
func (hub *Hub) follow(conn *connection, users []string, keep bool) {
	if len(users) > followMost {
		users = users[:followMost]
	}
	if hub.Presence.MaySee != nil {
		ctx, cancel := context.WithTimeout(context.Background(), writeWait)
		users = hub.Presence.MaySee(ctx, conn.person, users)
		cancel()
	}
	if keep {
		follows := make(map[string]struct{}, len(users))
		for _, user := range users {
			follows[user] = struct{}{}
		}
		hub.mu.Lock()
		conn.follows = follows
		hub.mu.Unlock()
	}
	active := map[string]bool{}
	hub.Presence.mu.Lock()
	for id, one := range hub.Presence.people {
		active[hub.Presence.Name(id)] = one.told
	}
	hub.Presence.mu.Unlock()
	var here, away []string
	for _, user := range users {
		if active[user] {
			here = append(here, user)
		} else {
			away = append(away, user)
		}
	}
	if len(here) > 0 {
		conn.put(presenceChange(true, here))
	}
	if len(away) > 0 {
		conn.put(presenceChange(false, away))
	}
}

// followMost is the most people one connection follows.
const followMost = 5000

// sendFollowers queues an event for the connections that follow a person.
func (hub *Hub) sendFollowers(user string, event Event) {
	hub.mu.Lock()
	var to []*connection
	for _, all := range hub.connections {
		for conn := range all {
			if _, follows := conn.follows[user]; follows {
				to = append(to, conn)
			}
		}
	}
	hub.mu.Unlock()
	for _, conn := range to {
		conn.put(event)
	}
}
