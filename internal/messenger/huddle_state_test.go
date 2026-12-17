package messenger

import (
	"sync"
	"testing"

	"leafen.org/leafen/internal/messenger/realtime"
)

// A person's huddle state, as Slack's user_huddle_changed: in a huddle as
// they join it, out again as they leave.
func TestUserHuddleChanged(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin = "admin00000000001"
	plans := channelOf(t, routes, admin, "plans")
	var mu sync.Mutex
	states := []string{}
	before := service.web.live.Heard
	service.web.live.Heard = func(event realtime.Event) {
		if event["type"] == "user_huddle_changed" {
			user := event["user"].(map[string]any)
			profile := user["profile"].(map[string]any)
			mu.Lock()
			states = append(states, user["id"].(string)+" "+profile["huddle_state"].(string))
			mu.Unlock()
		}
		if before != nil {
			before(event)
		}
	}
	room := ok(t, call(t, routes, admin, "huddles.join", map[string]string{"channel": plans}), "join")["room"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "huddles.leave", map[string]string{"room": room}), "leave")
	until(t, "the state out of the huddle", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(states) == 2
	})
	if states[0] != ids[admin]+" in_a_huddle" || states[1] != ids[admin]+" default_unset" {
		t.Fatalf("huddle states told: %v", states)
	}
}
