package messenger

import "testing"

// A conversation's own message history: nobody sets it while the workspace
// allows no override; with members' override a member sets a private
// channel's and a direct message's, not a public channel's (its owner
// does), and the conversation keeps a line saying so.
func TestConversationRetention(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	public := ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "open"}), "public")["channel"].(map[string]any)["id"].(string)
	private := ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "closed", "is_private": "true"}), "private")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.join", map[string]string{"channel": public}), "join")
	dm := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": memberID}), "open")["channel"].(map[string]any)["id"].(string)
	set := func(who, channel, days string) map[string]any {
		return call(t, routes, who, "conversations.retention.set", map[string]string{"channel": channel, "duration_days": days})
	}
	if got := ok(t, call(t, routes, member, "conversations.retention.info", map[string]string{"channel": private}), "info"); got["can_edit"] != false || got["is_custom"] != false {
		t.Fatalf("a conversation's history was settable with no override allowed: %v", got)
	}
	if got := set(member, private, "30"); got["error"] != "restricted_action" {
		t.Fatalf("a member set a history with no override allowed: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"retention_override":"member"}`}), "override")
	ok(t, set(member, private, "30"), "a member's private channel")
	ok(t, set(member, dm, "0"), "a member's direct message")
	if got := set(member, public, "30"); got["error"] != "restricted_action" {
		t.Fatalf("a member set a public channel's history: %v", got)
	}
	ok(t, set(admin, public, "60"), "the owner's public channel")
	if got := ok(t, call(t, routes, member, "conversations.retention.info", map[string]string{"channel": private}), "info"); got["is_custom"] != true || got["duration_days"] != float64(30) {
		t.Fatalf("a private channel's own history: %v", got)
	}
	lines := ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": private}), "history")["messages"].([]any)
	if line := lines[0].(map[string]any); line["subtype"] != "retention_changed" || line["retention_days"] != "30" || line["user"] != memberID {
		t.Fatalf("no line said the history changed: %v", line)
	}
	ok(t, call(t, routes, member, "conversations.retention.set", map[string]string{"channel": private, "use_default": "true"}), "back to the workspace's")
	if got := ok(t, call(t, routes, member, "conversations.retention.info", map[string]string{"channel": private}), "info"); got["is_custom"] != false {
		t.Fatalf("the workspace's history again: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"retention_override":"admin"}`}), "override")
	if got := set(member, private, "30"); got["error"] != "restricted_action" {
		t.Fatalf("a member set a history while admins alone may: %v", got)
	}
	if got := set(admin, dm, "30"); got["error"] != "restricted_action" {
		t.Fatalf("a direct message's history set by the admins' override: %v", got)
	}
	if got := call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"retention_override":"some"}`}); got["error"] != "invalid_arguments" {
		t.Fatalf("an unknown override was kept: %v", got)
	}
}
