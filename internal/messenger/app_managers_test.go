package messenger

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const managerManifest = `{
	"display_information": {"name": "Manager"},
	"features": {"bot_user": {"display_name": "manager"}},
	"oauth_config": {"scopes": {"bot": ["app_configurations:read", "app_configurations:write"], "user": ["app_configurations:write"]}},
	"settings": {"socket_mode_enabled": true, "event_subscriptions": {"bot_events": ["managed_app_deleted"]}}}`

// A manager app takes up an app its person owns, exports and deletes it with
// its bot's token, hearing managed_app_deleted; one it doesn't manage is
// none of its, and only the first manager takes one up again.
func TestManagerApps(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	manager := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": managerManifest}), "create the manager")["app_id"].(string)
	given := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": manager}), "install the manager")
	bot, person := given["bot_token"].(string), given["user_token"].(string)
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": manager}), "own token")["app_token"].(string)
	listening := connect(t, routes, own, func(map[string]any) any { return nil })
	target, _, _ := installedBot(t, routes, admin)
	other := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": twoPlacesManifest}), "another app")["app_id"].(string)
	if got := asToken(t, routes, bot, "apps.connectManager", map[string]any{"app_id": target}); got["error"] != "not_allowed_token_type" {
		t.Fatalf("taken up by a bot: %v", got)
	}
	if got := asToken(t, routes, person, "apps.connectManager", map[string]any{"app_id": manager}); got["error"] != "app_not_eligible" {
		t.Fatalf("itself: %v", got)
	}
	ok(t, asToken(t, routes, person, "apps.connectManager", map[string]any{"app_id": target}), "take it up")
	if got := asToken(t, routes, person, "apps.connectManager", map[string]any{"app_id": target}); got["error"] != "app_already_managed" {
		t.Fatalf("twice: %v", got)
	}
	ok(t, asToken(t, routes, bot, "apps.manifest.export", map[string]any{"app_id": target}), "export it")
	if got := asToken(t, routes, bot, "apps.manifest.export", map[string]any{"app_id": other}); got["error"] != "no_permission" {
		t.Fatalf("one it doesn't manage: %v", got)
	}
	ok(t, asToken(t, routes, bot, "apps.disconnectManager", map[string]any{"app_id": target}), "let it go")
	if got := asToken(t, routes, bot, "apps.disconnectManager", map[string]any{"app_id": target}); got["error"] != "app_not_managed" {
		t.Fatalf("let go twice: %v", got)
	}
	ok(t, asToken(t, routes, person, "apps.connectManager", map[string]any{"app_id": target}), "take it up again")
	ok(t, asToken(t, routes, bot, "apps.manifest.delete", map[string]any{"app_id": target}), "delete it")
	if event := listening.next(t, "events_api")["event"].(map[string]any); event["type"] != "managed_app_deleted" || event["app_id"] != target {
		t.Fatalf("told: %v", event)
	}
}

// A manager installs an app it manages (its person's token first — a bot's
// only installs again) and takes it out of a workspace.
func TestManagedInstall(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	manifest := `{"display_information":{"name":"Installer"},"features":{"bot_user":{"display_name":"installer"}},
		"oauth_config":{"scopes":{"bot":["app_configurations:write","managed_apps:install"],"user":["app_configurations:write","managed_apps:install"]}}}`
	manager := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "create the manager")["app_id"].(string)
	given := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": manager}), "install the manager")
	bot, person := given["bot_token"].(string), given["user_token"].(string)
	target := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": twoPlacesManifest}), "an app")["app_id"].(string)
	ok(t, asToken(t, routes, person, "apps.connectManager", map[string]any{"app_id": target}), "take it up")
	if got := asToken(t, routes, bot, "apps.managedInstall", map[string]any{"app_id": target}); got["error"] != "bot_can_only_reinstall" {
		t.Fatalf("a bot's first install: %v", got)
	}
	if got := asToken(t, routes, person, "apps.managedInstall", map[string]any{"app_id": target, "bot_scopes": []string{"chat:write"}}); got["error"] != "scopes_exceed_app_config" {
		t.Fatalf("more than it asks: %v", got)
	}
	installed := ok(t, asToken(t, routes, person, "apps.managedInstall", map[string]any{"app_id": target}), "install it")
	token, _ := installed["api_access_tokens"].(map[string]any)["bot_access_token"].(string)
	if token == "" || installed["app_id"] != target {
		t.Fatalf("installed: %v", installed)
	}
	ok(t, asToken(t, routes, token, "auth.test", nil), "its bot works")
	ok(t, asToken(t, routes, bot, "apps.managedInstall", map[string]any{"app_id": target}), "install it again by the bot")
	team := ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["team_id"].(string)
	ok(t, asToken(t, routes, bot, "apps.managed.teamAccess.revoke", map[string]any{"app_id": target, "team_ids": []string{team}}), "take it out")
	if got := asToken(t, routes, token, "auth.test", nil); got["ok"] == true {
		t.Fatalf("its bot after it is out: %v", got)
	}
}

