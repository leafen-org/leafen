package messenger

import (
	"slices"
	"testing"
)

// TestAdminLists reads who looks after a workspace, puts a user group's
// people in a channel, finds a workflow its maker alone manages and hands
// it on, and has the workspace's settings and apps as the Web API says them.
func TestAdminLists(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans := channelOf(t, routes, admin, "plans")
	if got := call(t, routes, member, "admin.teams.list", nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member reads them: %v", got)
	}
	team := ok(t, call(t, routes, admin, "admin.teams.list", nil), "teams")["teams"].([]any)[0].(map[string]any)
	if team["primary_owner"].(map[string]any)["user_id"] != ids[admin] {
		t.Fatalf("the workspace: %v", team)
	}
	ok(t, call(t, routes, admin, "admin.users.setAdmin", map[string]string{"user_id": ids[member]}), "setAdmin")
	if look := ok(t, call(t, routes, admin, "admin.teams.admins.list", map[string]string{"team_id": team["id"].(string)}), "admins")["admin_ids"].([]any); len(look) != 2 {
		t.Fatalf("who looks after it: %v", look)
	}
	if owners := ok(t, call(t, routes, admin, "admin.teams.owners.list", map[string]string{"team_id": team["id"].(string)}), "owners")["owner_ids"].([]any); len(owners) != 1 {
		t.Fatalf("its owners: %v", owners)
	}

	group := ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Planners", "handle": "planners", "users": ids[third]}), "a group")["usergroup"].(map[string]any)["id"].(string)
	// As Slack's own libraries write a list.
	ok(t, call(t, routes, admin, "admin.usergroups.addChannels", map[string]string{"usergroup_id": group, "channel_ids": `["` + plans + `"]`}), "add a channel")
	if in := ok(t, call(t, routes, third, "conversations.members", map[string]string{"channel": plans}), "members")["members"].([]any); !slices.Contains(in, any(ids[third])) {
		t.Fatalf("who is in it: %v", in)
	}
	if list := ok(t, call(t, routes, admin, "admin.usergroups.listChannels", map[string]string{"usergroup_id": group}), "its channels")["channels"].([]any); len(list) != 1 {
		t.Fatalf("its channels: %v", list)
	}
	ok(t, call(t, routes, admin, "admin.usergroups.removeChannels", map[string]string{"usergroup_id": group, "channel_ids": plans}), "remove it")
	if list := ok(t, call(t, routes, admin, "admin.usergroups.listChannels", map[string]string{"usergroup_id": group}), "its channels")["channels"].([]any); len(list) != 0 {
		t.Fatalf("its channels after: %v", list)
	}

	workflow := ok(t, call(t, routes, third, "workflows.create", map[string]string{"title": "Requests"}), "a workflow")["workflow_id"].(string)
	found := ok(t, call(t, routes, admin, "admin.workflows.search", map[string]string{"query": "request", "publish_status": "all"}), "search")["workflows"].([]any)
	if len(found) != 1 || found[0].(map[string]any)["id"] != workflow {
		t.Fatalf("the workflows: %v", found)
	}
	ok(t, call(t, routes, admin, "admin.workflows.collaborators.add", map[string]string{"workflow_ids": workflow, "collaborator_ids": ids[member]}), "hand it on")
	ok(t, call(t, routes, admin, "admin.workflows.collaborators.remove", map[string]string{"workflow_ids": workflow, "collaborator_ids": ids[third]}), "from its maker")
	ok(t, call(t, routes, member, "workflows.update", map[string]string{"workflow_id": workflow, "title": "Mine now"}), "theirs to change")
	// Who may run it: everyone of the workspace at first, its managers alone once kept to them.
	who := func() map[string]any {
		t.Helper()
		permissions := ok(t, call(t, routes, admin, "admin.workflows.permissions.lookup", map[string]string{"workflow_ids": workflow + ",Wf0NOTONE"}), "who")["permissions"].(map[string]any)
		if len(permissions) != 1 || permissions[workflow].(map[string]any)["complete"] != true {
			t.Fatalf("the permissions: %v", permissions)
		}
		return permissions[workflow].(map[string]any)["who_can_run"].(map[string]any)
	}
	if got := who(); got["permission_type"] != "everyone" || len(got["team_ids"].([]any)) != 1 {
		t.Fatalf("who may run it: %v", got)
	}
	ok(t, call(t, routes, member, "workflows.update", map[string]string{"workflow_id": workflow, "usable": "managers"}), "kept to its managers")
	if got := who(); got["permission_type"] != "app_collaborators" || !slices.Equal(got["user_ids"].([]any), []any{ids[member]}) {
		t.Fatalf("who may run it now: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.workflows.unpublish", map[string]string{"workflow_ids": workflow}), "unpublish")

	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"edits":5,"deletes":"admins"}`}), "rules")
	if set := ok(t, call(t, routes, third, "team.preferences.list", nil), "preferences"); set["msg_edit_window_mins"] != float64(5) || set["allow_message_deletion"] != false {
		t.Fatalf("the settings: %v", set)
	}
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{
		"manifest": `{"display_information":{"name":"Docs"},"oauth_config":{"scopes":{"user":["channels:read"]}}}`}), "an app")["app_id"].(string)}), "install")
	if logs := ok(t, call(t, routes, admin, "team.integrationLogs", nil), "apps")["logs"].([]any); len(logs) != 1 || logs[0].(map[string]any)["app_type"] != "Docs" || logs[0].(map[string]any)["user_id"] != ids[admin] {
		t.Fatalf("the apps put in: %v", logs)
	}
	if billed := ok(t, call(t, routes, admin, "team.billableInfo", nil), "billed")["billable_info"].(map[string]any); len(billed) < 3 {
		t.Fatalf("the members: %v", billed)
	}
}
