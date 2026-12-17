package messenger

import (
	"slices"
	"strings"
	"testing"
)

// One organization's people see it as one, as Slack's Grid does: a person
// in two workspaces lists the channels of both, each saying the workspace it
// is of; a name is a workspace's, so each may have its own #plans; a channel
// is made where the caller says and only where they are; team_id keeps a
// list to one workspace; and an administrator puts a channel in a second
// workspace — refused while a channel there has its name — after which its
// people find it, and the channel says so.
func TestSeveralWorkspaces(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	first := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")["team"].(string)
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "admin.teams.create")["team"].(string)

	// Both workspaces have a #social: the admin's list holds the two, each of its own.
	socials := map[string]bool{}
	for _, raw := range ok(t, call(t, routes, admin, "conversations.list", nil), "list")["channels"].([]any) {
		if channel := raw.(map[string]any); channel["name"] == "social" {
			socials[channel["context_team_id"].(string)] = true
		}
	}
	if !socials[first] || !socials[second] {
		t.Fatalf("the admin's list should hold both workspaces' #social: %v", socials)
	}

	made := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans", "team_id": second}), "create in the second")["channel"].(map[string]any)
	if made["context_team_id"] != second {
		t.Fatalf("a channel made with team_id is of that workspace: %v", made)
	}
	plans := made["id"].(string)
	if got := call(t, routes, admin, "conversations.create", map[string]string{"name": "plans", "team_id": second}); got["error"] != "name_taken" {
		t.Fatalf("a name taken in the same workspace: %v", got)
	}
	own := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "the same name in the first")["channel"].(map[string]any)
	if own["context_team_id"] != first {
		t.Fatalf("a channel made without team_id is of the first workspace: %v", own)
	}
	if got := call(t, routes, member, "conversations.create", map[string]string{"name": "mine", "team_id": second}); got["error"] != "team_access_not_granted" {
		t.Fatalf("making a channel in a workspace one isn't in: %v", got)
	}
	if got := call(t, routes, member, "conversations.info", map[string]string{"channel": plans}); got["error"] != "channel_not_found" {
		t.Fatalf("a member of the first reads the second's channel: %v", got)
	}

	only := ok(t, call(t, routes, admin, "conversations.list", map[string]string{"team_id": second}), "list of the second")["channels"].([]any)
	for _, raw := range only {
		if channel := raw.(map[string]any); channel["context_team_id"] != second {
			t.Fatalf("team_id keeps the list to its workspace: %v", channel)
		}
	}
	if got := call(t, routes, member, "conversations.list", map[string]string{"team_id": second}); got["error"] != "team_access_not_granted" {
		t.Fatalf("listing a workspace one isn't in: %v", got)
	}

	if got := call(t, routes, member, "admin.conversations.setTeams", map[string]string{"channel_id": plans, "target_team_ids": first + "," + second}); got["error"] != "not_an_admin" {
		t.Fatalf("a member placing a channel: %v", got)
	}
	if got := call(t, routes, admin, "admin.conversations.setTeams", map[string]string{"channel_id": plans, "target_team_ids": "T0NOTHERE"}); got["error"] != "invalid_target_team" {
		t.Fatalf("placing a channel in a workspace of no one's: %v", got)
	}
	if got := call(t, routes, admin, "admin.conversations.setTeams", map[string]string{"channel_id": plans, "target_team_ids": first + "," + second}); got["error"] != "name_taken" {
		t.Fatalf("placing a channel where its name is taken: %v", got)
	}
	ok(t, call(t, routes, admin, "conversations.rename", map[string]string{"channel": own["id"].(string), "name": "plans-one"}), "rename the first's")
	ok(t, call(t, routes, admin, "admin.conversations.setTeams", map[string]string{"channel_id": plans, "target_team_ids": first + "," + second}), "setTeams")

	teams := ok(t, call(t, routes, admin, "admin.conversations.getTeams", map[string]string{"channel_id": plans}), "getTeams")["team_ids"].([]any)
	if len(teams) != 2 || teams[0] != first || teams[1] != second {
		t.Fatalf("the channel's workspaces, the oldest first: %v", teams)
	}
	info := ok(t, call(t, routes, member, "conversations.info", map[string]string{"channel": plans}), "the member reads it now")["channel"].(map[string]any)
	if info["is_org_shared"] != true || !slices.Equal(anyStrings(info["internal_team_ids"]), []string{first, second}) || info["context_team_id"] != first {
		t.Fatalf("a channel of two workspaces says so: %v", info)
	}
	line := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans, "limit": "1"}), "history")["messages"].([]any)[0].(map[string]any)
	if line["subtype"] != "channel_teams" || !strings.HasPrefix(line["text"].(string), "has added #plans to Team, another Team workspace.") {
		t.Fatalf("the channel says it came into a workspace: %v", line)
	}
}

