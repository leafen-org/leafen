package messenger

import (
	"strings"
	"testing"
)

// A person's app configuration token calls apps.manifest.* and nothing
// else; its refresh token trades for a new pair, ending the old.
func TestConfigTokens(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin = "admin00000000001"
	made := ok(t, call(t, routes, admin, "apps.configTokens.create", nil), "create")
	token, refresh := made["token"].(string), made["refresh_token"].(string)
	if !strings.HasPrefix(token, "xoxe.xoxp-1-") || !strings.HasPrefix(refresh, "xoxe-1-") || made["user_id"] != ids[admin] {
		t.Fatalf("made: %v", made)
	}
	manifest := `{"display_information":{"name":"Synthetic Configured"}}`
	ok(t, asToken(t, routes, token, "apps.manifest.create", map[string]any{"manifest": manifest}), "a manifest by the token")
	if got := asToken(t, routes, token, "chat.postMessage", map[string]any{"channel": "C1", "text": "x"}); got["error"] != "not_allowed_token_type" {
		t.Fatalf("posting with it: %v", got)
	}
	if got := asToken(t, routes, refresh, "auth.test", nil); got["ok"] == true {
		t.Fatalf("the refresh token calling: %v", got)
	}
	again := ok(t, call(t, routes, "", "tooling.tokens.rotate", map[string]string{"refresh_token": refresh}), "rotate")
	if again["token"] == token {
		t.Fatalf("the same token: %v", again)
	}
	if got := asToken(t, routes, token, "apps.manifest.validate", map[string]any{"manifest": manifest}); got["error"] != "token_revoked" {
		t.Fatalf("the old token: %v", got)
	}
	if got := call(t, routes, "", "tooling.tokens.rotate", map[string]string{"refresh_token": refresh}); got["error"] != "invalid_refresh_token" {
		t.Fatalf("an old refresh token: %v", got)
	}
}
