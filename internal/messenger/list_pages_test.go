package messenger

import "testing"

// The lists that stopped at a count read on to their end, a page at a time:
// reactions, exports gathered for a case, an app's conversations, and the
// apps put in, counted whole.
func TestListsReadOn(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	plans := channelOf(t, routes, admin, "plans")
	pages := func(who, method, field string, args map[string]string) (all []any) {
		t.Helper()
		cursor := ""
		for turn := 0; turn < 10; turn++ {
			asked := map[string]string{"limit": "1", "cursor": cursor}
			for key, value := range args {
				asked[key] = value
			}
			got := ok(t, call(t, routes, who, method, asked), method)
			all = append(all, got[field].([]any)...)
			if cursor = got["response_metadata"].(map[string]any)["next_cursor"].(string); cursor == "" {
				return all
			}
		}
		t.Fatalf("%s never ends", method)
		return nil
	}
	for _, words := range []string{"one", "two", "three"} {
		ts := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": words}), "post")["ts"].(string)
		ok(t, call(t, routes, admin, "reactions.add", map[string]string{"channel": plans, "timestamp": ts, "name": "eyes"}), "react")
	}
	if got := pages(admin, "reactions.list", "items", nil); len(got) != 3 {
		t.Fatalf("reactions read on: %d", len(got))
	}
	for range 2 {
		ok(t, call(t, routes, admin, "admin.discovery.create", map[string]string{"users": ids[member]}), "gather")
	}
	if got := pages(admin, "admin.discovery.list", "exports", nil); len(got) != 2 {
		t.Fatalf("exports read on: %d", len(got))
	}
	for _, name := range []string{"First", "Second"} {
		manifest := `{"display_information":{"name":"` + name + `"},"features":{"bot_user":{"display_name":"` + name + `"}},"oauth_config":{"scopes":{"bot":["chat:write"]}}}`
		app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
		ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")
	}
	logs := ok(t, call(t, routes, admin, "team.integrationLogs", map[string]string{"count": "1"}), "logs")
	if paging := logs["paging"].(map[string]any); paging["total"] != 2.0 || paging["pages"] != 2.0 || len(logs["logs"].([]any)) != 1 {
		t.Fatalf("the apps put in, counted: %v", logs)
	}
}
