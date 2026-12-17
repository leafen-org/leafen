package messenger

import "testing"

// A channel given alone to stars.add is the conversation starred (its
// sidebar's starred section), read back as is_starred for the one who starred
// it only; stars.remove takes it out; twice either way is refused.
func TestStarredConversations(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	starred := func(who string) any {
		return ok(t, call(t, routes, who, "conversations.info", map[string]string{"channel": plans}), "info")["channel"].(map[string]any)["is_starred"]
	}
	if starred(admin) != false {
		t.Fatalf("a channel starred before anyone starred it")
	}
	ok(t, call(t, routes, admin, "stars.add", map[string]string{"channel": plans}), "stars.add")
	if starred(admin) != true || starred(member) != false {
		t.Fatalf("starred for the one who starred it: %v, for another: %v", starred(admin), starred(member))
	}
	if got := call(t, routes, admin, "stars.add", map[string]string{"channel": plans}); got["error"] != "already_starred" {
		t.Fatalf("starred twice: %v", got)
	}
	listed := ok(t, call(t, routes, admin, "conversations.list", map[string]string{"types": "public_channel"}), "list")["channels"].([]any)
	for _, raw := range listed {
		if channel := raw.(map[string]any); channel["id"] == plans && channel["is_starred"] != true {
			t.Fatalf("the list leaves the star out: %v", channel)
		}
	}
	ok(t, call(t, routes, admin, "stars.remove", map[string]string{"channel": plans}), "stars.remove")
	if starred(admin) != false {
		t.Fatalf("still starred after stars.remove")
	}
	if got := call(t, routes, admin, "stars.remove", map[string]string{"channel": plans}); got["error"] != "not_starred" {
		t.Fatalf("unstarred twice: %v", got)
	}
}
