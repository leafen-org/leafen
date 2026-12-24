package messenger

import "testing"

// A conversation's built-in tabs in the tab manager: hidden or shown on
// purpose, and ordered among its canvases by their kind.
func TestBuiltInTabs(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	plans := ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	canvas := ok(t, call(t, routes, member, "conversations.canvases.create", map[string]string{"channel_id": plans}), "canvas")["canvas_id"].(string)
	list := func() []map[string]any {
		tabs := []map[string]any{}
		for _, one := range ok(t, call(t, routes, member, "conversations.tabs.list", map[string]string{"channel": plans}), "tabs")["tabs"].([]any) {
			tabs = append(tabs, one.(map[string]any))
		}
		return tabs
	}
	if got := list(); len(got) != 1 || got[0]["type"] != "canvas" {
		t.Fatalf("a new channel's tabs: %v", got)
	}
	ok(t, call(t, routes, member, "conversations.tabs.setHidden", map[string]string{"channel": plans, "type": "files", "hidden": "true"}), "hide files")
	ok(t, call(t, routes, member, "conversations.tabs.setHidden", map[string]string{"channel": plans, "type": "pins", "hidden": "false"}), "show pins")
	if got := call(t, routes, member, "conversations.tabs.setHidden", map[string]string{"channel": plans, "type": "canvas", "hidden": "true"}); got["error"] != "invalid_tab_type" {
		t.Fatalf("a canvas hidden as a built-in tab: %v", got)
	}
	// Each is kept as it is first asked for, after the tabs there are then;
	// hidden, it goes after the others.
	got := list()
	if len(got) != 3 || got[1]["type"] != "files" || got[1]["is_hidden"] != true || got[2]["type"] != "pins" || got[2]["is_hidden"] != false {
		t.Fatalf("built-in tabs kept: %v", got)
	}
	canvasTab := got[0]["id"].(string)
	ok(t, call(t, routes, member, "conversations.tabs.reorder", map[string]string{"channel": plans, "tab_ids": got[2]["id"].(string) + "," + canvasTab}), "order")
	got = list()
	if len(got) != 3 || got[0]["type"] != "pins" || got[1]["data"].(map[string]any)["file_id"] != canvas || got[2]["type"] != "files" {
		t.Fatalf("tabs ordered: %v", got)
	}
	// A kind names a built-in tab not kept yet, on another channel.
	other := ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "other"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.tabs.reorder", map[string]string{"channel": other, "tab_ids": "files,pins"}), "order by kind")
	if got := ok(t, call(t, routes, member, "conversations.tabs.list", map[string]string{"channel": other}), "tabs")["tabs"].([]any); len(got) != 2 ||
		got[0].(map[string]any)["type"] != "files" || got[1].(map[string]any)["type"] != "pins" {
		t.Fatalf("built-in tabs ordered by kind: %v", got)
	}
}