func anyStrings(value any) []string {
	list, _ := value.([]any)
	out := []string{}
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// An organization's administrators look after each of its workspaces, a
// workspace's its own alone: a person is put in a second workspace and then
// lists its channels; made an admin of the first, they are no admin of the
// second; the organization's owner lists both workspaces, sets how one is
// found and moves a channel to it.
func TestSeveralWorkspacesAdministered(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	first := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")["team"].(string)
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second", "team_discoverability": "open"}), "admin.teams.create")["team"].(string)
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)

	if got := call(t, routes, member, "admin.users.assign", map[string]string{"team_id": second, "user_id": memberID}); got["error"] != "not_an_admin" {
		t.Fatalf("a member putting someone in a workspace: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.users.assign", map[string]string{"team_id": second, "user_id": memberID}), "admin.users.assign")
	if got := call(t, routes, admin, "admin.users.assign", map[string]string{"team_id": second, "user_id": memberID}); got["error"] != "user_already_team_member" {
		t.Fatalf("putting someone in a workspace twice: %v", got)
	}
	teams := ok(t, call(t, routes, member, "client.teams", nil), "client.teams")["teams"].([]any)
	if len(teams) != 2 {
		t.Fatalf("the member is in both workspaces now: %v", teams)
	}
	ok(t, call(t, routes, member, "conversations.list", map[string]string{"team_id": second}), "the member lists the second's channels")

	ok(t, call(t, routes, admin, "admin.users.setAdmin", map[string]string{"team_id": first, "user_id": memberID}), "setAdmin in the first")
	ok(t, call(t, routes, member, "admin.users.list", map[string]string{"team_id": first}), "an admin of the first lists its people")
	if got := call(t, routes, member, "admin.users.list", map[string]string{"team_id": second}); got["error"] != "not_an_admin" {
		t.Fatalf("an admin of the first is no admin of the second: %v", got)
	}
	people := ok(t, call(t, routes, member, "users.info", map[string]string{"user": memberID}), "users.info")["user"].(map[string]any)
	if people["is_admin"] != true {
		t.Fatalf("an admin of their first workspace says so there: %v", people)
	}

	listed := ok(t, call(t, routes, admin, "admin.teams.list", nil), "admin.teams.list")["teams"].([]any)
	found := map[string]string{}
	for _, raw := range listed {
		team := raw.(map[string]any)
		found[team["id"].(string)] = team["discoverability"].(string)
	}
	if found[first] != "closed" || found[second] != "open" {
		t.Fatalf("the organization's workspaces and how each is found: %v", found)
	}
	ok(t, call(t, routes, admin, "admin.teams.settings.setDiscoverability", map[string]string{"team_id": second, "discoverability": "unlisted"}), "setDiscoverability")
	if got := call(t, routes, admin, "admin.teams.settings.setDiscoverability", map[string]string{"team_id": second, "discoverability": "maybe"}); got["error"] != "invalid_discoverability" {
		t.Fatalf("a way of being found Slack has none of: %v", got)
	}

	notes := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "notes"}), "create in the first")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "admin.conversations.bulkMove", map[string]string{"channel_ids": notes, "target_team_id": second}), "bulkMove")
	moved := ok(t, call(t, routes, admin, "conversations.info", map[string]string{"channel": notes}), "info")["channel"].(map[string]any)
	if moved["context_team_id"] != second {
		t.Fatalf("a moved channel is of its new workspace: %v", moved)
	}

	// The workspaces a person finds: theirs (a hidden one too) and the
	// open ones, which they join themselves; a hidden one they aren't in is
	// not there to find.
	third := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Third", "team_domain": "third", "team_discoverability": "open"}), "admin.teams.create")["team"].(string)
	hidden := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Hidden", "team_domain": "hidden", "team_discoverability": "unlisted"}), "admin.teams.create")["team"].(string)
	seen := map[string]any{}
	for _, raw := range ok(t, call(t, routes, member, "workspaces.list", nil), "workspaces.list")["teams"].([]any) {
		team := raw.(map[string]any)
		seen[team["id"].(string)] = team["is_member"]
	}
	if seen[first] != true || seen[second] != true || seen[third] != false || seen[hidden] != nil {
		t.Fatalf("the workspaces a member finds: %v", seen)
	}
	// Searched, by a workspace's name, and its card says who runs it.
	if teams := ok(t, call(t, routes, member, "workspaces.list", map[string]string{"query": "thi"}), "search")["teams"].([]any); len(teams) != 1 ||
		teams[0].(map[string]any)["id"] != third || len(teams[0].(map[string]any)["admins"].([]any)) == 0 {
		t.Fatalf("the workspaces a search finds: %v", teams)
	}
	if got := call(t, routes, member, "workspaces.join", map[string]string{"team_id": hidden}); got["error"] != "restricted_action" {
		t.Fatalf("joining a hidden workspace: %v", got)
	}
	ok(t, call(t, routes, member, "workspaces.join", map[string]string{"team_id": third}), "workspaces.join")
	if teams := ok(t, call(t, routes, member, "client.teams", nil), "client.teams")["teams"].([]any); len(teams) != 3 {
		t.Fatalf("the member is in three workspaces now: %v", teams)
	}
	if got := call(t, routes, member, "workspaces.request", map[string]string{"team_id": hidden}); got["error"] != "restricted_action" {
		t.Fatalf("asking to join a workspace not found by request: %v", got)
	}

	// Leaving one takes them out of its channels; their last they keep.
	extra := ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "third-only", "team_id": third}), "a channel of the third")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "workspaces.leave", map[string]string{"team_id": third}), "workspaces.leave")
	if got := call(t, routes, member, "conversations.info", map[string]string{"channel": extra}); got["error"] != "channel_not_found" {
		t.Fatalf("a channel of a workspace left: %v", got)
	}
	ok(t, call(t, routes, member, "workspaces.leave", map[string]string{"team_id": second}), "leave the second")
	if got := call(t, routes, member, "workspaces.leave", map[string]string{"team_id": first}); got["error"] != "cant_leave_last_team" {
		t.Fatalf("leaving one's last workspace: %v", got)
	}
}
