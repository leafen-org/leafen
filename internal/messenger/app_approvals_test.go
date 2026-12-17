package messenger

import "testing"

// TestAppApproval has a member ask for an app where administrators alone
// install them, and what they say of it hold: yes for as much as it asked,
// and no even where everyone installs apps.
func TestAppApproval(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"apps":"admins"}`}), "rules")
	const manifest = `{"display_information":{"name":"Deployer"},"features":{"bot_user":{"display_name":"deployer"}},"oauth_config":{"scopes":{"bot":["chat:write"]}}}`
	app := map[string]string{"app_id": ok(t, call(t, routes, member, "apps.manifest.create", map[string]string{"manifest": manifest}), "make the app")["app_id"].(string)}
	if got := call(t, routes, member, "apps.install", app); got["error"] != "app_approval_required" {
		t.Fatalf("installed without a yes: %v", got)
	}
	ok(t, call(t, routes, member, "apps.requests.add", map[string]string{"app_id": app["app_id"], "message": "For deploys"}), "ask")
	if info := ok(t, call(t, routes, member, "apps.info", app), "info")["app"].(map[string]any); info["may_not_install"] != "app_approval_required" || info["is_requested"] != true {
		t.Fatalf("what its maker sees: %v", info)
	}
	if got := call(t, routes, member, "admin.apps.requests.list", nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member reads the requests: %v", got)
	}
	waiting := ok(t, call(t, routes, admin, "admin.apps.requests.list", nil), "requests")["app_requests"].([]any)
	if len(waiting) != 1 || waiting[0].(map[string]any)["message"] != "For deploys" || waiting[0].(map[string]any)["app"].(map[string]any)["name"] != "Deployer" {
		t.Fatalf("what waits: %v", waiting)
	}
	ok(t, call(t, routes, admin, "admin.apps.approve", map[string]string{"request_id": waiting[0].(map[string]any)["id"].(string)}), "approve")
	if left := ok(t, call(t, routes, admin, "admin.apps.requests.list", nil), "requests")["app_requests"].([]any); len(left) != 0 {
		t.Fatalf("still waits: %v", left)
	}
	if said := ok(t, call(t, routes, admin, "admin.apps.approved.list", nil), "approved")["approved_apps"].([]any); len(said) != 1 {
		t.Fatalf("those approved: %v", said)
	}
	ok(t, call(t, routes, member, "apps.install", app), "install")
	// It asks for more than it was approved with.
	ok(t, call(t, routes, member, "apps.manifest.update", map[string]string{"app_id": app["app_id"],
		"manifest": `{"display_information":{"name":"Deployer"},"features":{"bot_user":{"display_name":"deployer"}},"oauth_config":{"scopes":{"bot":["chat:write","users:read"]}}}`}), "update")
	if got := call(t, routes, member, "apps.install", app); got["error"] != "app_approval_required" {
		t.Fatalf("installed for more: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.apps.uninstall", app), "uninstall")
	ok(t, call(t, routes, admin, "admin.apps.restrict", app), "restrict")
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"apps":"all"}`}), "rules")
	if got := call(t, routes, member, "apps.install", app); got["error"] != "app_restricted" {
		t.Fatalf("a restricted app: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.apps.clearResolution", app), "clear")
	ok(t, call(t, routes, member, "apps.install", app), "install again")
}
