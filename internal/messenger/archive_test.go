package messenger

import "testing"

// A channel archived says so in it, takes no more messages and lists as
// archived; it can't be archived twice, nor the general channel, nor by
// someone not in it; brought back, it takes messages again.
func TestArchiveAndUnarchive(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	var general string
	for _, raw := range ok(t, call(t, routes, admin, "conversations.list", nil), "list")["channels"].([]any) {
		if channel := raw.(map[string]any); channel["is_general"] == true {
			general = channel["id"].(string)
		}
	}
	if got := call(t, routes, member, "conversations.archive", map[string]string{"channel": plans}); got["error"] != "not_in_channel" {
		t.Fatalf("archiving a channel one isn't in: %v", got)
	}
	if got := call(t, routes, admin, "conversations.archive", map[string]string{"channel": general}); got["error"] != "cant_archive_general" {
		t.Fatalf("archiving the general channel: %v", got)
	}
	if got := call(t, routes, admin, "conversations.unarchive", map[string]string{"channel": plans}); got["error"] != "not_archived" {
		t.Fatalf("bringing back a channel not archived: %v", got)
	}
	ok(t, call(t, routes, admin, "conversations.archive", map[string]string{"channel": plans}), "conversations.archive")
	if got := call(t, routes, admin, "conversations.archive", map[string]string{"channel": plans}); got["error"] != "already_archived" {
		t.Fatalf("archiving twice: %v", got)
	}
	if got := call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "hi"}); got["error"] != "is_archived" {
		t.Fatalf("posting in an archived channel: %v", got)
	}
	info := ok(t, call(t, routes, admin, "conversations.info", map[string]string{"channel": plans}), "info")["channel"].(map[string]any)
	if info["is_archived"] != true {
		t.Fatalf("the archived channel's info: %v", info)
	}
	history := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans, "limit": "1"}), "history")["messages"].([]any)
	if line := history[0].(map[string]any); line["subtype"] != "channel_archive" {
		t.Fatalf("the archived channel's last line: %v", line)
	}
	ok(t, call(t, routes, admin, "conversations.unarchive", map[string]string{"channel": plans}), "conversations.unarchive")
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "back"}), "posting again")
	history = ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans, "limit": "2"}), "history")["messages"].([]any)
	if line := history[1].(map[string]any); line["subtype"] != "channel_unarchive" {
		t.Fatalf("the brought-back channel's line: %v", line)
	}
}

// A workspace admin or one of a channel's managers turns a public channel
// private: its people keep it and its history, someone outside no longer
// reads it, a member who manages nothing may not, nor anyone the general
// channel, nor a channel twice.
func TestConvertToPrivate(t *testing.T) {
	routes := server(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	ok(t, call(t, routes, third, "team.info", nil), "team.info")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "before"}), "post")
	if got := call(t, routes, member, "admin.conversations.convertToPrivate", map[string]string{"channel_id": plans}); got["error"] != "restricted_action" {
		t.Fatalf("a member who manages nothing: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.conversations.convertToPrivate", map[string]string{"channel_id": plans}), "convertToPrivate")
	info := ok(t, call(t, routes, member, "conversations.info", map[string]string{"channel": plans}), "info")["channel"].(map[string]any)
	if info["is_private"] != true || info["is_member"] != true {
		t.Fatalf("a member after: %v", info)
	}
	if history := ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": plans}), "history")["messages"].([]any); len(history) == 0 {
		t.Fatalf("the history went")
	}
	if got := call(t, routes, third, "conversations.info", map[string]string{"channel": plans}); got["error"] != "channel_not_found" {
		t.Fatalf("someone outside still reads it: %v", got)
	}
	if got := call(t, routes, admin, "admin.conversations.convertToPrivate", map[string]string{"channel_id": plans}); got["error"] != "channel_already_private" {
		t.Fatalf("twice: %v", got)
	}
	general := ""
	for _, raw := range ok(t, call(t, routes, admin, "conversations.list", nil), "list")["channels"].([]any) {
		if channel := raw.(map[string]any); channel["is_general"] == true {
			general = channel["id"].(string)
		}
	}
	if got := call(t, routes, admin, "admin.conversations.convertToPrivate", map[string]string{"channel_id": general}); got["error"] != "cant_convert_general" {
		t.Fatalf("the general channel: %v", got)
	}
}
