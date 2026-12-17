package messenger

import (
	"testing"

	"leafen.org/leafen/internal/account"
)

// TestStandings says who is one of the messenger's people, who its guest
// and who neither, and that its version changes as they do and not else.
func TestStandings(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans := channelOf(t, routes, admin, "plans")
	standings := service.Standings()
	version := func() string {
		t.Helper()
		now, err := standings.Version(t.Context())
		if err != nil || now == "" {
			t.Fatalf("the version: %q %v", now, err)
		}
		return now
	}
	stands := func(want map[string]account.Standing) {
		t.Helper()
		got, err := standings.Of(t.Context(), []string{admin, member, third, "nobody0000000004"})
		if err != nil || len(got) != len(want) {
			t.Fatalf("how they stand: %v %v, not %v", got, err, want)
		}
		for id, standing := range want {
			if got[id] != standing {
				t.Fatalf("%s: %q, not %q", id, got[id], standing)
			}
		}
	}
	stands(map[string]account.Standing{admin: account.StandsAsMember, member: account.StandsAsMember, third: account.StandsAsMember})
	first := version()
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": channelOf(t, routes, member, "other"), "text": "Hi"}), "post")
	if version() != first {
		t.Fatal("a message changed the version")
	}
	ok(t, call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": ids[third], "channel_ids": plans}), "a guest")
	stands(map[string]account.Standing{admin: account.StandsAsMember, member: account.StandsAsMember, third: account.StandsAsGuest})
	second := version()
	ok(t, call(t, routes, admin, "admin.users.remove", map[string]string{"user_id": ids[member]}), "one leaves")
	stands(map[string]account.Standing{admin: account.StandsAsMember, third: account.StandsAsGuest})
	if third := version(); first == second || second == third {
		t.Fatalf("the versions: %s %s %s", first, second, third)
	}
}
