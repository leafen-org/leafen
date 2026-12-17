package messenger

import "testing"

// What a workspace keeps inside it stays there: canvases and lists of shared
// channels — asked on its own server and on the host — and direct messages
// by invitation.
func TestConnectSettings(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, callAt(t, atB, admin, "ada@a.test", "admin.settings.set", map[string]string{"settings": `{"slack_connect_canvases":false,"slack_connect_dms":false}`}), "on B")
	if got := callAt(t, atB, member, "mo@b.test", "conversations.canvases.create", map[string]string{"channel_id": channel}); got["error"] != "restricted_action" {
		t.Fatalf("a canvas from B: %v", got)
	}
	if got := callAt(t, atB, member, "mo@b.test", "conversations.inviteSharedDM", map[string]string{"email": "someone@c.test"}); got["error"] != "restricted_action" {
		t.Fatalf("a DM invitation from B: %v", got)
	}
	ok(t, callAt(t, atA, admin, "ada@a.test", "admin.settings.set", map[string]string{"settings": `{"slack_connect_lists":false}`}), "on A")
	if got := callAt(t, atB, member, "mo@b.test", "slackLists.create", map[string]string{"name": "Synthetic", "channel_id": channel,
		"schema": `[{"key":"name","name":"Name","type":"text","is_primary_column":true}]`}); got["error"] != "restricted_action" {
		t.Fatalf("a list on A from B: %v", got)
	}
	// On A, its own canvas in the shared channel goes on.
	ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.canvases.create", map[string]string{"channel_id": channel}), "a canvas on A")
}

// A new channel's invitation from an organization already connected is taken
// as it comes where the workspace says so, made private as it says.
func TestConnectAutoAccept(t *testing.T) {
	atA, atB, _ := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, callAt(t, atB, admin, "ada@a.test", "admin.settings.set", map[string]string{"settings": `{"slack_connect_auto_accept":true,"slack_connect_auto_accept_private":true}`}), "on B")
	remote := ""
	for _, one := range ok(t, callAt(t, atA, admin, "ada@a.test", "users.list", map[string]string{"include_external": "true"}), "users on A")["members"].([]any) {
		if person := one.(map[string]any); person["is_external"] == true {
			remote = person["id"].(string)
		}
	}
	second := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.create", map[string]string{"name": "second-project"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.inviteShared", map[string]string{"channel": second, "user_ids": remote}), "invite by name")
	eventually(t, "the channel on B", func() bool {
		info := callAt(t, atB, member, "mo@b.test", "conversations.info", map[string]string{"channel": second})
		channel, _ := info["channel"].(map[string]any)
		return channel != nil && channel["is_member"] == true && channel["is_private"] == true
	})
}

// A workspace that shares nothing with other servers starts nothing and
// takes nothing.
func TestConnectOff(t *testing.T) {
	_, _, atA, atB := twoServers(t)
	const admin, member = "admin00000000001", "member0000000002"
	for _, at := range []string{atA, atB} {
		ok(t, callAt(t, at, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		ok(t, callAt(t, at, member, "mo@b.test", "team.info", nil), "team.info")
	}
	channel := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.create", map[string]string{"name": "partners"}), "create")["channel"].(map[string]any)["id"].(string)
	link := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test"}), "invite")["url"].(string)
	ok(t, callAt(t, atA, admin, "ada@a.test", "admin.settings.set", map[string]string{"settings": `{"slack_connect_enabled":false}`}), "off on A")
	if got := callAt(t, atA, admin, "ada@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "someone@b.test"}); got["error"] != "restricted_action" {
		t.Fatalf("an invitation from A: %v", got)
	}
	if got := callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": link}); got["error"] != "restricted_action" {
		t.Fatalf("A's invitation taken: %v", got)
	}
}
