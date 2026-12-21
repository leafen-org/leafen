package realtime

import "time"

// A screen reads its workspace first and is connected after, so what
// changed in between reached no line of its own. The hub keeps when it last
// sent each person each kind of event, and a screen's hello says how long
// ago that was: the screen, which knows how long ago it began reading,
// reads again only what those name — nothing, as a rule.

// passing are the events that change nothing a screen reads: someone
// typing, an app's words as it writes them (whole in the message once
// written), what is shown to one screen and kept nowhere.
var passing = map[string]bool{"user_typing": true, "message_stream": true, presenceChangeEvent: true, "assistant_status": true}

// keepLately keeps that each of some people was sent an event just now, the
// hub held; own are what some of them hear in its place, nil for nothing.
func (hub *Hub) keepLately(accountIDs []string, event Event, own map[string]Event) {
	now := hub.now()
	for _, id := range accountIDs {
		sent := event
		if theirs, ok := own[id]; ok {
			sent = theirs
		}
		kind, _ := sent["type"].(string)
		if kind == "" || passing[kind] {
			continue
		}
		kinds := hub.lately[id]
		if kinds == nil {
			kinds = map[string]time.Time{}
			hub.lately[id] = kinds
		}
		kinds[kind] = now
	}
}

// hello is what a connection hears first, the hub held: for a screen, how
// many milliseconds ago its person was last sent each kind of event, and
// how long the hub has been up, before which it knows of none.
func (hub *Hub) hello(conn *connection) Event {
	hello := Event{"type": "hello"}
	if conn.alwaysActive {
		return hello
	}
	now := hub.now()
	lately := map[string]int64{}
	for kind, at := range hub.lately[conn.person.UserID] {
		lately[kind] = now.Sub(at).Milliseconds()
	}
	hello["lately"], hello["up_for"] = lately, now.Sub(hub.began).Milliseconds()
	return hello
}
