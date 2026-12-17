package messenger

import "testing"

// TestHuddles begins a huddle by joining it, says who is in it on its
// message, and ends it as the last one leaves.
func TestHuddles(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	if got := call(t, routes, third, "huddles.join", map[string]string{"channel": plans}); got["error"] != "not_in_channel" {
		t.Fatalf("someone outside the channel: %v", got)
	}
	begun := ok(t, call(t, routes, admin, "huddles.join", map[string]string{"channel": plans}), "begin")
	room := begun["room"].(map[string]any)["id"].(string)
	if joined := ok(t, call(t, routes, member, "huddles.join", map[string]string{"channel": plans}), "join the huddle"); joined["room"].(map[string]any)["id"] != room || joined["ticket"] == begun["ticket"] {
		t.Fatalf("the huddle joined: %v", joined)
	}
	message := func() map[string]any {
		t.Helper()
		for _, one := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}), "history")["messages"].([]any) {
			if found := one.(map[string]any); found["subtype"] == "huddle_thread" {
				return found["room"].(map[string]any)
			}
		}
		t.Fatal("no message stands for the huddle")
		return nil
	}
	if here := message()["participants"].([]any); len(here) != 2 || here[0] != ids[admin] {
		t.Fatalf("who is in it: %v", here)
	}
	if list := ok(t, call(t, routes, member, "huddles.list", nil), "list"); len(list["active"].([]any)) != 1 || len(list["past"].([]any)) != 0 {
		t.Fatalf("the huddles: %v", list)
	}
	ok(t, call(t, routes, member, "huddles.setTopic", map[string]string{"room": room, "topic": "The plan"}), "topic")
	ok(t, call(t, routes, member, "huddles.leave", map[string]string{"room": room}), "leave")
	ok(t, call(t, routes, admin, "huddles.leave", map[string]string{"room": room}), "the last leaves")
	until(t, "the huddle to end", func() bool { return message()["has_ended"] == true })
	ended := message()
	if len(ended["participants"].([]any)) != 0 || len(ended["participant_history"].([]any)) != 2 || ended["name"] != "The plan" {
		t.Fatalf("how it ended: %v", ended)
	}
	if got := call(t, routes, admin, "huddles.leave", map[string]string{"room": room}); got["error"] != "room_not_found" {
		t.Fatalf("one over: %v", got)
	}
	if again := ok(t, call(t, routes, admin, "huddles.join", map[string]string{"channel": plans}), "another"); again["room"].(map[string]any)["id"] == room {
		t.Fatal("the one over goes on")
	}
	if open, err := service.Data().OpenHuddles(t.Context()); err != nil || len(open) != 1 {
		t.Fatalf("those going on: %v %v", open, err)
	}
}
