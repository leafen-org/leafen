package messenger

import "testing"

// The themes: a person's own is kept on their account and refused when it is
// none of the messenger's; the workspace's is an administrator's alone to
// choose, read by every member through team.prefs.get, and a member's own
// stays theirs when it changes.
func TestThemes(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	theme := func(who string) any {
		return ok(t, call(t, routes, who, "team.prefs.get", nil), "team.prefs.get")["prefs"].(map[string]any)["theme"]
	}
	if got := theme(member); got != "" {
		t.Fatalf("a workspace no one chose a theme for says %v", got)
	}
	if got := call(t, routes, member, "admin.settings.set", map[string]string{"settings": `{"theme":"navy"}`}); got["error"] != "not_an_admin" {
		t.Fatalf("a member chose the workspace's theme: %v", got)
	}
	if got := call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"theme":"aubergine"}`}); got["error"] != "invalid_arguments" {
		t.Fatalf("a theme the messenger has not was kept: %v", got)
	}
	if got := call(t, routes, member, "users.prefs.set", map[string]string{"name": "theme", "value": "aubergine"}); got["error"] != "invalid_value" {
		t.Fatalf("a person kept a theme the messenger has not: %v", got)
	}
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "theme", "value": "purple"}), "users.prefs.set")
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"theme":"navy"}`}), "admin.settings.set")
	if got := theme(member); got != "navy" {
		t.Fatalf("members read the workspace's theme as %v", got)
	}
	if got := ok(t, call(t, routes, member, "users.prefs.get", nil), "users.prefs.get")["prefs"].(map[string]any)["theme"]; got != "purple" {
		t.Fatalf("a member's own theme became %v as the workspace's changed", got)
	}
	// What a page asks before it draws: their own, else the workspace's, and none for one who never came, whom asking
	// doesn't bring in.
	drawn := func(who string) any {
		return ok(t, call(t, routes, who, "users.theme.get", nil), "users.theme.get")["theme"]
	}
	people := func() int {
		return len(ok(t, call(t, routes, admin, "users.list", nil), "users.list")["members"].([]any))
	}
	before := people()
	if own, theirs, none := drawn(member), drawn(admin), drawn("stranger00000003"); own != "purple" || theirs != "navy" || none != "" || people() != before {
		t.Fatalf("drawn in %v, %v and %v, with %d people after %d", own, theirs, none, people(), before)
	}
}
