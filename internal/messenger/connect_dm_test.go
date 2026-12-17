package messenger

import "testing"

// Direct messages with a person met in a shared channel: kept by the opener's
// server, a copy on the other's, said both ways, and found again from either.
func TestConnectDM(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	// The test servers' people share IDs; A's third person is one B never had.
	ok(t, callAt(t, atA, third, "tess@a.test", "team.info", nil), "third")
	ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.invite", map[string]string{"channel": channel,
		"users": ok(t, callAt(t, atA, third, "tess@a.test", "auth.test", nil), "who")["user_id"].(string)}), "invite third")
	hello := ok(t, callAt(t, atA, third, "tess@a.test", "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic hello from Tess"}), "third posts")["ts"].(string)
	tessOnB := ""
	eventually(t, "Tess known on B", func() bool {
		list, _ := callAt(t, atB, member, "mo@b.test", "conversations.history", map[string]string{"channel": channel})["messages"].([]any)
		for _, one := range list {
			if message := one.(map[string]any); message["ts"] == hello {
				tessOnB, _ = message["user"].(string)
			}
		}
		return tessOnB != ""
	})
	outsider := func(at, who, email string) string {
		for _, one := range ok(t, callAt(t, at, who, email, "users.list", map[string]string{"include_external": "true"}), "users")["members"].([]any) {
			if person := one.(map[string]any); person["is_external"] == true {
				return person["id"].(string)
			}
		}
		t.Fatalf("no one external at %s", at)
		return ""
	}
	moOnA := outsider(atA, third, "tess@a.test")
	dm := ok(t, callAt(t, atB, member, "mo@b.test", "conversations.open", map[string]string{"users": tessOnB}), "open on B")["channel"].(map[string]any)["id"].(string)
	said := func(at, who, email, ts string) bool {
		answer := callAt(t, at, who, email, "conversations.history", map[string]string{"channel": dm})
		list, _ := answer["messages"].([]any)
		for _, one := range list {
			if one.(map[string]any)["ts"] == ts {
				return true
			}
		}
		return false
	}
	ts := ok(t, callAt(t, atB, member, "mo@b.test", "chat.postMessage", map[string]string{"channel": dm, "text": "Synthetic hello across"}), "post on B")["ts"].(string)
	eventually(t, "the copy on A", func() bool { return said(atA, third, "tess@a.test", ts) })
	answer := ok(t, callAt(t, atA, third, "tess@a.test", "chat.postMessage", map[string]string{"channel": dm, "text": "Synthetic answer"}), "answer on A")["ts"].(string)
	eventually(t, "the answer on B", func() bool { return said(atB, member, "mo@b.test", answer) })
	if again := ok(t, callAt(t, atB, member, "mo@b.test", "conversations.open", map[string]string{"users": tessOnB}), "again on B")["channel"].(map[string]any)["id"]; again != dm {
		t.Fatalf("opened again on B: %v, not %s", again, dm)
	}
	if there := ok(t, callAt(t, atA, third, "tess@a.test", "conversations.open", map[string]string{"users": moOnA}), "open on A")["channel"].(map[string]any)["id"]; there != dm {
		t.Fatalf("opened on A: %v, not %s", there, dm)
	}
	for _, at := range [][3]string{{atA, third, "tess@a.test"}, {atB, member, "mo@b.test"}} {
		info := ok(t, callAt(t, at[0], at[1], at[2], "conversations.info", map[string]string{"channel": dm}), "info")["channel"].(map[string]any)
		if info["is_im"] != true || info["is_ext_shared"] != true {
			t.Fatalf("at %s: %v", at[0], info)
		}
	}
	// Not an invitation anyone lists.
	if invites := ok(t, callAt(t, atB, member, "mo@b.test", "conversations.listConnectInvites", nil), "invites")["invites"].([]any); len(invites) != 0 {
		t.Fatalf("listed: %v", invites)
	}
}

