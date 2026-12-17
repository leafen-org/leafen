package messenger

import (
	"strings"
	"testing"
)

// A workspace's card counts its active people, names its administrators and
// is found by a coworker's name; admin.teams.list names its primary owner.
func TestWorkspaceCards(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "second")["team"].(string)
	adminName := ok(t, call(t, routes, admin, "users.info", map[string]string{"user": ids[admin]}), "info")["user"].(map[string]any)["real_name"].(string)
	memberName := ok(t, call(t, routes, admin, "users.info", map[string]string{"user": ids[member]}), "info")["user"].(map[string]any)["real_name"].(string)
	cards := func(query string) map[string]map[string]any {
		found := map[string]map[string]any{}
		for _, raw := range ok(t, call(t, routes, member, "workspaces.list", map[string]string{"query": query}), "workspaces.list")["teams"].([]any) {
			card := raw.(map[string]any)
			found[card["id"].(string)] = card
		}
		return found
	}
	all := cards("")
	if len(all) != 2 {
		t.Fatalf("the cards: %v", all)
	}
	for id, card := range all {
		admins := card["admins"].([]any)
		if id == second {
			if card["member_count"] != 1.0 || len(admins) != 1 || admins[0] != adminName {
				t.Fatalf("the second's card: %v", card)
			}
			continue
		}
		if card["member_count"] != 3.0 || len(admins) != 1 || admins[0] != adminName {
			t.Fatalf("the first's card: %v", card)
		}
	}
	// The member is in the first alone: their name finds it, not the second.
	if found := cards(strings.ToUpper(memberName[1:4])); len(found) != 1 || found[second] != nil {
		t.Fatalf("found by a coworker's name: %v", found)
	}
	if found := cards("no such words"); len(found) != 0 {
		t.Fatalf("found by nothing: %v", found)
	}
	for _, raw := range ok(t, call(t, routes, admin, "admin.teams.list", nil), "admin.teams.list")["teams"].([]any) {
		if team := raw.(map[string]any); team["primary_owner"].(map[string]any)["user_id"] != ids[admin] {
			t.Fatalf("a primary owner: %v", team)
		}
	}
}