// Who may use an app its manager set: once; one outside finds it not there.
func TestManagedPermissions(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	manager := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": managerManifest}), "create the manager")["app_id"].(string)
	given := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": manager}), "install the manager")
	bot, person := given["bot_token"].(string), given["user_token"].(string)
	target, _, _ := installedBot(t, routes, admin)
	ok(t, asToken(t, routes, person, "apps.connectManager", map[string]any{"app_id": target}), "take it up")
	if got := asToken(t, routes, bot, "apps.managed.permissions.set", map[string]any{"app_id": target, "permissions": "specific_users"}); got["error"] != "named_entities_required" {
		t.Fatalf("nobody named: %v", got)
	}
	ok(t, asToken(t, routes, bot, "apps.managed.permissions.set", map[string]any{"app_id": target, "permissions": "specific_users", "user_ids": []string{ids[member]}}), "set")
	ok(t, asToken(t, routes, bot, "apps.managed.permissions.set", map[string]any{"app_id": target, "permissions": "specific_users", "user_ids": []string{ids[member]}}), "the same again")
	if got := asToken(t, routes, bot, "apps.managed.permissions.set", map[string]any{"app_id": target, "permissions": "everyone"}); got["error"] != "acl_already_set" {
		t.Fatalf("changed: %v", got)
	}
	if got := call(t, routes, admin, "apps.home.open", map[string]string{"app_id": target, "tab": "home"}); got["error"] != "app_not_installed" {
		t.Fatalf("one outside: %v", got)
	}
	ok(t, call(t, routes, member, "apps.home.open", map[string]string{"app_id": target, "tab": "home"}), "one named")
}

// Short token rotation: every token here is long, as Slack answers one.
func TestShortTokenRotation(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	app, token, _ := installedBot(t, routes, admin)
	about := ok(t, call(t, routes, admin, "apps.info", map[string]string{"app_id": app}), "info")["app"].(map[string]any)["credentials"].(map[string]any)
	client, secret := about["client_id"].(string), about["client_secret"].(string)
	for args, want := range map[[2]string]string{{"nobody", "x"}: "invalid_client_id", {client, "wrong"}: "bad_client_secret", {client, secret}: "token_too_long"} {
		if got := asToken(t, routes, token, "oauth.v2.beginShortTokenRotation", map[string]any{"client_id": args[0], "client_secret": args[1]}); got["error"] != want {
			t.Fatalf("%v: %v", args, got)
		}
	}
	if got := asToken(t, routes, token, "oauth.v2.completeShortTokenRotation", map[string]any{"client_id": client, "client_secret": secret, "new_token": "xoxb-2"}); got["error"] != "rotation_not_found" {
		t.Fatalf("completed: %v", got)
	}
}

