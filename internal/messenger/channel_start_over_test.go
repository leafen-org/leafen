package messenger

import "testing"

// Adding people to a private channel by starting it over: the old one is
// renamed and archived, a new one of its name and topic takes its people and
// those added.
func TestStartOver(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	old := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "hush", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": old, "users": ids[member]}), "invite")
	ok(t, call(t, routes, admin, "conversations.setTopic", map[string]string{"channel": old, "topic": "Synthetic secrets"}), "topic")
	made := ok(t, call(t, routes, admin, "conversations.startOver", map[string]string{"channel": old, "users": ids[third]}), "start over")["channel"].(map[string]any)
	before := ok(t, call(t, routes, admin, "conversations.info", map[string]string{"channel": old}), "old")["channel"].(map[string]any)
	if before["name"] != "hush-archived" || before["is_archived"] != true {
		t.Fatalf("the old one: %v", before)
	}
	after := ok(t, call(t, routes, admin, "conversations.info", map[string]string{"channel": made["id"].(string)}), "new")["channel"].(map[string]any)
	if after["name"] != "hush" || after["is_private"] != true || after["topic"].(map[string]any)["value"] != "Synthetic secrets" {
		t.Fatalf("the new one: %v", after)
	}
	members := ok(t, call(t, routes, admin, "conversations.members", map[string]string{"channel": made["id"].(string)}), "members")["members"].([]any)
	if len(members) != 3 {
		t.Fatalf("its people: %v", members)
	}
	if got := call(t, routes, third, "conversations.history", map[string]string{"channel": old}); got["ok"] == true {
		t.Fatalf("the one added reads the old one: %v", got)
	}
}
