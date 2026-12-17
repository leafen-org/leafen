package delivery

import "context"

// Relay carries pushes to phones by person, for a relay that knows people
// rather than the addresses their phones subscribe with. None is handed to
// the server: the official apps' push relay takes subscriptions as a browser
// push service does (push_relay.go). One handed in here (Config.Relay) would
// reach phones with every outbox's pushes and nothing more of a service's: a
// push goes to a person's phones as to their browsers, counts as sent when
// the relay took it, and is tried again when the relay failed it.
type Relay interface {
	// Reaches says whether the person has a phone the relay reaches.
	Reaches(ctx context.Context, userID string) (bool, error)
	// Push hands the relay a push for the person's phones, true when it took
	// it.
	Push(ctx context.Context, userID string, push Push) (bool, error)
}
