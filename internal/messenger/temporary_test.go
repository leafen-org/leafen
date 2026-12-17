package messenger

import (
	"context"
	"strconv"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
)

// Joining for a while puts no line in the channel and marks the membership
// with its end; a time past, more than eight days on or not a time is
// refused; keeping it makes it one for good; and when the time of one not
// kept comes, its member leaves.
func TestTemporaryMembers(t *testing.T) {
	routes, service := serverWith(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ids := map[string]string{}
	for _, who := range []string{member, third} {
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
		ok(t, call(t, routes, who, "team.info", nil), "team.info")
	}
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	soon := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	for _, until := range []string{strconv.FormatInt(time.Now().Add(-time.Minute).Unix(), 10), strconv.FormatInt(time.Now().Add(9*24*time.Hour).Unix(), 10), "soon"} {
		if got := call(t, routes, member, "conversations.join", map[string]string{"channel": plans, "until": until}); got["error"] != "invalid_until" {
			t.Fatalf("until %s: %v", until, got)
		}
	}
	for _, who := range []string{member, third} {
		joined := ok(t, call(t, routes, who, "conversations.join", map[string]string{"channel": plans, "until": soon}), "join")["channel"].(map[string]any)
		if joined["is_member"] != true || strconv.FormatInt(int64(joined["temporary_until"].(float64)), 10) != soon {
			t.Fatalf("joined for a while: %v", joined)
		}
	}
	for _, raw := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}), "history")["messages"].([]any) {
		if message := raw.(map[string]any); message["subtype"] == "channel_join" && (message["user"] == ids[member] || message["user"] == ids[third]) {
			t.Fatalf("a line for joining for a while: %v", message)
		}
	}
	kept := ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "keep")["channel"].(map[string]any)
	if _, still := kept["temporary_until"]; still || kept["is_member"] != true {
		t.Fatalf("kept: %v", kept)
	}
	later := &web{service: service, live: realtime.New(), people: newPeople(service, nil), canvases: &canvasRooms{}, now: func() time.Time { return time.Now().Add(2 * time.Hour) }}
	later.leaveDue(context.Background())
	if info := ok(t, call(t, routes, third, "conversations.info", map[string]string{"channel": plans}), "info")["channel"].(map[string]any); info["is_member"] != false {
		t.Fatalf("one whose time came is still in it: %v", info)
	}
	if info := ok(t, call(t, routes, member, "conversations.info", map[string]string{"channel": plans}), "info")["channel"].(map[string]any); info["is_member"] != true {
		t.Fatalf("one who kept it left: %v", info)
	}
}
