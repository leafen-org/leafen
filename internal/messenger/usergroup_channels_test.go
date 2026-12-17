package messenger

import (
	"strings"
	"testing"
)

// A group brings people into its channels as they come and as channels are
// given it — not again whenever it changes: who left one of its channels
// stays out of it when the group is renamed, turned off and on, or someone
// else leaves the group.
func TestUsergroupChannelsOnce(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	alerts, news := channelOf(t, routes, admin, "dev-alerts"), channelOf(t, routes, admin, "dev-news")
	group := ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Dev", "handle": "dev", "users": ids[admin] + "," + ids[member], "channels": alerts}), "create")["usergroup"].(map[string]any)["id"].(string)
	in := func(who, channel string) bool {
		for _, one := range ok(t, call(t, routes, admin, "conversations.members", map[string]string{"channel": channel}), "members")["members"].([]any) {
			if one == ids[who] {
				return true
			}
		}
		return false
	}
	if !in(member, alerts) {
		t.Fatal("a group's people come into its channel")
	}
	ok(t, call(t, routes, member, "conversations.leave", map[string]string{"channel": alerts}), "leave")
	ok(t, call(t, routes, admin, "usergroups.update", map[string]string{"usergroup": group, "description": "Builds"}), "described")
	ok(t, call(t, routes, admin, "usergroups.disable", map[string]string{"usergroup": group}), "off")
	ok(t, call(t, routes, admin, "usergroups.enable", map[string]string{"usergroup": group}), "on")
	ok(t, call(t, routes, admin, "usergroups.users.update", map[string]string{"usergroup": group, "users": ids[admin] + "," + ids[member] + "," + ids[third]}), "one more")
	if in(member, alerts) {
		t.Fatal("who left is brought back")
	}
	if !in(third, alerts) {
		t.Fatal("who came isn't brought in")
	}
	ok(t, call(t, routes, admin, "usergroups.update", map[string]string{"usergroup": group, "channels": strings.Join([]string{alerts, news}, ",")}), "another channel")
	if !in(member, news) || in(member, alerts) {
		t.Fatal("a channel given brings everyone into it alone")
	}
}
