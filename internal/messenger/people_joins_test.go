package messenger

import (
	"testing"
)

// TestOutsiders lets nobody into a workspace for an account on the server
// alone, as Slack's: someone in none reads and writes nothing, sees the
// workspaces they may find and that one waits for an invitation, joins one
// their email address lets them into or an open one, and asks to join one
// by request; the server's administrator still comes in by themselves.
func TestOutsiders(t *testing.T) {
	routes, service := serverWith(t)
	service.web.people.joinsByItself = service.web.checks.Administrator
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	team := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "create")["team"].(string)
	ok(t, call(t, routes, admin, "conversations.list", nil), "the administrator in by themselves")

	if got := call(t, routes, member, "team.info", nil); got["error"] != "team_not_found" || got["can_create"] != false {
		t.Fatalf("team.info of someone in no workspace: %v", got)
	}
	if got := call(t, routes, member, "conversations.list", nil); got["error"] != "team_not_found" {
		t.Fatalf("someone in no workspace reads its channels: %v", got)
	}
	if got := call(t, routes, member, "conversations.create", map[string]string{"name": "mine"}); got["error"] != "team_not_found" {
		t.Fatalf("someone in no workspace makes a channel: %v", got)
	}
	found := func(who string) map[string]any {
		t.Helper()
		teams := ok(t, call(t, routes, who, "workspaces.list", nil), "workspaces.list")["teams"].([]any)
		if len(teams) != 1 || teams[0].(map[string]any)["id"] != team {
			t.Fatalf("the workspaces %s finds: %v", who, teams)
		}
		return teams[0].(map[string]any)
	}
	if one := found(member); one["is_member"] != false || one["can_join"] != false {
		t.Fatalf("one by invitation alone: %v", one)
	}
	if got := call(t, routes, member, "workspaces.join", map[string]string{"team_id": team}); got["error"] != "restricted_action" {
		t.Fatalf("joined one by invitation alone: %v", got)
	}

	// Their email address lets them in.
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"signup_by_domain":true,"signup_domains":["leafen.test"]}`}), "domains")
	if one := found(member); one["can_join"] != false {
		t.Fatalf("one an address elsewhere joins: %v", one)
	}
	const inDomain = "mo@leafen.test"
	if one := ok(t, callWith(t, routes, member, inDomain, "workspaces.list", nil), "list")["teams"].([]any)[0].(map[string]any); one["can_join"] != true {
		t.Fatalf("one their address joins: %v", one)
	}
	ok(t, callWith(t, routes, member, inDomain, "workspaces.join", map[string]string{"team_id": team}), "join by address")
	listed := ok(t, call(t, routes, member, "conversations.list", nil), "in")["channels"].([]any)
	if len(listed) == 0 {
		t.Fatalf("one who joined reads nothing: %v", listed)
	}

	// By request they ask; open, anyone joins.
	ok(t, call(t, routes, admin, "admin.teams.settings.setDiscoverability", map[string]string{"team_id": team, "discoverability": "invite_only"}), "by request")
	ok(t, callWith(t, routes, third, "tess@elsewhere.test", "workspaces.request", map[string]string{"team_id": team}), "request")
	ok(t, call(t, routes, admin, "admin.teams.settings.setDiscoverability", map[string]string{"team_id": team, "discoverability": "open"}), "open")
	ok(t, call(t, routes, third, "workspaces.join", map[string]string{"team_id": team}), "join an open one")
	ok(t, call(t, routes, third, "conversations.list", nil), "in an open one")
}
