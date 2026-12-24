package messenger

import "testing"

// TestAdminGroups keeps a user group by the administrators' methods, takes
// people out of a channel, and says who looks after an app one at a time.
func TestAdminGroups(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	if got := call(t, routes, member, "admin.usergroups.create", map[string]string{"name": "Planners", "handle": "planners"}); got["error"] != "not_an_admin" {
		t.Fatalf("a member makes one: %v", got)
	}
	made := ok(t, call(t, routes, admin, "admin.usergroups.create", map[string]string{"name": "Planners", "handle": "planners", "purpose": "Who plans"}), "create")["subteam"].(map[string]any)
	group := made["id"].(string)
	if made["description"] != "Who plans" {
		t.Fatalf("the group: %v", made)
	}
	added := ok(t, call(t, routes, admin, "admin.usergroups.addUsers", map[string]string{"id": group, "users": ids[member] + "," + ids[third] + ",UNOBODY"}), "addUsers")
	if not := added["invalid_users"].([]any); len(not) != 1 || not[0].(map[string]any)["user_id"] != "UNOBODY" {
		t.Fatalf("who couldn't be: %v", added)
	}
	ok(t, call(t, routes, admin, "admin.usergroups.removeUsers", map[string]string{"id": group, "users": ids[third]}), "removeUsers")
	ok(t, call(t, routes, admin, "admin.usergroups.update", map[string]string{"id": group, "name": "The planners"}), "update")
	now := ok(t, call(t, routes, admin, "admin.usergroups.fetch", map[string]string{"id": group}), "fetch")["subteam"].(map[string]any)
	if users := now["users"].([]any); now["name"] != "The planners" || now["handle"] != "planners" || len(users) != 1 || users[0] != ids[member] {
		t.Fatalf("the group after: %v", now)
	}

	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	kicked := ok(t, call(t, routes, admin, "admin.conversations.kick", map[string]string{"channel_id": plans, "user_ids": `["` + ids[member] + `","` + ids[third] + `"]`}), "kick")
	if gone, not := kicked["removed_user_ids"].([]any), kicked["failed_user_ids"].([]any); len(gone) != 1 || gone[0] != ids[member] || len(not) != 1 || not[0].(map[string]any)["error"] != "not_in_channel" {
		t.Fatalf("who was taken out: %v", kicked)
	}

	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Docs"}}`}), "an app")["app_id"].(string)
	// The Web API's one-at-a-time methods are a configuration token's (or a
	// manager app's), not a person's own sign-in.
	if got := call(t, routes, admin, "apps.collaborators.add", map[string]string{"app_id": app, "user_id": ids[member]}); got["error"] != "not_allowed_token_type" {
		t.Fatalf("a person's own call: %v", got)
	}
	configOf := func(who string) string {
		return ok(t, call(t, routes, who, "apps.configTokens.create", nil), "a configuration token")["token"].(string)
	}
	byAdmin, byMember := configOf(admin), configOf(member)
	ok(t, asToken(t, routes, byAdmin, "apps.collaborators.add", map[string]any{"app_id": app, "user_id": ids[member]}), "add")
	if got := asToken(t, routes, byAdmin, "apps.collaborators.add", map[string]any{"app_id": app, "user_id": ids[member]}); got["error"] != "user_already_collaborator" {
		t.Fatalf("added twice: %v", got)
	}
	ok(t, asToken(t, routes, byMember, "apps.collaborators.remove", map[string]any{"app_id": app, "user_id": ids[admin]}), "remove")
	if got := asToken(t, routes, byMember, "apps.collaborators.remove", map[string]any{"app_id": app, "user_id": ids[member]}); got["error"] != "cannot_remove_last_collaborator" {
		t.Fatalf("the last one taken away: %v", got)
	}
	if list := ok(t, asToken(t, routes, byMember, "apps.collaborators.list", map[string]any{"app_id": app}), "list")["collaborators"].([]any); len(list) != 1 || list[0].(map[string]any)["user_id"] != ids[member] {
		t.Fatalf("who looks after it: %v", list)
	}
}
