package messenger

import "testing"

// Any of a group direct message's people names it, and everyone in it sees
// the name; it says so in the conversation, a blank name takes it away (saying
// that too), and someone outside may not name it.
func TestGroupNames(t *testing.T) {
	routes := server(t)
	const admin, member, third, outsider = "admin00000000001", "member0000000002", "third00000000003", "outside000000004"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ids := map[string]string{}
	for _, who := range []string{admin, member, third, outsider} {
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
		ok(t, call(t, routes, who, "team.info", nil), "team.info")
	}
	asked := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": ids[member] + "," + ids[third], "prevent_creation": "true"}), "conversations.open")
	if _, made := asked["channel"]; made || asked["no_op"] != true {
		t.Fatalf("asking whether it is there made it: %v", asked)
	}
	group := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": ids[member] + "," + ids[third]}), "conversations.open")
	id := group["channel"].(map[string]any)["id"].(string)
	if _, named := group["channel"].(map[string]any)["name"]; named {
		t.Fatalf("a new group has a name: %v", group)
	}
	ok(t, call(t, routes, member, "conversations.rename", map[string]string{"channel": id, "name": "  launch crew "}), "conversations.rename")
	info := ok(t, call(t, routes, third, "conversations.info", map[string]string{"channel": id}), "info")["channel"].(map[string]any)
	if info["name"] != "launch crew" || info["is_mpim"] != true {
		t.Fatalf("its people see %v", info)
	}
	if got := call(t, routes, outsider, "conversations.rename", map[string]string{"channel": id, "name": "mine"}); got["error"] != "channel_not_found" && got["error"] != "not_in_channel" {
		t.Fatalf("someone outside named it: %v", got)
	}
	ok(t, call(t, routes, admin, "conversations.rename", map[string]string{"channel": id, "name": ""}), "conversations.rename")
	info = ok(t, call(t, routes, member, "conversations.info", map[string]string{"channel": id}), "info")["channel"].(map[string]any)
	if _, named := info["name"]; named {
		t.Fatalf("the name stayed: %v", info)
	}
	ok(t, call(t, routes, third, "conversations.setTopic", map[string]string{"channel": id, "topic": "Launch week"}), "setTopic")
	topic := ok(t, call(t, routes, member, "conversations.info", map[string]string{"channel": id}), "info")["channel"].(map[string]any)["topic"].(map[string]any)
	if topic["value"] != "Launch week" {
		t.Fatalf("the group's topic: %v", topic)
	}
	if got := call(t, routes, member, "conversations.setPurpose", map[string]string{"channel": id, "purpose": "x"}); got["error"] != "method_not_supported_for_channel_type" {
		t.Fatalf("a group's description: %v", got)
	}
	history := ok(t, call(t, routes, third, "conversations.history", map[string]string{"channel": id}), "history")["messages"].([]any)
	said := []string{}
	for _, raw := range history {
		if message := raw.(map[string]any); message["subtype"] == "mpim_name" {
			said = append([]string{message["text"].(string)}, said...)
		}
	}
	if len(said) != 2 || said[0] != "changed the name of this conversation to “launch crew”." || said[1] != "took away the name of this conversation, “launch crew”." {
		t.Fatalf("the conversation says %q", said)
	}
}