// Token rotation: a rotating app's tokens expire and are refreshed, each
// refresh token once; a long-lived token is exchanged once, and let go at its
// first refresh.
func TestTokenRotation(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	app, legacy, _ := installedBot(t, routes, admin)
	about := ok(t, call(t, routes, admin, "apps.info", map[string]string{"app_id": app}), "info")["app"].(map[string]any)["credentials"].(map[string]any)
	client, secret := about["client_id"].(string), about["client_secret"].(string)
	credentials := map[string]any{"client_id": client, "client_secret": secret}
	if got := asToken(t, routes, legacy, "oauth.v2.exchange", credentials); got["error"] != "token_rotation_not_enabled" {
		t.Fatalf("not rotating: %v", got)
	}
	rotating := strings.Replace(botManifest, "  socket_mode_enabled: true", "  socket_mode_enabled: true\n  token_rotation_enabled: true", 1)
	ok(t, call(t, routes, admin, "apps.manifest.update", map[string]string{"app_id": app, "manifest": rotating}), "turn rotation on")
	exchanged := ok(t, asToken(t, routes, legacy, "oauth.v2.exchange", credentials), "exchange")
	access, refresh := exchanged["access_token"].(string), exchanged["refresh_token"].(string)
	if !strings.HasPrefix(access, "xoxe.xoxb-") || !strings.HasPrefix(refresh, "xoxe-1-") || exchanged["expires_in"] != float64(43200) {
		t.Fatalf("exchanged: %v", exchanged)
	}
	if got := asToken(t, routes, legacy, "oauth.v2.exchange", credentials); got["error"] != "token_already_exchanged" {
		t.Fatalf("twice: %v", got)
	}
	ok(t, asToken(t, routes, access, "auth.test", nil), "the rotating token works")
	ok(t, asToken(t, routes, legacy, "auth.test", nil), "the long-lived one still, until the first refresh")
	refreshing := map[string]string{"client_id": client, "client_secret": secret, "grant_type": "refresh_token", "refresh_token": refresh}
	next := ok(t, call(t, routes, "", "oauth.v2.access", refreshing), "refresh")
	if next["access_token"] == access || next["refresh_token"] == refresh || next["token_type"] != "bot" {
		t.Fatalf("refreshed: %v", next)
	}
	if got := call(t, routes, "", "oauth.v2.access", refreshing); got["error"] != "invalid_refresh_token" {
		t.Fatalf("a refresh token twice: %v", got)
	}
	if got := asToken(t, routes, legacy, "auth.test", nil); got["error"] != "token_revoked" {
		t.Fatalf("the long-lived token after the first refresh: %v", got)
	}
	// A refresh token calls as nobody, and is refreshed by its app alone,
	// whichever method it comes by; given up with its access token.
	last := next["refresh_token"].(string)
	if got := asToken(t, routes, last, "auth.test", nil); got["error"] != "invalid_auth" {
		t.Fatalf("calling with a refresh token: %v", got)
	}
	for method, want := range map[string]string{"openid.connect.token": "invalid_client", "oauth.v2.user.access": "bad_client_secret"} {
		if got := call(t, routes, "", method, map[string]string{"client_id": client, "grant_type": "refresh_token", "refresh_token": last}); got["error"] != want {
			t.Fatalf("%s without the secret: %v", method, got)
		}
	}
	if got := ok(t, asToken(t, routes, next["access_token"].(string), "auth.revoke", nil), "revoke"); got["revoked"] != true {
		t.Fatalf("revoked: %v", got)
	}
	refreshing["refresh_token"] = last
	if got := call(t, routes, "", "oauth.v2.access", refreshing); got["error"] != "invalid_refresh_token" {
		t.Fatalf("refreshed after it was given up: %v", got)
	}
}

// A person-scopes-only app trades its code for the person's token: as a
// public client by PKCE, or with its secret.
func TestUserAccess(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	manifest := `{"display_information":{"name":"Editor plug-in"},"oauth_config":{"redirect_urls":["https://app.test/back"],"scopes":{"user":["search:read"]}}}`
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
	about := ok(t, call(t, routes, admin, "apps.info", map[string]string{"app_id": app}), "info")["app"].(map[string]any)["credentials"].(map[string]any)
	client, secret := about["client_id"].(string), about["client_secret"].(string)
	verifier := "synthetic-verifier-of-enough-length-0123456789"
	sum := sha256.Sum256([]byte(verifier))
	allow := func(challenge string) string {
		asks := map[string]string{"client_id": client, "user_scope": "search:read", "redirect_uri": "https://app.test/back"}
		if challenge != "" {
			asks["code_challenge"], asks["code_challenge_method"] = challenge, "S256"
		}
		back, err := url.Parse(ok(t, call(t, routes, member, "oauth.v2.allow", asks), "allow")["redirect"].(string))
		if err != nil {
			t.Fatal(err)
		}
		return back.Query().Get("code")
	}
	code := allow(base64.RawURLEncoding.EncodeToString(sum[:]))
	if got := call(t, routes, "", "oauth.v2.user.access", map[string]string{"client_id": client, "code": code, "code_verifier": "wrong"}); got["error"] != "invalid_code_verifier" {
		t.Fatalf("a wrong verifier: %v", got)
	}
	code = allow(base64.RawURLEncoding.EncodeToString(sum[:]))
	given := ok(t, call(t, routes, "", "oauth.v2.user.access", map[string]string{"client_id": client, "code": code, "code_verifier": verifier}), "trade by PKCE")
	if !strings.HasPrefix(given["access_token"].(string), "xoxp-") || given["token_type"] != "Bearer" || given["user_id"] == nil {
		t.Fatalf("the token: %v", given)
	}
	if got := call(t, routes, "", "oauth.v2.user.access", map[string]string{"client_id": client, "code": allow("")}); got["error"] != "bad_client_secret" {
		t.Fatalf("no secret and no PKCE: %v", got)
	}
	ok(t, call(t, routes, "", "oauth.v2.user.access", map[string]string{"client_id": client, "client_secret": secret, "code": allow("")}), "trade with the secret")
}

