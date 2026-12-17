package realtime

import (
	"maps"
	"strings"
)

// told is an event as a connection gets it: its keys beginning with an
// underscore are the server's own, read by Heard alone (where it happened,
// whose it is), and never go out to the people's windows or the bots.
func told(event Event) Event {
	for key := range event {
		if strings.HasPrefix(key, "_") {
			out := maps.Clone(event)
			maps.DeleteFunc(out, func(key string, _ any) bool { return strings.HasPrefix(key, "_") })
			return out
		}
	}
	return event
}
