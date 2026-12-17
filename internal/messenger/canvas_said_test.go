package messenger

import (
	"testing"
	"time"
)

// A channel canvas's update is said in the channel a while after its editing
// stops, as its editor — once for edits that follow while nothing else was
// said, its new editor joined to the line; a tab that tells none and a
// workspace that turned them off hear none. The canvas and list settings keep
// versions, sharing and lists as they say.
func TestCanvasUpdateLines(t *testing.T) {
	was := canvasUpdateWait
	canvasUpdateWait = 50 * time.Millisecond
	t.Cleanup(func() { canvasUpdateWait = was })
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	adminID := ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["user_id"].(string)
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	canvas := ok(t, call(t, routes, admin, "conversations.canvases.create", map[string]string{"channel_id": plans,
		"document_content": `{"type":"markdown","markdown":"# Goals\n\nFirst words"}`}), "create")["canvas_id"].(string)
	add := func(who, words string) {
		t.Helper()
		ok(t, call(t, routes, who, "canvases.edit", map[string]string{"canvas_id": canvas,
			"changes": `[{"operation":"insert_at_end","document_content":{"type":"markdown","markdown":"` + words + `"}}]`}), "edit")
	}
	lines := func() []map[string]any {
		var said []map[string]any
		for _, raw := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}), "history")["messages"].([]any) {
			if message := raw.(map[string]any); message["subtype"] == canvasUpdateSubtype {
				said = append(said, message)
			}
		}
		return said
	}

	add(admin, "A new paragraph")
	until(t, "the update line", func() bool { return len(lines()) == 1 })
	line := lines()[0]
	if line["canvas"] != canvas || line["editors"] != adminID || line["user"] != adminID {
		t.Fatalf("the update line: %v", line)
	}
	// The member's edit joins it: nothing was said in between.
	add(member, "Another paragraph")
	until(t, "the member joined to the line", func() bool { got := lines(); return len(got) == 1 && got[0]["editors"] == adminID+","+memberID })

	// Words said in between: a line of its own.
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": plans, "text": "Between"}), "post")
	add(admin, "A third paragraph")
	until(t, "a second line", func() bool { return len(lines()) == 2 })

	// The tab tells none; then the workspace turns them off.
	tab := ""
	for _, raw := range ok(t, call(t, routes, admin, "conversations.tabs.list", map[string]string{"channel": plans}), "tabs")["tabs"].([]any) {
		if one := raw.(map[string]any); one["type"] == "canvas" {
			tab = one["id"].(string)
		}
	}
	ok(t, call(t, routes, member, "conversations.tabs.setPostUpdates", map[string]string{"channel": plans, "tab_id": tab, "post_updates": "false"}), "quiet")
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": plans, "text": "Between again"}), "post")
	add(admin, "Quiet paragraph")
	time.Sleep(300 * time.Millisecond)
	if got := lines(); len(got) != 2 {
		t.Fatalf("a quiet tab said an update: %v", got)
	}
	ok(t, call(t, routes, member, "conversations.tabs.setPostUpdates", map[string]string{"channel": plans, "tab_id": tab, "post_updates": "true"}), "loud")
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"canvas_update_messages_disabled":true}`}), "settings")
	add(admin, "Off paragraph")
	time.Sleep(300 * time.Millisecond)
	if got := lines(); len(got) != 2 {
		t.Fatalf("updates said while turned off: %v", got)
	}

	// Versions, sharing and lists as the settings say.
	own := ok(t, call(t, routes, admin, "canvases.create", map[string]string{"title": "Own"}), "create")["canvas_id"].(string)
	ok(t, call(t, routes, admin, "canvases.access.set", map[string]string{"canvas_id": own, "access_level": "write", "user_ids": memberID}), "share")
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"canvas_history_enabled":false,"canvas_restricted_sharing":true,"lists_enabled":false}`}), "settings")
	if got := call(t, routes, admin, "canvases.versions.list", map[string]string{"canvas_id": canvas}); got["error"] != "restricted_action" {
		t.Fatalf("versions while kept from editors: %v", got)
	}
	if got := call(t, routes, member, "canvases.access.set", map[string]string{"canvas_id": own, "access_level": "read", "channel_ids": plans}); got["error"] != "restricted_action" {
		t.Fatalf("a member not the owner shared a canvas kept to owners: %v", got)
	}
	if got := ok(t, call(t, routes, member, "canvases.info", map[string]string{"canvas_id": own}), "info")["canvas"].(map[string]any); got["access"] != "write" || got["can_share"] != false {
		t.Fatalf("what a member who may not share it is told: %v", got)
	}
	ok(t, call(t, routes, admin, "canvases.access.set", map[string]string{"canvas_id": own, "access_level": "read", "channel_ids": plans}), "the owner shares")
	if got := call(t, routes, member, "slackLists.create", map[string]string{"name": "Bugs"}); got["error"] != "restricted_action" {
		t.Fatalf("a list made while lists are off: %v", got)
	}
}
