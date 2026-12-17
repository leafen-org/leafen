package messenger

import "testing"

// The DMs tab's list: the person's direct and group direct messages, the
// newest first with its newest message, those with none after, a channel
// never, a page at a time.
func TestClientDMs(t *testing.T) {
	routes := server(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ids := map[string]string{}
	for _, who := range []string{member, third} {
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
		ok(t, call(t, routes, who, "team.info", nil), "team.info")
	}
	quiet := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": ids[third]}), "open")["channel"].(map[string]any)["id"].(string)
	talk := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": ids[member]}), "open")["channel"].(map[string]any)["id"].(string)
	group := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": ids[member] + "," + ids[third]}), "open")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": talk, "text": "first"}), "post")
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": group, "text": "newest"}), "post")
	ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")
	listed := ok(t, call(t, routes, admin, "client.dms", nil), "client.dms")["ims"].([]any)
	order := []string{}
	for _, raw := range listed {
		order = append(order, raw.(map[string]any)["channel"].(map[string]any)["id"].(string))
	}
	if len(order) != 3 || order[0] != group || order[1] != talk || order[2] != quiet {
		t.Fatalf("order %v (group %s, talk %s, quiet %s)", order, group, talk, quiet)
	}
	if latest := listed[0].(map[string]any)["latest"].(map[string]any); latest["text"] != "newest" {
		t.Fatalf("the newest message: %v", latest)
	}
	if _, has := listed[2].(map[string]any)["latest"]; has {
		t.Fatalf("a quiet one has a message: %v", listed[2])
	}
	page := ok(t, call(t, routes, admin, "client.dms", map[string]string{"limit": "2"}), "page")
	next := page["response_metadata"].(map[string]any)["next_cursor"].(string)
	rest := ok(t, call(t, routes, admin, "client.dms", map[string]string{"limit": "2", "cursor": next}), "rest")["ims"].([]any)
	if len(page["ims"].([]any)) != 2 || len(rest) != 1 {
		t.Fatalf("pages: %v then %v", page, rest)
	}
}
