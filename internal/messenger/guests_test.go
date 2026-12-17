package messenger

import (
	"slices"
	"strings"
	"testing"
)

// TestGuestRuleDecidesEveryMethod has every method that changes something
// decided for guests in the one place (guests.go), and each name there a
// method, or the beginning of some.
func TestGuestRuleDecidesEveryMethod(t *testing.T) {
	_, service := serverWith(t)
	known := service.web.api.Names()
	for _, name := range known {
		if reads, _ := service.web.api.Effect(name); !reads {
			if _, named := guestRefusal(name, false); !guestsMayNow[name] && guestRules[name] == nil && !named {
				t.Errorf("%s: no word on whether a guest may call it", name)
			}
		}
	}
	names := []string{}
	for name := range guestsMayNow {
		names = append(names, name)
	}
	for name := range guestRules {
		names = append(names, name)
	}
	for _, listed := range guestsNot {
		names = append(names, strings.Fields(listed)...)
	}
	for _, name := range names {
		if !slices.ContainsFunc(known, func(one string) bool {
			return one == name || strings.HasSuffix(name, ".") && strings.HasPrefix(one, name)
		}) {
			t.Errorf("%s is no method", name)
		}
	}
}

// TestGuestKeptToTheirChannels holds a guest to what Slack's are: they make
// no public channel, and a private one only as a guest of many while the
// workspace's owners let them, and add nobody to a public one; a guest of
// many channels adds people to a private one they are in and leaves it,
// one of one does neither; direct messages go only to who shares a channel
// with them, a group's only from a guest of many; an app acting for a guest
// and their configuration token are the guest; a member does all of it.
func TestGuestKeptToTheirChannels(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans := channelOf(t, routes, admin, "plans")
	secret := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "secret", "is_private": "true"}), "private")["channel"].(map[string]any)["id"].(string)
	for _, who := range []string{member, third} {
		ok(t, call(t, routes, who, "conversations.join", map[string]string{"channel": plans}), "join")
	}
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": secret, "users": ids[third]}), "invite")
	configToken := ok(t, call(t, routes, third, "apps.configTokens.create", nil), "a configuration token before")["token"].(string)
	ok(t, call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": ids[third], "channel_ids": secret}), "a guest of some channels")

	refused := func(who, method string, args map[string]string, want string) {
		t.Helper()
		if got := call(t, routes, who, method, args); got["error"] != want {
			t.Fatalf("%s by %s: %v, not %s", method, who, got, want)
		}
	}
	refused(third, "conversations.create", map[string]string{"name": "guest-made"}, "restricted_action")
	// A private one a guest of many makes, as Slack's account types begin,
	// until the owners say otherwise.
	ok(t, call(t, routes, third, "conversations.create", map[string]string{"name": "guest-private", "is_private": "true"}), "a guest of many makes a private channel")
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"guests_create_private_channels":false}`}), "the owners say no")
	refused(third, "conversations.create", map[string]string{"name": "guest-private-2", "is_private": "true"}, "restricted_action")
	refused(third+"@app:test.notes!", "conversations.create", map[string]string{"name": "guest-app"}, "restricted_action")
	if got := asToken(t, routes, configToken, "apps.manifest.create", map[string]any{"manifest": `{"display_information":{"name":"Guest Made"}}`}); got["error"] != "user_is_restricted" {
		t.Fatalf("an app made by a guest's configuration token: %v", got)
	}
	refused(third, "conversations.rename", map[string]string{"channel": secret, "name": "renamed"}, "not_authorized")
	refused(third, "conversations.setTopic", map[string]string{"channel": secret, "topic": "x"}, "user_is_restricted")
	refused(third, "conversations.join", map[string]string{"channel": plans}, "user_is_restricted")
	refused(third, "usergroups.create", map[string]string{"name": "Guests"}, "permission_denied")
	refused(third, "users.invites.send", map[string]string{"emails": "x@example.com"}, "user_is_restricted")
	refused(third, "users.invites.list", nil, "user_is_restricted")
	refused(third, "reminders.add", map[string]string{"channel": secret, "text": "x", "time": "in 5 minutes"}, "cannot_add_others")
	// Who shares no channel with them they don't write to.
	refused(third, "conversations.open", map[string]string{"users": ids[member]}, "user_not_visible")
	ok(t, call(t, routes, third, "conversations.open", map[string]string{"users": ids[admin]}), "a direct message with one in their channel")
	ok(t, call(t, routes, third, "conversations.invite", map[string]string{"channel": secret, "users": ids[member]}), "a guest of many adds to a private channel")
	ok(t, call(t, routes, third, "conversations.open", map[string]string{"users": ids[admin] + "," + ids[member]}), "a group's direct message")
	ok(t, call(t, routes, third, "chat.postMessage", map[string]string{"channel": secret, "text": "hello"}), "a guest writes in their channel")

	ok(t, call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": ids[third], "channel_ids": secret, "is_ultra_restricted": "true"}), "a guest of one channel")
	refused(third, "conversations.open", map[string]string{"users": ids[admin] + "," + ids[member]}, "restricted_action")
	refused(third, "conversations.invite", map[string]string{"channel": secret, "users": ids[admin]}, "user_is_restricted")
	refused(third, "conversations.leave", map[string]string{"channel": secret}, "user_is_restricted")
	ok(t, call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": ids[third], "channel_ids": secret}), "a guest of some channels again")
	ok(t, call(t, routes, third, "conversations.leave", map[string]string{"channel": secret}), "a guest of many leaves a private channel")

	// A member, as before.
	made := ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "member-made"}), "a member makes a channel")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.invite", map[string]string{"channel": made, "users": ids[admin]}), "a member adds someone")
	ok(t, call(t, routes, member, "conversations.setTopic", map[string]string{"channel": made, "topic": "Ours"}), "a member sets the topic")
}
