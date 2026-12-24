package approoms

import "errors"

// SocketsPerPerson is how many room sockets one person, or one guest's
// session, holds at once across every app's rooms on the server, as many as
// their live page connections: each room open on a screen holds one, so
// several devices with many open stay well inside it, while one person
// can't hold the server's connections and what serves each without end —
// a room seats many and an app keeps many rooms, but neither counted who
// held them. Over it a new one is refused, to try again a little later,
// and those open go on.
const SocketsPerPerson = 100

// ErrTooMany is a socket refused because its person holds as many as they may.
var ErrTooMany = errors.New("you hold as many room connections as you may: try again once one closes")

// heldLocked counts a socket against whose it is, the hub held; false,
// counting nothing, while they hold as many as they may (socketsMost).
func (hub *Hub) heldLocked(key string, most int) bool {
	if key == "" {
		return true
	}
	if hub.held[key] >= most {
		return false
	}
	hub.held[key]++
	return true
}

// leftLocked lets go of a socket heldLocked counted, the hub held.
func (hub *Hub) leftLocked(key string) {
	if key == "" {
		return
	}
	if hub.held[key]--; hub.held[key] <= 0 {
		delete(hub.held, key)
	}
}
