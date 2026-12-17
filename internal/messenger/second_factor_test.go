package messenger

import (
	"context"
	"testing"

	"leafen.org/leafen/internal/account"
)

// A workspace that asks everyone for a second factor, as Slack's
// two-factor requirement: the administrator who turns it on has one (one
// without is refused), and then a member without one is kept out of every
// method until they have it — the server's word counts at once.
func TestSecondFactorRequired(t *testing.T) {
	const admin, member = "admin00000000001", "member0000000002"
	factored := map[string]bool{admin: false}
	routes, _ := serverChecked(t, func(checks *account.Checks) {
		checks.SecondFactor = func(_ context.Context, id string) (bool, error) { return factored[id], nil }
	})
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	if got := call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"second_factor":true}`}); got["error"] != "two_factor_setup_required" {
		t.Fatalf("turning it on without a second factor of one's own: %v", got)
	}
	factored[admin] = true
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"second_factor":true}`}), "turn it on")
	if got := call(t, routes, member, "conversations.list", nil); got["error"] != "two_factor_setup_required" {
		t.Fatalf("a member without a second factor: %v", got)
	}
	// Nor a live line: it would carry what every method now refuses.
	if got := call(t, routes, member, "rtm.connect", nil); got["error"] != "two_factor_setup_required" {
		t.Fatalf("a live line without a second factor: %v", got)
	}
	ok(t, call(t, routes, admin, "conversations.list", nil), "the admin with one")
	factored[member] = true
	ok(t, call(t, routes, member, "conversations.list", nil), "the member once they have one")
}
