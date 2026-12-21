package messenger

import "testing"

// A person makes a section of their own and moves conversations into it
// (out of the starred one), changes how it and a built-in one sort, filter
// and fold, may not rename a built-in one nor delete it, and deleting their
// own sends its conversations back; another person's sections are theirs.
func TestSidebarSections(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	notes := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "notes"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "stars.add", map[string]string{"channel": notes}), "star")
	sections := func(who string) []any {
		return ok(t, call(t, routes, who, "users.channelSections.list", nil), "list")["channel_sections"].([]any)
	}
	if got := call(t, routes, admin, "users.channelSections.create", map[string]string{"name": "  "}); got["error"] != "invalid_name_required" {
		t.Fatalf("a section with no name: %v", got)
	}
	made := ok(t, call(t, routes, admin, "users.channelSections.create", map[string]string{"name": "Projects", "emoji": "rocket", "sort": "recent"}), "create")["channel_section_id"].(string)
	ok(t, call(t, routes, admin, "users.channelSections.channels.bulkUpdate", map[string]string{"insert": `[{"channel_section_id":"` + made + `","channel_ids":["` + plans + `","` + notes + `"]}]`}), "move")
	ok(t, call(t, routes, admin, "users.channelSections.update", map[string]string{"channel_section_id": made, "filter": "unread", "is_collapsed": "true"}), "update")
	ok(t, call(t, routes, admin, "users.channelSections.update", map[string]string{"channel_section_id": "channels", "sort": "priority"}), "update channels")
	if got := call(t, routes, admin, "users.channelSections.update", map[string]string{"channel_section_id": "channels", "name": "Mine"}); got["error"] != "cant_rename_section" {
		t.Fatalf("renaming channels: %v", got)
	}
	var mine, stars, channels map[string]any
	for _, raw := range sections(admin) {
		section := raw.(map[string]any)
		switch section["type"] {
		case "standard":
			mine = section
		case "stars":
			stars = section
		case "channels":
			channels = section
		}
	}
	ids := mine["channel_ids_page"].(map[string]any)["channel_ids"].([]any)
	if mine["name"] != "Projects" || mine["emoji"] != "rocket" || mine["sort"] != "recent" || mine["filter"] != "unread" || mine["is_collapsed"] != true ||
		len(ids) != 2 || ids[0] != plans || ids[1] != notes {
		t.Fatalf("the section: %v", mine)
	}
	if count := stars["channel_ids_page"].(map[string]any)["count"]; count != float64(0) {
		t.Fatalf("still starred: %v", stars)
	}
	if channels["sort"] != "priority" {
		t.Fatalf("channels: %v", channels)
	}
	if got := call(t, routes, admin, "users.channelSections.delete", map[string]string{"channel_section_id": channels["channel_section_id"].(string)}); got["error"] != "cant_delete_section" {
		t.Fatalf("deleting channels: %v", got)
	}
	if got := call(t, routes, member, "users.channelSections.update", map[string]string{"channel_section_id": made, "name": "Theirs"}); got["error"] != "channel_section_not_found" {
		t.Fatalf("another's section: %v", got)
	}
	ok(t, call(t, routes, admin, "users.channelSections.delete", map[string]string{"channel_section_id": made}), "delete")
	for _, raw := range sections(admin) {
		if raw.(map[string]any)["type"] == "standard" {
			t.Fatalf("the section stayed: %v", raw)
		}
	}
	// The sidebar's own four, kept as each person leaves them: the apps' too.
	ok(t, call(t, routes, member, "users.channelSections.update", map[string]string{"channel_section_id": "recent_apps", "filter": "all", "is_collapsed": "true"}), "update apps")
	apps := map[string]any{}
	for _, raw := range sections(member) {
		if section := raw.(map[string]any); section["type"] == "recent_apps" {
			apps = section
		}
	}
	if len(sections(member)) != 4 || apps["filter"] != "all" || apps["is_collapsed"] != true {
		t.Fatalf("another person's sections: %v", sections(member))
	}
}
