package messenger

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// The Settings tab, kept as an administrator saves it: names, emails and
// pronouns show as it says (team.prefs.get, team.preferences.list); a member
// who set no do-not-disturb hours of their own takes the workspace's; join
// and leave lines are kept to a small public channel and a private one while
// it shows them not; the domain changes under its rule, and the address by
// it (and by the old one) leads to the workspace.
func TestWorkspaceSettings(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	team := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["team_id"].(string)

	if got := call(t, routes, member, "admin.settings.set", map[string]string{"settings": `{"display_real_names":true}`}); got["error"] != "not_an_admin" {
		t.Fatalf("a member changed the settings: %v", got)
	}
	if got := call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"display_email_addresses":"some"}`}); got["error"] != "invalid_arguments" {
		t.Fatalf("an unknown email display was kept: %v", got)
	}
	if got := call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"dnd_start_hour":"18:15"}`}); got["error"] != "invalid_arguments" {
		t.Fatalf("a quarter hour was kept: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"display_real_names":true,"allow_display_pronouns":true,
		"display_email_addresses":"none","custom_username_policy":"  Your first name  ","dnd_start_hour":"20:00","dnd_end_hour":"07:30"}`}), "admin.settings.set")
	prefs := ok(t, call(t, routes, member, "team.prefs.get", nil), "team.prefs.get")["prefs"].(map[string]any)
	if prefs["display_real_names"] != true || prefs["allow_display_pronouns"] != true || prefs["display_email_addresses"] != "none" || prefs["custom_username_policy"] != "Your first name" {
		t.Fatalf("the members don't read the settings: %v", prefs)
	}
	if got := ok(t, call(t, routes, member, "team.preferences.list", nil), "team.preferences.list"); got["display_real_names"] != true {
		t.Fatalf("team.preferences.list: %v", got)
	}
	mine := ok(t, call(t, routes, member, "users.prefs.get", nil), "users.prefs.get")["prefs"].(map[string]any)
	if mine["dnd_start_hour"] != "20:00" || mine["dnd_end_hour"] != "07:30" {
		t.Fatalf("a member who set none doesn't take the workspace's hours: %v", mine)
	}
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "dnd_start_hour", "value": "22:00"}), "users.prefs.set")
	if mine := ok(t, call(t, routes, member, "users.prefs.get", nil), "users.prefs.get")["prefs"].(map[string]any); mine["dnd_start_hour"] != "22:00" {
		t.Fatalf("a member's own hour gave way to the workspace's: %v", mine)
	}

	// Join and leave lines: a small public channel says a join, not a leave;
	// a private one says both.
	lines := func(channel string) []string {
		var said []string
		for _, raw := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
			if subtype, _ := raw.(map[string]any)["subtype"].(string); subtype == "channel_join" || subtype == "channel_leave" {
				said = append(said, subtype)
			}
		}
		return said
	}
	open := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "open"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": open}), "join")
	ok(t, call(t, routes, member, "conversations.leave", map[string]string{"channel": open}), "leave")
	if got := lines(open); len(got) != 2 || got[0] != "channel_join" || got[1] != "channel_join" {
		t.Fatalf("a small public channel's lines: %v", got)
	}
	closed := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "closed", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": closed, "users": memberID}), "invite")
	ok(t, call(t, routes, member, "conversations.leave", map[string]string{"channel": closed}), "leave")
	if got := lines(closed); len(got) != 3 || got[0] != "channel_leave" {
		t.Fatalf("a private channel's lines: %v", got)
	}
	// Shown, a public channel says a leave too.
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"show_join_leave":true}`}), "admin.settings.set")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": open}), "join")
	ok(t, call(t, routes, member, "conversations.leave", map[string]string{"channel": open}), "leave")
	if got := lines(open); len(got) != 4 || got[0] != "channel_leave" {
		t.Fatalf("a public channel showing every line: %v", got)
	}

	// The domain and its address.
	for domain, refusal := range map[string]string{"Bad Name": "invalid_domain", "client": "invalid_domain", "-x": "invalid_domain"} {
		if got := call(t, routes, admin, "admin.settings.setDomain", map[string]string{"domain": domain}); got["error"] != refusal {
			t.Fatalf("domain %q: %v", domain, got)
		}
	}
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Other", "team_domain": "other"}), "admin.teams.create")
	if got := call(t, routes, admin, "admin.settings.setDomain", map[string]string{"domain": "other", "team_id": team}); got["error"] != "domain_taken" {
		t.Fatalf("a taken domain: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.settings.setDomain", map[string]string{"domain": "renamed", "team_id": team}), "admin.settings.setDomain")
	info := ok(t, call(t, routes, admin, "admin.teams.settings.info", map[string]string{"team_id": team}), "info")["team"].(map[string]any)
	if info["domain"] != "renamed" {
		t.Fatalf("the domain is not the new one: %v", info)
	}
	for _, address := range []string{"/messenger/renamed", "/messenger/team"} {
		response := httptest.NewRecorder()
		routes.ServeHTTP(response, httptest.NewRequest(http.MethodGet, address, nil))
		if response.Code != http.StatusFound || response.Header().Get("Location") != "/messenger/client/"+team {
			t.Fatalf("%s led to %d %q", address, response.Code, response.Header().Get("Location"))
		}
	}
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/messenger/nobody", nil))
	if response.Code == http.StatusFound {
		t.Fatalf("an unknown name led somewhere: %v", response.Header())
	}
}

