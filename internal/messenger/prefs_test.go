package messenger

import "testing"

// A person's skin tone is kept for every device of theirs: set, read back,
// taken away, an unknown name or a wrong value refused, another person's
// their own. Their notification prefs always come along.
func TestUserPrefs(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	ok(t, call(t, routes, admin, "users.prefs.set", map[string]string{"name": "preferred_skin_tone", "value": "3"}), "set")
	if prefs := ok(t, call(t, routes, admin, "users.prefs.get", nil), "get")["prefs"].(map[string]any); prefs["preferred_skin_tone"] != "3" {
		t.Fatalf("prefs: %v", prefs)
	}
	if prefs := ok(t, call(t, routes, member, "users.prefs.get", nil), "get")["prefs"].(map[string]any); len(prefs) != 1 || prefs["all_notifications_prefs"] == nil {
		t.Fatalf("another's prefs: %v", prefs)
	}
	for _, args := range []map[string]string{{"name": "preferred_skin_tone", "value": "7"}, {"name": "theme", "value": "dark"}} {
		if got := call(t, routes, admin, "users.prefs.set", args); got["ok"] == true {
			t.Fatalf("kept %v", args)
		}
	}
	ok(t, call(t, routes, admin, "users.prefs.set", map[string]string{"name": "preferred_skin_tone", "value": ""}), "unset")
	if prefs := ok(t, call(t, routes, admin, "users.prefs.get", nil), "get")["prefs"].(map[string]any); prefs["preferred_skin_tone"] != nil {
		t.Fatalf("still kept: %v", prefs)
	}
}