// Sign in with Slack: the person's yes for openid, email and profile; the
// code traded for a token and an id_token signed by the key the keys address
// serves; the person read back with userInfo.
func TestSignInWithSlack(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	manifest := `{"display_information":{"name":"Synthetic Site"},"oauth_config":{"redirect_urls":["https://site.test/back"],"scopes":{"user":["openid","email","profile"]}}}`
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
	about := ok(t, call(t, routes, admin, "apps.info", map[string]string{"app_id": app}), "info")["app"].(map[string]any)["credentials"].(map[string]any)
	client, secret := about["client_id"].(string), about["client_secret"].(string)
	asks := map[string]string{"response_type": "code", "scope": "openid email profile", "client_id": client, "redirect_uri": "https://site.test/back", "state": "s", "nonce": "n1"}
	back, err := url.Parse(ok(t, call(t, routes, member, "oauth.v2.allow", asks), "allow")["redirect"].(string))
	if err != nil {
		t.Fatal(err)
	}
	given := ok(t, call(t, routes, "", "openid.connect.token", map[string]string{"client_id": client, "client_secret": secret, "code": back.Query().Get("code"), "redirect_uri": "https://site.test/back"}), "token")
	parts := strings.Split(given["id_token"].(string), ".")
	if len(parts) != 3 {
		t.Fatalf("id_token: %v", given)
	}
	body, _ := base64.RawURLEncoding.DecodeString(parts[1])
	claims := map[string]any{}
	_ = json.Unmarshal(body, &claims)
	if claims["sub"] != ids[member] || claims["aud"] != client || claims["nonce"] != "n1" || claims["https://slack.com/user_id"] != ids[member] {
		t.Fatalf("claims: %v", claims)
	}
	status, _, keys := raw(t, routes, http.MethodGet, "/messenger/openid/connect/keys", "")
	if status != http.StatusOK || !strings.Contains(keys, `"RS256"`) {
		t.Fatalf("keys: %d %s", status, keys)
	}
	info := ok(t, asToken(t, routes, given["access_token"].(string), "openid.connect.userInfo", nil), "userInfo")
	if info["sub"] != ids[member] || info["name"] == nil {
		t.Fatalf("userInfo: %v", info)
	}
	if got := call(t, routes, "", "openid.connect.token", map[string]string{"client_id": client, "client_secret": secret, "code": back.Query().Get("code")}); got["error"] != "invalid_grant" {
		t.Fatalf("a code twice: %v", got)
	}
}