// The Permissions tab's lines beside the rules: members see the analytics
// but each member's, until the administrators keep them; who publishes a
// workflow; a webhook starting one; its answers downloaded; who adds
// profile fields.
func TestPermissionSettings(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	set := func(settings string) {
		ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": settings}), "admin.settings.set")
	}

	ok(t, call(t, routes, member, "analytics.overview", nil), "a member's overview")
	if got := call(t, routes, member, "analytics.members", nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member read each member's figures: %v", got)
	}
	set(`{"stats_only_admins":true,"member_analytics":false}`)
	if got := call(t, routes, member, "analytics.overview", nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member read the analytics kept to the administrators: %v", got)
	}
	if got := call(t, routes, admin, "analytics.members", nil); got["error"] != "feature_not_enabled" {
		t.Fatalf("member analytics turned off: %v", got)
	}

	if got := call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"workflow_publish":"some"}`}); got["error"] != "invalid_arguments" {
		t.Fatalf("an unknown publishing rule was kept: %v", got)
	}
	set(`{"workflow_publish":"admins"}`)
	if got := call(t, routes, member, "workflows.create", map[string]string{"title": "Mine", "definition": `{"trigger":{"type":"link"},"steps":[]}`}); got["error"] != "restricted_action" {
		t.Fatalf("a member made a workflow while administrators alone may: %v", got)
	}
	set(`{"workflow_publish":"chosen","workflow_publishers":["` + memberID + `"]}`)
	ok(t, call(t, routes, member, "workflows.create", map[string]string{"title": "Mine", "definition": `{"trigger":{"type":"link"},"steps":[]}`}), "a chosen member's workflow")
	set(`{"workflow_publish":"all"}`)

	told := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "told"}), "create")["channel"].(map[string]any)["id"].(string)
	hook, published := workflowOf(t, routes, admin, "Hook", map[string]any{"type": "webhook"}, step("say", "send_channel", map[string]any{"channel": told, "message": words("Hi")}))
	set(`{"workflows_webhook_trigger_enabled":false,"workflows_export_csv_enabled":false}`)
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, httptest.NewRequest(http.MethodPost, published["webhook"].(string), strings.NewReader(`{}`)))
	if response.Code != http.StatusForbidden {
		t.Fatalf("a webhook started a workflow while they may not: %d %s", response.Code, response.Body.String())
	}
	if got := ok(t, call(t, routes, admin, "workflows.responses", map[string]string{"workflow_id": hook}), "responses"); got["download_url"] != nil {
		t.Fatalf("answers to download while they may not be: %v", got)
	}

	set(`{"change_team_profile":"owners"}`)
	ok(t, call(t, routes, admin, "admin.users.setAdmin", map[string]string{"user_id": memberID}), "setAdmin")
	if got := call(t, routes, member, "team.profile.set", map[string]string{"profile": `{"fields":[]}`}); got["error"] != "restricted_action" {
		t.Fatalf("an admin added profile fields kept to owners: %v", got)
	}
}

// A workspace by invitation alone lets in, by themselves, the people of its
// organization whose email address is at a domain it approved; team.info
// says the domains while they let anyone in.
func TestApprovedDomains(t *testing.T) {
	routes := server(t)
	const admin, member, email = "admin00000000001", "member0000000002", "mo@Example.com"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, callWith(t, routes, member, email, "auth.test", nil), "auth.test")
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Other", "team_domain": "other", "team_discoverability": "invite_only"}), "create")
	joinable := func() (string, bool) {
		for _, raw := range ok(t, callWith(t, routes, member, email, "workspaces.list", nil), "workspaces.list")["teams"].([]any) {
			if team := raw.(map[string]any); team["name"] == "Other" {
				return team["id"].(string), team["can_join"] == true
			}
		}
		t.Fatal("the other workspace isn't listed")
		return "", false
	}
	other, joins := joinable()
	if joins {
		t.Fatal("a workspace by invitation is joinable")
	}
	if got := callWith(t, routes, member, email, "workspaces.join", map[string]string{"team_id": other}); got["error"] != "restricted_action" {
		t.Fatalf("joined a workspace by invitation: %v", got)
	}
	if got := call(t, routes, admin, "admin.settings.set", map[string]string{"team_id": other, "settings": `{"signup_by_domain":true,"signup_domains":["not a domain"]}`}); got["error"] != "invalid_email_domain" {
		t.Fatalf("a wrong domain was kept: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"team_id": other, "settings": `{"signup_by_domain":true,"signup_domains":["@EXAMPLE.com"," leafen.test "]}`}), "settings")
	if _, joins := joinable(); !joins {
		t.Fatal("a workspace the member's domain lets them into isn't joinable")
	}
	ok(t, callWith(t, routes, member, email, "workspaces.join", map[string]string{"team_id": other}), "join by domain")
	if got := ok(t, callWith(t, routes, member, email, "team.info", map[string]string{"team": other}), "team.info")["team"].(map[string]any); got["email_domain"] != "example.com,leafen.test" {
		t.Fatalf("team.info's email domain: %v", got)
	}
}

// callWith is call by an account with an email address.
func callWith(t *testing.T, routes http.Handler, who, email, method string, args map[string]string) map[string]any {
	t.Helper()
	form := url.Values{}
	for name, value := range args {
		form.Set(name, value)
	}
	request := httptest.NewRequest(http.MethodPost, "/messenger/api/"+method, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("X-Test-Account", who)
	request.Header.Set("X-Test-Email", email)
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	answer := map[string]any{}
	if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
		t.Fatalf("%s: %v (%s)", method, err, response.Body.String())
	}
	return answer
}

// @admins and @owners, made as the settings say, follow the roles, and are
// turned off with them.
func TestRoleGroups(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	adminID := ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["user_id"].(string)
	group := func(handle string) []any {
		for _, raw := range ok(t, call(t, routes, admin, "usergroups.list", map[string]string{"include_users": "true"}), "usergroups.list")["usergroups"].([]any) {
			if one := raw.(map[string]any); one["handle"] == handle {
				return one["users"].([]any)
			}
		}
		return nil
	}
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"subteams_auto_create_admin":true,"subteams_auto_create_owner":true}`}), "settings")
	if got := group("admins"); len(got) != 1 || got[0] != adminID {
		t.Fatalf("@admins: %v", got)
	}
	if got := group("owners"); len(got) != 1 || got[0] != adminID {
		t.Fatalf("@owners: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.users.setAdmin", map[string]string{"user_id": memberID}), "setAdmin")
	if got := group("admins"); len(got) != 2 {
		t.Fatalf("@admins after a new admin: %v", got)
	}
	if got := group("owners"); len(got) != 1 {
		t.Fatalf("@owners took an admin: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.users.setRegular", map[string]string{"user_id": memberID}), "setRegular")
	if got := group("admins"); len(got) != 1 {
		t.Fatalf("@admins kept one no longer an admin: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"subteams_auto_create_admin":false}`}), "settings")
	if got := group("admins"); got != nil {
		t.Fatalf("@admins stayed on: %v", got)
	}
}

// A blocked website's previews stay off, its hosts under it too, and those of
// a link blocked alone, not its website's others; the list is kept as domains
// and such links.
func TestBlockedPreviews(t *testing.T) {
	set := firstSettings()
	set.BlockedPreviews = []string{"example.com", "https://wiki.example.net/one"}
	for link, blocked := range map[string]bool{"https://example.com/a": true, "https://www.example.com": true, "https://news.example.com/x": true,
		"https://example.org": false, "https://notexample.com": false, "https://wiki.example.net/one": true, "https://wiki.example.net/two": false} {
		if set.previewBlocked(link) != blocked {
			t.Errorf("%s blocked %v", link, !blocked)
		}
	}
	routes := server(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	if got := call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"blocked_previews":["no domain"]}`}); got["error"] != "invalid_arguments" {
		t.Fatalf("a blocked website not a domain: %v", got)
	}
	got := ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"blocked_previews":["Example.COM","example.com","https://wiki.example.net/one"]}`}), "settings")
	if blocked := got["settings"].(map[string]any)["blocked_previews"].([]any); len(blocked) != 2 || blocked[0] != "example.com" || blocked[1] != "https://wiki.example.net/one" {
		t.Fatalf("blocked previews kept: %v", blocked)
	}
}

