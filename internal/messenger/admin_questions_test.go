package messenger

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
)

// TestAgentQuestions words what an agent's person is asked before each
// change that can't be taken back, lets people in or opens something to
// them, and answers a request that can't be made without asking anyone.
func TestAgentQuestions(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans, other := channelOf(t, routes, admin, "plans"), channelOf(t, routes, admin, "other")
	for _, channel := range []string{plans, other} {
		ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	}
	id := func(answer map[string]any, path ...string) string {
		t.Helper()
		var at any = answer
		for _, name := range path {
			at = at.(map[string]any)[name]
		}
		return at.(string)
	}
	post := func(text string) string {
		return id(ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": text}), "post"), "ts")
	}
	group := id(ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Planners", "handle": "planners", "users": ids[member]}), "group"), "usergroup", "id")
	others := id(ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Others", "handle": "others", "users": ids[third]}), "group"), "usergroup", "id")
	app := id(ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Docs"},"oauth_config":{"scopes":{"user":["channels:read"]}}}`}), "app"), "app_id")
	workflow := id(ok(t, call(t, routes, admin, "workflows.create", map[string]string{"title": "Requests"}), "workflow"), "workflow_id")
	canvas := id(ok(t, call(t, routes, admin, "canvases.create", map[string]string{"title": "Plan"}), "canvas"), "canvas_id")
	barrier := id(ok(t, call(t, routes, admin, "admin.barriers.create", map[string]string{"primary_usergroup_id": group, "barriered_from_usergroup_ids": others, "restricted_subjects": "im,mpim,call"}), "barrier"), "barrier", "id")
	rule := id(ok(t, call(t, routes, admin, "admin.dlp.rules.set", map[string]string{"name": "Secrets", "action": "tombstone", "conditions": `{"words":["zzsecret"]}`}), "rule"), "rule_id")
	ok(t, call(t, routes, admin, "admin.legalHolds.create", map[string]string{"name": "A case", "users": ids[member]}), "hold")
	hold := id(ok(t, call(t, routes, admin, "admin.legalHolds.list", nil), "holds")["holds"].([]any)[0].(map[string]any), "id")
	ok(t, call(t, routes, admin, "emoji.add", map[string]string{"name": "party", "mode": "alias", "alias_for": "tada"}), "emoji")
	post("zzsecret")
	alert := id(ok(t, call(t, routes, admin, "admin.dlp.alerts.list", nil), "alerts")["alerts"].([]any)[0].(map[string]any), "id")
	steps := id(ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Steps"},
		"settings":{"socket_mode_enabled":true,"event_subscriptions":{"bot_events":["function_executed"]}},"functions":{"file_ticket":{"title":"File a ticket","input_parameters":{},"output_parameters":{}}}}`}), "steps"), "app_id")
	blocked := id(ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Blocked"}}`}), "blocked"), "app_id")
	ok(t, call(t, routes, admin, "admin.apps.restrict", map[string]string{"app_id": blocked}), "restrict")
	left := id(ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Left"}}`}), "left"), "app_id")
	ok(t, call(t, routes, admin, "admin.apps.collaborators.remove", map[string]string{"app_id": left, "user_id": ids[admin]}), "nobody looks after it")
	ok(t, call(t, routes, admin, "admin.apps.permissions.set", map[string]string{"app_id": app, "permission_type": "named_entities", "user_ids": ids[admin]}), "acl")

	ask := func(who, method string, args map[string]string) (account.AppQuestion, error) {
		form := url.Values{}
		for name, value := range args {
			form.Set(name, value)
		}
		request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if !AgentAsks(request) {
			t.Errorf("%s isn't asked about", method)
		}
		return service.AppQuestion(request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: who, Name: "Ada Admin", SessionID: "s"})), "en")
	}
	user, channel := map[string]string{"user_id": ids[third]}, map[string]string{"channel_id": plans}
	team := id(ok(t, call(t, routes, admin, "team.info", nil), "team"), "team", "id")
	with := func(args map[string]string, more ...string) map[string]string {
		all := map[string]string{}
		for name, value := range args {
			all[name] = value
		}
		for at := 0; at < len(more); at += 2 {
			all[more[at]] = more[at+1]
		}
		return all
	}
	asked := map[string]map[string]string{
		"chat.delete": {"channel": plans, "ts": post("Gone soon")}, "conversations.archive": {"channel": plans}, "conversations.rename": {"channel": plans, "name": "new-plans"},
		"conversations.invite": {"channel": plans, "users": ids[third]}, "conversations.kick": {"channel": plans, "user": ids[member]},
		"canvases.delete": {"canvas_id": canvas}, "canvases.access.set": {"canvas_id": canvas, "access_level": "write", "user_ids": ids[member]},
		"usergroups.users.update": {"usergroup": group, "users": ids[third]}, "users.invites.send": {"emails": "new@example.com"}, "workflows.delete": {"workflow_id": workflow}, "workflows.publish": {"workflow_id": workflow},
		"emoji.remove": {"name": "party"}, "usergroups.disable": {"usergroup": group},

		"admin.workspace.delete": {}, "admin.workspace.transferOwnership": {"user_id": ids[member]},
		"admin.users.access.pause": {"user_ids": ids[member]}, "admin.users.access.resume": {"user_ids": ids[member]}, "admin.users.setFrontline": user, "admin.frontline.set": {"enabled": "true"},
		"admin.users.setOwner": user, "admin.users.setAdmin": user, "admin.users.setRegular": user, "admin.users.setGuest": with(user, "channel_ids", plans), "admin.users.setExpiration": user,
		"admin.users.remove": user, "admin.users.deactivate": user, "admin.users.restore": user, "admin.users.invite": {"team_id": team, "email": "guest@example.com", "channel_ids": plans, "is_restricted": "true"},
		"admin.roles.addAssignments": {"entity_ids": plans, "user_ids": ids[member], "role_id": channelManagerRole}, "admin.roles.removeAssignments": {"entity_ids": plans, "user_ids": ids[member], "role_id": channelManagerRole},
		"admin.usergroups.create": {"name": "More", "handle": "more"}, "admin.usergroups.update": {"id": group, "name": "The planners"},
		"admin.usergroups.addUsers": {"id": group, "users": ids[third]}, "admin.usergroups.removeUsers": {"id": group, "users": ids[member]},
		"admin.usergroups.addChannels": {"usergroup_id": group, "channel_ids": plans}, "admin.usergroups.removeChannels": {"usergroup_id": group, "channel_ids": plans},
		"admin.conversations.archive": channel, "admin.conversations.unarchive": channel, "admin.conversations.rename": with(channel, "name", "new-plans"), "admin.conversations.delete": channel,
		"admin.conversations.bulkArchive": {"channel_ids": plans + "," + other}, "admin.conversations.bulkDelete": {"channel_ids": plans + "," + other},
		"admin.conversations.invite": with(channel, "user_ids", ids[third]), "admin.conversations.kick": with(channel, "user_ids", ids[member]),
		"admin.conversations.convertToPublic": channel, "admin.conversations.convertToPrivate": channel,
		"admin.conversations.setTeams": with(channel, "target_team_ids", team), "admin.conversations.bulkMove": {"channel_ids": plans, "target_team_id": team},
		"admin.users.assign": with(user, "team_id", team), "admin.usergroups.addTeams": {"usergroup_id": group, "team_ids": team},
		"admin.usergroups.removeTeams":                   {"usergroup_id": group, "team_ids": team},
		"admin.usergroups.uploadUsers":                   {"id": group, "file": ids[third] + ","},
		"admin.conversations.restrictAccess.addGroup":    {"channel_id": plans, "group_id": group},
		"admin.conversations.restrictAccess.removeGroup": {"channel_id": plans, "group_id": group},
		"admin.users.session.reset":                      with(user, "mobile_only", "true"), "admin.users.session.resetBulk": {"user_ids": ids[member] + "," + ids[third]},
		"admin.users.session.invalidate":           {"session_id": ids[member] + ".s1"},
		"admin.teams.settings.setDiscoverability":  {"team_id": team, "discoverability": "open"},
		"admin.conversations.setConversationPrefs": with(channel, "prefs", `{"can_huddle":{"enabled":false}}`), "admin.conversations.setCustomRetention": with(channel, "duration_days", "30"),
		"admin.rules.set": {"rules": `{"keep_messages":90,"invites":"admins"}`}, "admin.emoji.remove": {"name": "party"},
		"admin.settings.set": {"settings": `{"display_real_names":true}`}, "admin.settings.setDomain": {"domain": "planners"},
		"admin.apps.approve": {"app_id": app}, "admin.apps.uninstall": {"app_id": app},
		"admin.apps.collaborators.remove": {"app_id": app, "user_id": ids[admin]}, "admin.apps.takeOver": {"app_id": left},
		"admin.workflows.unpublish": {"workflow_ids": workflow}, "admin.workflows.collaborators.add": {"workflow_ids": workflow, "collaborator_ids": ids[member]}, "admin.workflows.collaborators.remove": {"workflow_ids": workflow, "collaborator_ids": ids[member]},
		"admin.legalHolds.release": {"hold_id": hold}, "admin.discovery.create": {"users": ids[member], "channels": plans}, "admin.export.link": {}, "admin.export.start": {}, "admin.export.schedule.set": {"frequency": "weekly"},
		"admin.dlp.alerts.resolve": {"alert_id": alert, "action": "delete"}, "admin.dlp.rules.remove": {"rule_id": rule}, "admin.barriers.delete": {"barrier_id": barrier},
		"apps.install": {"app_id": app}, "apps.remove": {"app_id": app}, "apps.manifest.delete": {"app_id": app}, "apps.secrets.renew": {"app_id": app, "kind": "client_secret"}, "apps.tokens.create": {"app_id": app},
		"apps.tokens.revoke": {"app_id": app, "token_id": "0123456789abcdef"}, "apps.tokens.revokeAll": {"app_id": app},
		"apps.auth.external.clientSecret.add": {"app_id": app, "provider_key": "docs", "client_secret": "x"}, "apps.auth.external.start": {"app_id": app, "provider_key": "docs"},
		"apps.webhooks.create": {"app_id": app, "channel": plans}, "apps.collaborators.set": {"app_id": app, "users": ids[member]},
		"bridges.connect": {}, "imports.people.claim": {"imported": "U1", "user": ids[member]}, "imports.remove": {"import_id": "Im1"}, "team.profile.set": {},

		"admin.audit.anomaly.allow.updateItem": {"trusted_cidr": "10.0.0.0/8", "trusted_asns": "64512"},
		"admin.functions.permissions.set":      {"function_id": functionID(steps, "file_ticket"), "visibility": "no_one"},
		"admin.apps.permissions.set":           {"app_id": app, "permission_type": "everyone"}, "admin.apps.permissions.add": {"app_id": app, "user_ids": ids[member]},
		"admin.apps.permissions.remove": {"app_id": app, "user_ids": ids[admin]}, "admin.apps.config.set": {"app_id": app, "workflow_auth_strategy": "builder_choice"},
		"admin.apps.clearResolution": {"app_id": blocked}, "admin.conversations.removeCustomRetention": channel,
		"admin.barriers.update":   {"barrier_id": barrier, "primary_usergroup_id": group, "barriered_from_usergroup_ids": others, "restricted_subjects": "im"},
		"admin.legalHolds.update": {"hold_id": hold, "name": "A case", "users": ids[third]}, "admin.emoji.add": {"name": "wave2", "url": "https://example.com/wave.png"},
		"admin.dlp.rules.set":    {"rule_id": rule, "name": "Secrets", "action": "tombstone", "conditions": `{"words":["zzsecret"]}`, "is_enabled": "false"},
		"admin.accountTypes.set": {"permission": "archive_channel", "kinds": "admin"},
		"admin.apps.teams.add":   {"app_id": app, "team_ids": team}, "admin.apps.teams.remove": {"app_id": app, "team_ids": team},
	}
	for method, args := range asked {
		got, err := ask(admin, method, args)
		if err != nil || got.Does == "" {
			t.Errorf("%s: %+v %v", method, got, err)
		}
	}
	// One collaborator at a time is an app's method: a person's own sign-in
	// or their agent's key is refused it before anything is asked.
	refusedFirst := map[string]map[string]string{"apps.collaborators.add": {"app_id": app, "user_id": ids[member]}}
	for method, args := range refusedFirst {
		refused := account.AppRefusal{}
		got, err := ask(admin, method, args)
		if !errors.As(err, &refused) || got.Does != "" {
			t.Errorf("%s of a person's own: %+v %v", method, got, err)
			continue
		}
		if body, _ := refused.Body.(map[string]any); body["error"] != "not_allowed_token_type" {
			t.Errorf("%s of a person's own answers %v", method, refused.Body)
		}
	}
	for method := range adminQuestions {
		if asked[method] == nil && refusedFirst[method] == nil && method != "bridges.add" && method != "bridges.resume" && method != "admin.inviteRequests.approve" && method != "admin.conversations.disconnectShared" {
			t.Errorf("%s isn't tried", method)
		}
	}
	for method, want := range map[string]string{
		"admin.conversations.delete": "Delete a channel for good · #plans", "admin.users.setGuest": "Make someone a guest · ‘Tess Third’", "admin.legalHolds.release": "Release a legal hold · ‘A case’",
		"admin.barriers.delete": "Take an information barrier away · @planners", "admin.dlp.rules.remove": "Delete a DLP rule · ‘Secrets’", "admin.workflows.unpublish": "Unpublish workflows · ‘Requests’",
		"admin.users.session.resetBulk":   "Log several people out · ‘Mo Member’, ‘Tess Third’",
		"admin.apps.collaborators.remove": "Take a collaborator off an app · ‘Docs’", "admin.apps.takeOver": "Take an app over · ‘Left’",
	} {
		if got, _ := ask(admin, method, asked[method]); got.Does != want {
			t.Errorf("%s: %q, not %q", method, got.Does, want)
		}
	}
	// What only narrows, or keeps more, asks nothing: an approved app's
	// decision cleared, a barrier kept as it was, a hold kept on everyone, a
	// DLP rule made.
	for method, args := range map[string]map[string]string{"admin.apps.clearResolution": {"app_id": app}, "admin.dlp.rules.set": {"name": "More", "action": "alert", "conditions": `{"words":["zzmore"]}`},
		"admin.barriers.update":   {"barrier_id": barrier, "primary_usergroup_id": group, "barriered_from_usergroup_ids": others},
		"admin.legalHolds.update": {"hold_id": hold, "name": "A case", "users": ids[member] + "," + ids[third]}} {
		if got, err := ask(admin, method, args); !errors.Is(err, account.ErrAppUnasked) {
			t.Errorf("%s, which narrows: %+v %v", method, got, err)
		}
	}
	if got, _ := ask(admin, "admin.legalHolds.update", asked["admin.legalHolds.update"]); !got.Final || got.Does != "Change a legal hold · ‘A case’" {
		t.Errorf("a hold that lets someone go: %+v", got)
	}
	// A setting that deletes what is past it can't be undone, and no yes for
	// an hour is offered; one said often is.
	if got, _ := ask(admin, "admin.rules.set", asked["admin.rules.set"]); !got.Final || got.Kind != "" || len(got.Sent) != 1 {
		t.Errorf("the settings: %+v", got)
	}
	if got, _ := ask(admin, "chat.delete", asked["chat.delete"]); got.Kind != "chat.delete" {
		t.Errorf("a message's: %+v", got)
	}
	refusal := account.AppRefusal{}
	for who, method := range map[string]string{member: "admin.conversations.delete", admin: "admin.legalHolds.release"} {
		if got, err := ask(who, method, map[string]string{"channel_id": plans, "hold_id": "none"}); !errors.As(err, &refusal) {
			t.Errorf("%s, which can't be made: %+v %v", method, got, err)
		}
	}
	// Every tool that does one of them leaves the asking to the route.
	for _, group := range ToolGroups() {
		for _, tool := range group.Tools {
			if tool.Asks != "" || tool.RouteAsks && tool.Reads {
				t.Errorf("%s asks by itself", tool.Name)
			}
		}
	}
}
