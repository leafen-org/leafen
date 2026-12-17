package messenger

import "testing"

// TestChannelTakesItsWorkspacesPeopleAlone lets into a channel of one of an
// organization's workspaces only the people of that workspace, as Slack's
// Grid: whoever is in another alone isn't added — by an invitation to it, an
// administrator, or by joining —, said as Slack's conversations.invite says
// it; once they are in its workspace they are.
func TestChannelTakesItsWorkspacesPeopleAlone(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "admin.teams.create")["team"].(string)
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans", "team_id": second}), "create in the second")["channel"].(map[string]any)["id"].(string)

	if got := call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": memberID}); got["error"] != "invitee_cant_see_channel" {
		t.Fatalf("one of the first added to the second's channel: %v", got)
	}
	if got := call(t, routes, admin, "admin.conversations.invite", map[string]string{"channel_id": plans, "user_ids": memberID}); got["error"] != "invitee_cant_see_channel" {
		t.Fatalf("an administrator adds one of the first to the second's channel: %v", got)
	}
	if got := call(t, routes, member, "conversations.join", map[string]string{"channel": plans}); got["error"] != "channel_not_found" {
		t.Fatalf("one of the first joins the second's channel: %v", got)
	}
	if got := call(t, routes, member, "conversations.history", map[string]string{"channel": plans}); got["error"] != "channel_not_found" {
		t.Fatalf("one of the first reads the second's channel: %v", got)
	}

	ok(t, call(t, routes, admin, "admin.users.assign", map[string]string{"team_id": second, "user_id": memberID}), "in the second too")
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": memberID}), "added once in its workspace")
	ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": plans}), "reads it then")
}