// Any website a link names may be blocked — one of numbers, one in another
// script, one of the server's own network —, and what is on the list, however
// it came there, holds no other setting back.
func TestBlockedPreviewsOfAnyHost(t *testing.T) {
	routes, service := serverWith(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ctx := context.Background()
	workspace := workspaceOf(t, service)
	me := caller{data: service.Data(), workspace: workspace}
	user, err := service.Data().PersonByID(ctx, workspace, ok(t, call(t, routes, admin, "auth.test", nil), "who")["user_id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	me.user = store.User{PK: user.PK, ID: user.ID}
	hosts := []string{"http://203.0.113.5/a", "https://한글도메인.한국/b", "http://nas/c", "http://[2001:db8::1]/d"}
	for _, link := range hosts {
		if err := service.web.blockPreviews(ctx, me, link, false); err != nil {
			t.Fatalf("%s: %v", link, err)
		}
	}
	set := func(what string) map[string]any {
		return call(t, routes, admin, "admin.settings.set", map[string]string{"settings": what})
	}
	ok(t, set(`{"files_keep_deleted":true}`), "another setting")
	now, err := settingsOf(ctx, service.Data(), workspace.ID)
	if err != nil || !now.FilesKeepDeleted || len(now.BlockedPreviews) != 4 || now.BlockedPreviews[1] != "한글도메인.한국" {
		t.Fatalf("kept: %v %v", now.BlockedPreviews, err)
	}
	for _, link := range append(hosts, "https://www.xn--bj0bj3i97fq8o5lq.xn--3e0b707e/x") {
		if !now.previewBlocked(link) {
			t.Fatalf("%s isn't blocked: %v", link, now.BlockedPreviews)
		}
	}
	// A list from before, with what is no host in it and more than it holds.
	now.BlockedPreviews = []string{"no host", "and neither"}
	for i := range mostBlocked {
		now.BlockedPreviews = append(now.BlockedPreviews, fmt.Sprintf("s%d.example", i))
	}
	raw, _ := json.Marshal(now)
	if err := service.Data().Write(ctx, func(writer *store.Writer) error {
		return writer.SetWorkspaceSetting(workspace.ID, settingsKey, string(raw))
	}); err != nil {
		t.Fatal(err)
	}
	ok(t, set(`{"files_keep_deleted":false}`), "another setting still")
	if err := service.web.blockPreviews(ctx, me, "https://one-more.example/", false); err == nil || !strings.Contains(err.Error(), "too_many_websites") {
		t.Fatalf("one too many: %v", err)
	}
	fewer, _ := json.Marshal(map[string]any{"blocked_previews": now.BlockedPreviews[1:]})
	if got := ok(t, set(string(fewer)), "one let go")["settings"].(map[string]any)["blocked_previews"].([]any); len(got) != len(now.BlockedPreviews)-1 || got[0] != "and neither" {
		t.Fatalf("one let go: %d, %v", len(got), got[0])
	}
}

// Data retention by the kind of conversation: a public channel kept a day
// lets go of its old messages while a private one kept for good keeps them,
// and keeps what one said before it was changed; keep_messages set anew is
// every kind's again.
func TestRetentionByKind(t *testing.T) {
	routes, service := serverWith(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	open := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "open"}), "create")["channel"].(map[string]any)["id"].(string)
	closed := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "closed", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	posted := map[string]string{}
	for _, channel := range []string{open, closed} {
		posted[channel] = ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": "old words"}), "post")["ts"].(string)
	}
	if got := call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"retention":{"public":{"days":-1}}}`}); got["error"] != "invalid_arguments" {
		t.Fatalf("a retention of no days: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"retention":{"public":{"days":1},"private":{"days":0,"edits":true}}}`}), "settings")
	ok(t, call(t, routes, admin, "chat.update", map[string]string{"channel": closed, "ts": posted[closed], "text": "new words"}), "update")
	data := service.Data()
	places, err := data.Workspaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	adminID := ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["user_id"].(string)
	person, err := data.PersonByID(t.Context(), places[0], adminID)
	if err != nil {
		t.Fatal(err)
	}
	channel, err := data.ConversationByID(t.Context(), person.PK, places[0], closed)
	if err != nil {
		t.Fatal(err)
	}
	ts, _ := store.ParseTS(posted[closed])
	editions, err := data.Editions(t.Context(), channel.PK, ts-1, ts+1)
	if err != nil || len(editions[ts]) == 0 || editions[ts][0].Text != "old words" {
		t.Fatalf("the edit kept: %v %v", editions, err)
	}
	service.web.now = func() time.Time { return time.Now().Add(3 * 24 * time.Hour) }
	service.web.keepRules(t.Context())
	words := func(channel string) string {
		return manifestText(ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel}), "history")["messages"])
	}
	if strings.Contains(words(open), "old words") || !strings.Contains(words(closed), "new words") {
		t.Fatalf("kept by kind: %q %q", words(open), words(closed))
	}
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"keep_messages":30}`}), "rules")
	if got := ok(t, call(t, routes, admin, "admin.settings.get", nil), "settings")["settings"].(map[string]any)["retention"]; got != nil {
		t.Fatalf("keep_messages set anew kept the kinds': %v", got)
	}
}

// What a setting was before it changed is written in the audit as it was,
// and the approved domains changed are told.
func TestSettingsAudited(t *testing.T) {
	routes, service := serverWith(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	told := 0
	heard := service.web.live.Heard
	service.web.live.Heard = func(event realtime.Event) {
		if event["type"] == "email_domain_changed" {
			told++
		}
		heard(event)
	}
	for _, settings := range []string{
		`{"retention":{"public":{"days":365}},"signup_by_domain":true,"signup_domains":["a.test"]}`,
		`{"retention":{"public":{"days":30}},"signup_domains":["b.test"]}`,
	} {
		ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": settings}), "settings")
	}
	lines, _, err := service.Data().AuditedLike(t.Context(), workspaceOf(t, service).Org, store.AuditAsk{Actions: []string{"pref.settings"}, Limit: 1})
	if err != nil || len(lines) != 1 {
		t.Fatalf("the audit: %v %v", lines, err)
	}
	if said := lines[0].Details; !strings.Contains(said, `"days":365`) || !strings.Contains(said, "a.test") || !strings.Contains(said, `"days":30`) || !strings.Contains(said, "b.test") {
		t.Fatalf("the line: %s", said)
	}
	if told != 2 {
		t.Fatalf("the domains told %d times", told)
	}
}