// Administrators set who may use an app and where: one kept out finds it not
// there; a channel kept out takes none of its commands.
func TestAdminAppPermissions(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "deploys")
	other := channelOf(t, routes, admin, "elsewhere")
	app, _, _ := installedBot(t, routes, admin)
	if got := call(t, routes, member, "admin.apps.permissions.set", map[string]string{"app_id": app, "permission_type": "no_one"}); got["ok"] == true {
		t.Fatalf("a member set it: %v", got)
	}
	if list := ok(t, call(t, routes, admin, "admin.apps.permissions.list", map[string]string{"app_id": app}), "list"); list["permission_type"] != "everyone" {
		t.Fatalf("by default: %v", list)
	}
	ok(t, call(t, routes, admin, "admin.apps.permissions.set", map[string]string{"app_id": app, "permission_type": "named_entities", "user_ids": ids[admin],
		"channel_restriction_mode": "specific_channels", "channel_ids": channel}), "set")
	if got := call(t, routes, member, "apps.home.open", map[string]string{"app_id": app, "tab": "home"}); got["error"] != "app_not_installed" {
		t.Fatalf("one kept out: %v", got)
	}
	ok(t, call(t, routes, admin, "apps.home.open", map[string]string{"app_id": app, "tab": "home"}), "one let in")
	if got := call(t, routes, admin, "apps.commands.run", map[string]string{"channel": other, "command": "/deploy", "text": "x"}); got["error"] != "restricted_action" {
		t.Fatalf("a channel kept out: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.apps.permissions.add", map[string]string{"app_id": app, "user_ids": ids[member]}), "add")
	ok(t, call(t, routes, member, "apps.home.open", map[string]string{"app_id": app, "tab": "home"}), "one added")
	list := ok(t, call(t, routes, admin, "admin.apps.permissions.list", map[string]string{"app_id": app}), "list")
	if users := list["user_ids"].([]any); len(users) != 2 || list["channel_restriction_mode"] != "specific_channels" {
		t.Fatalf("listed: %v", list)
	}
}

// An app's connector setup: looked up and set; no_preview keeps its unfurls out.
func TestAdminAppConfig(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	app, _, _ := installedBot(t, routes, admin)
	if got := call(t, routes, admin, "admin.apps.config.lookup", nil); got["error"] != "missing_args" {
		t.Fatalf("nothing asked: %v", got)
	}
	if got := call(t, routes, admin, "admin.apps.config.set", map[string]string{"app_id": app, "workflow_auth_strategy": "anyone"}); got["error"] != "invalid_workflow_auth_strategy" {
		t.Fatalf("a strategy of none: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.apps.config.set", map[string]string{"app_id": app, "workflow_auth_strategy": "end_user_only", "rich_link_preview_type": "no_preview",
		"domain_restrictions": `{"urls":["corp.test"],"emails":["corp.test"]}`}), "set")
	configs := ok(t, call(t, routes, admin, "admin.apps.config.lookup", map[string]string{"app_ids": app}), "lookup")["configs"].([]any)
	if len(configs) != 1 || configs[0].(map[string]any)["rich_link_preview_type"] != "no_preview" || configs[0].(map[string]any)["workflow_auth_strategy"] != "end_user_only" {
		t.Fatalf("configs: %v", configs)
	}
}

// A manager's token installs an app as its person could themselves: in
// their workspaces, and as each one's rule for apps says.
func TestManagedInstallIsAnInstall(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	manifest := `{"display_information":{"name":"Installer"},"features":{"bot_user":{"display_name":"installer"}},
		"oauth_config":{"scopes":{"bot":["app_configurations:write","managed_apps:install"],"user":["app_configurations:write","managed_apps:install"]}}}`
	manager := ok(t, call(t, routes, member, "apps.manifest.create", map[string]string{"manifest": manifest}), "create the manager")["app_id"].(string)
	person := ok(t, call(t, routes, member, "apps.install", map[string]string{"app_id": manager}), "install the manager")["user_token"].(string)
	target := ok(t, call(t, routes, member, "apps.manifest.create", map[string]string{"manifest": twoPlacesManifest}), "an app")["app_id"].(string)
	ok(t, asToken(t, routes, person, "apps.connectManager", map[string]any{"app_id": target}), "take it up")
	second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second", "team_discoverability": "closed"}), "second")["team"].(string)
	if got := asToken(t, routes, person, "apps.managedInstall", map[string]any{"app_id": target, "team_ids": []string{second}}); got["error"] != "restricted_action" {
		t.Fatalf("installed where its person isn't: %v", got)
	}
	if got := asToken(t, routes, person, "apps.managed.teamAccess.revoke", map[string]any{"app_id": target, "team_ids": []string{second}}); got["ok"] != true {
		t.Fatalf("taken out of where it isn't: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"apps":"admins"}`}), "rules")
	if got := asToken(t, routes, person, "apps.managedInstall", map[string]any{"app_id": target}); got["error"] != "app_approval_required" {
		t.Fatalf("installed past the administrators: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"apps":"all"}`}), "rules")
	ok(t, asToken(t, routes, person, "apps.managedInstall", map[string]any{"app_id": target}), "install it")
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"apps":"admins"}`}), "rules")
	ok(t, asToken(t, routes, person, "apps.managedInstall", map[string]any{"app_id": target}), "again for the same")
}
