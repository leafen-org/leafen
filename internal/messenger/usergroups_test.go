package messenger

import (
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// A user group is made with its people and channels: they come into the
// channels, a message that names the group calls on those of them in the
// conversation, and a handle goes to one enabled group at a time; a guest
// makes none.
func TestUsergroups(t *testing.T) {
	routes, service := serverWith(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	who := func(account string) string {
		ok(t, call(t, routes, account, "team.info", nil), "team.info")
		return ok(t, call(t, routes, account, "auth.test", nil), "auth.test")["user_id"].(string)
	}
	adminID, memberID, thirdID := who(admin), who(member), who(third)
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "conversations.create")["channel"].(map[string]any)["id"].(string)
	made := ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "디자인 Team", "users": adminID + "," + memberID, "channels": plans}), "usergroups.create")["usergroup"].(map[string]any)
	id := made["id"].(string)
	if !strings.HasPrefix(id, "S") || made["handle"] != "디자인-team" || made["user_count"] != float64(2) {
		t.Fatalf("the group made: %v", made)
	}
	members := ok(t, call(t, routes, admin, "conversations.members", map[string]string{"channel": plans}), "conversations.members")["members"].([]any)
	if len(members) != 2 {
		t.Fatalf("the group's people came into its channel: %v", members)
	}
	for args, want := range map[[2]string]string{{"Other", "디자인-team"}: "handle_already_exists", {"Other", "With Space"}: "invalid_handle", {"Other", "here"}: "invalid_handle", {"", "x"}: "invalid_arguments"} {
		if answer := call(t, routes, admin, "usergroups.create", map[string]string{"name": args[0], "handle": args[1]}); answer["error"] != want {
			t.Fatalf("%v: %v, want %s", args, answer, want)
		}
	}
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "<!subteam^" + id + "> synthetic"}), "chat.postMessage")
	counts := func(account string) float64 {
		for _, one := range ok(t, call(t, routes, account, "client.counts", nil), "client.counts")["channels"].([]any) {
			if channel := one.(map[string]any); channel["id"] == plans {
				return channel["mention_count"].(float64)
			}
		}
		return -1
	}
	if got := counts(member); got != 1 {
		t.Fatalf("the group's mention counted %v for one of its people", got)
	}
	workspaces, err := service.Data().Workspaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := service.plain(t.Context(), service.Data(), workspaces[0].Org, "<!subteam^"+id+"> hi", reader{}); got != "@디자인-team hi" {
		t.Fatalf("a notice says the group as %q", got)
	}
	// Its people changed: the new one comes into its channel, the one who
	// left the group stays there.
	ok(t, call(t, routes, admin, "usergroups.users.update", map[string]string{"usergroup": id, "users": adminID + "," + thirdID}), "usergroups.users.update")
	if members := ok(t, call(t, routes, admin, "conversations.members", map[string]string{"channel": plans}), "conversations.members")["members"].([]any); len(members) != 3 {
		t.Fatalf("after the group changed: %v", members)
	}
	if counts(member) != 0 {
		t.Fatal("a group one left still calls on them")
	}
	if answer := call(t, routes, admin, "usergroups.users.update", map[string]string{"usergroup": id, "users": ""}); answer["error"] != "no_users_provided" {
		t.Fatalf("a group of no one: %v", answer)
	}
	ok(t, call(t, routes, admin, "usergroups.disable", map[string]string{"usergroup": id}), "usergroups.disable")
	if list := ok(t, call(t, routes, admin, "usergroups.list", nil), "usergroups.list")["usergroups"].([]any); len(list) != 0 {
		t.Fatalf("a disabled group is listed: %v", list)
	}
	ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Second", "handle": "디자인-team"}), "the handle is free again")
	if answer := call(t, routes, admin, "usergroups.enable", map[string]string{"usergroup": id}); answer["error"] != "handle_already_exists" {
		t.Fatalf("enabled with a handle taken since: %v", answer)
	}
	const guest = "guest00000000004"
	if err := service.Data().Write(t.Context(), func(w *store.Writer) error {
		user, err := w.Person(guest, time.Now())
		if err != nil {
			return err
		}
		if err := w.JoinOrganization(workspaces[0].Org, user.PK, "member", time.Now()); err != nil {
			return err
		}
		return w.JoinWorkspace(workspaces[0].ID, user.PK, "multi_channel_guest", time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	if answer := call(t, routes, guest, "usergroups.create", map[string]string{"name": "Guests"}); answer["error"] != "permission_denied" {
		t.Fatalf("a guest made a group: %v", answer)
	}
}