// Direct messages with someone of an organization not yet connected, by an
// invitation to their email: taken on their server, the same conversation on
// both, and the link spent.
func TestConnectDMInvite(t *testing.T) {
	_, _, atA, atB := twoServers(t)
	const admin, member = "admin00000000001", "member0000000002"
	for _, at := range []string{atA, atB} {
		ok(t, callAt(t, at, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		ok(t, callAt(t, at, member, "mo@b.test", "team.info", nil), "team.info")
	}
	link := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.inviteSharedDM", map[string]string{"email": "mo@b.test"}), "invite")["url"].(string)
	if got := callAt(t, atB, admin, "ada@a.test", "conversations.acceptSharedInvite", map[string]string{"link": link}); got["error"] != "email_does_not_match" {
		t.Fatalf("taken by another: %v", got)
	}
	taken := ok(t, callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": link}), "accept")
	dm := taken["channel_id"].(string)
	if taken["is_im"] != true {
		t.Fatalf("taken: %v", taken)
	}
	if got := ok(t, callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": link}), "again"); got["channel_id"] != dm {
		t.Fatalf("taken twice: %v", got)
	}
	if got := callAt(t, atB, admin, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": link}); got["ok"] == true {
		t.Fatalf("taken by another with the link: %v", got)
	}
	said := func(at, who, email, ts string) bool {
		list, _ := callAt(t, at, who, email, "conversations.history", map[string]string{"channel": dm})["messages"].([]any)
		for _, one := range list {
			if one.(map[string]any)["ts"] == ts {
				return true
			}
		}
		return false
	}
	ts := ok(t, callAt(t, atA, admin, "ada@a.test", "chat.postMessage", map[string]string{"channel": dm, "text": "Synthetic hello by invitation"}), "post on A")["ts"].(string)
	eventually(t, "on B", func() bool { return said(atB, member, "mo@b.test", ts) })
	back := ok(t, callAt(t, atB, member, "mo@b.test", "chat.postMessage", map[string]string{"channel": dm, "text": "Synthetic answer"}), "post on B")["ts"].(string)
	eventually(t, "on A", func() bool { return said(atA, admin, "ada@a.test", back) })
	for _, at := range [][3]string{{atA, admin, "ada@a.test"}, {atB, member, "mo@b.test"}} {
		info := ok(t, callAt(t, at[0], at[1], at[2], "conversations.info", map[string]string{"channel": dm}), "info")["channel"].(map[string]any)
		if info["is_im"] != true || info["is_ext_shared"] != true {
			t.Fatalf("at %s: %v", at[0], info)
		}
	}
}

// Someone of a connected organization is found by their email from one's own
// screen — unless they let no one — and not by an app's token.
func TestConnectLookup(t *testing.T) {
	atA, atB, _ := sharedPair(t)
	const member, third = "member0000000002", "third00000000003"
	ok(t, callAt(t, atA, third, "tess@a.test", "team.info", nil), "third")
	found := ok(t, callAt(t, atB, member, "mo@b.test", "users.lookupByEmail", map[string]string{"email": "tess@a.test"}), "lookup")["user"].(map[string]any)
	if found["is_external"] != true || found["id"] == "" {
		t.Fatalf("found: %v", found)
	}
	dm := ok(t, callAt(t, atB, member, "mo@b.test", "conversations.open", map[string]string{"users": found["id"].(string)}), "open")["channel"].(map[string]any)["id"].(string)
	if dm == "" {
		t.Fatal("no direct messages")
	}
	ok(t, callAt(t, atA, third, "tess@a.test", "users.prefs.set", map[string]string{"name": "connect_discoverable", "value": "nobody"}), "no one finds")
	if got := callAt(t, atB, member, "mo@b.test", "users.lookupByEmail", map[string]string{"email": "tess@a.test"}); got["error"] != "users_not_found" {
		t.Fatalf("found though hidden: %v", got)
	}
}
