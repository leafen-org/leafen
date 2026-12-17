package messenger

import "testing"

// A group direct message made a private channel: its people and messages
// stay, it is named, and a line says so.
func TestGroupToChannel(t *testing.T) {
	routes := server(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	thirdID := ok(t, call(t, routes, third, "auth.test", nil), "auth.test")["user_id"].(string)
	group := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": memberID + "," + thirdID}), "open")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": group, "text": "synthetic plan"}), "post")
	ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "taken"}), "create")
	if got := call(t, routes, member, "conversations.mpimToPrivate", map[string]string{"channel": group, "name": "taken"}); got["error"] != "name_taken" {
		t.Fatalf("a name taken: %v", got)
	}
	if got := call(t, routes, member, "conversations.mpimToPrivate", map[string]string{"channel": group, "name": "Bad name"}); got["error"] != "invalid_name_specials" {
		t.Fatalf("a bad name: %v", got)
	}
	ok(t, call(t, routes, member, "conversations.mpimToPrivate", map[string]string{"channel": group, "name": "plans-team"}), "to a channel")
	info := ok(t, call(t, routes, third, "conversations.info", map[string]string{"channel": group}), "info")["channel"].(map[string]any)
	if info["is_private"] != true || info["is_mpim"] == true || info["name"] != "plans-team" || info["is_member"] != true {
		t.Fatalf("the group made a channel: %v", info)
	}
	lines := ok(t, call(t, routes, third, "conversations.history", map[string]string{"channel": group}), "history")["messages"].([]any)
	if len(lines) != 2 || lines[0].(map[string]any)["subtype"] != "channel_convert_to_private" || lines[1].(map[string]any)["text"] != "synthetic plan" {
		t.Fatalf("its messages and the line: %v", lines)
	}
	if got := call(t, routes, member, "conversations.mpimToPrivate", map[string]string{"channel": group, "name": "again"}); got["error"] != "method_not_supported_for_channel_type" {
		t.Fatalf("a channel made a channel again: %v", got)
	}
}
