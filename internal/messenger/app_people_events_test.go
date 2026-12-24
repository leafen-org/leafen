package messenger

import (
	"encoding/json"
	"net/http"
	"testing"
)

// listeningFor is an app installed by who that hears some events, as a bot
// with scopes or as the person who installed it with userScopes.
func listeningFor(t *testing.T, routes http.Handler, who string, scopes, events, userScopes, userEvents []string) *bolt {
	t.Helper()
	// An app that asks nothing for a bot has none, as a bot user needs a bot scope.
	features := map[string]any{}
	if len(scopes) > 0 {
		features["bot_user"] = map[string]any{"display_name": "listener"}
	}
	manifest, err := json.Marshal(map[string]any{"display_information": map[string]any{"name": "Listener"}, "features": features,
		"oauth_config": map[string]any{"scopes": map[string]any{"bot": scopes, "user": userScopes}},
		"settings":     map[string]any{"socket_mode_enabled": true, "event_subscriptions": map[string]any{"bot_events": events, "user_events": userEvents}}})
	if err != nil {
		t.Fatal(err)
	}
	app := ok(t, call(t, routes, who, "apps.manifest.create", map[string]string{"manifest": string(manifest)}), "apps.manifest.create")["app_id"].(string)
	ok(t, call(t, routes, who, "apps.install", map[string]string{"app_id": app}), "apps.install")
	own := ok(t, call(t, routes, who, "apps.tokens.create", map[string]string{"app_id": app}), "apps.tokens.create")["app_token"].(string)
	return connect(t, routes, own, func(map[string]any) any { return nil })
}

// A person's change is heard by the names an app subscribes to: user_change for
// any, user_profile_changed when their profile changed, user_status_changed
// when their status did — each under its own name, with cache_ts —; and
// dnd_updated by the person's own token alone.
func TestAppHearsPeopleChange(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	team := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")["team"].(string)
	adminID := ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["user_id"].(string)
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	read := []string{"users:read"}
	changes := listeningFor(t, routes, admin, read, []string{"user_change"}, nil, nil)
	profiles := listeningFor(t, routes, admin, read, []string{"user_profile_changed"}, nil, nil)
	statuses := listeningFor(t, routes, admin, read, []string{"user_status_changed"}, nil, nil)
	dnd := listeningFor(t, routes, admin, nil, nil, []string{"dnd:read"}, []string{"dnd_updated"})
	profileOf := func(event map[string]any) map[string]any {
		return event["user"].(map[string]any)["profile"].(map[string]any)
	}

	ok(t, call(t, routes, admin, "users.profile.set", map[string]string{"name": "display_name", "value": "Ada"}), "a name")
	ok(t, call(t, routes, admin, "users.profile.set", map[string]string{"profile": `{"status_text":"Synthetic lunch","status_emoji":":pizza:"}`}), "a status")
	ok(t, call(t, routes, admin, "admin.users.setAdmin", map[string]string{"team_id": team, "user_id": memberID}), "a role")
	ok(t, call(t, routes, admin, "users.profile.set", map[string]string{"name": "display_name", "value": "Ada Two"}), "a name again")
	// The bots of the apps installed after it changed first.
	got := changes.heard(t, "user_change")
	for got["user"].(map[string]any)["id"] != adminID {
		got = changes.heard(t, "user_change")
	}
	if profileOf(got)["display_name"] != "Ada" || got["cache_ts"] == nil {
		t.Fatalf("the first change: %v", got)
	}
	for _, want := range []string{"Ada", "Ada", "Ada Two"} {
		// The role changed no profile: after the status comes the name again.
		if got := profiles.heard(t, "user_profile_changed"); profileOf(got)["display_name"] != want || got["cache_ts"] == nil || got["_also"] != nil {
			t.Fatalf("a profile changed, %q wanted: %v", want, got)
		}
	}
	if got := statuses.heard(t, "user_status_changed"); profileOf(got)["status_text"] != "Synthetic lunch" || got["user"].(map[string]any)["id"] != adminID {
		t.Fatalf("the status changed: %v", got)
	}

	// The member's Do Not Disturb is theirs: the admin's token hears the admin's.
	ok(t, call(t, routes, member, "dnd.setSnooze", map[string]string{"num_minutes": "5"}), "the member snoozes")
	ok(t, call(t, routes, admin, "dnd.setSnooze", map[string]string{"num_minutes": "5"}), "the admin snoozes")
	if got := dnd.heard(t, "dnd_updated"); got["user"] != adminID || got["_self"] != nil {
		t.Fatalf("dnd_updated: %v", got)
	}
}
