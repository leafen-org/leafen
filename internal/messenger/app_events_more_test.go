package messenger

import (
	"strings"
	"testing"
	"time"
)

const listenerManifest = `
display_information:
  name: Listener
features:
  bot_user:
    display_name: listener
oauth_config:
  scopes:
    bot: [channels:history, channels:join, channels:read, chat:write, files:read, files:write, usergroups:read, users:read, metadata.message:read]
    user: [usergroups:read]
settings:
  socket_mode_enabled: true
  event_subscriptions:
    bot_events: [file_shared, subteam_members_changed, user_guest_status_changed, message_metadata_posted, message_metadata_updated, message_metadata_deleted, tokens_revoked, app_uninstalled]
    user_events: [subteam_self_added, subteam_self_removed]
    metadata_subscriptions:
      - app_id: "*"
        event_type: task_created
`

// The events an app hears besides messages, as Slack's: a file shared, a
// group's people changed — and the person added told by their own token —,
// a guest made one, a message's metadata posted, changed and gone (of the
// kinds it subscribes to), and its tokens revoked as it is uninstalled.
func TestAppHearsMore(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	adminID := ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["user_id"].(string)
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": listenerManifest}), "apps.manifest.create")["app_id"].(string)
	installed := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "apps.install")
	bot := installed["bot_token"].(string)
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app}), "apps.tokens.create")["app_token"].(string)
	if installed["user_token"] == nil {
		t.Fatalf("no user token: %v", installed)
	}
	listening := connect(t, routes, own, func(map[string]any) any { return nil })
	heard := func(kind string) map[string]any {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case told := <-listening.told:
				payload, _ := told["payload"].(map[string]any)
				event, _ := payload["event"].(map[string]any)
				if event["type"] == kind {
					return event
				}
			case <-deadline:
				t.Fatalf("never heard %s", kind)
			}
		}
	}
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, asToken(t, routes, bot, "conversations.join", map[string]any{"channel": plans}), "join")

	// A message with metadata of a kind it hears, changed, then deleted.
	posted := ok(t, asToken(t, routes, bot, "chat.postMessage", map[string]any{"channel": plans, "text": "made",
		"metadata": map[string]any{"event_type": "task_created", "event_payload": map[string]any{"id": "1"}}}), "post")
	if got := heard("message_metadata_posted"); got["channel_id"] != plans || got["app_id"] != app || got["metadata"].(map[string]any)["event_type"] != "task_created" {
		t.Fatalf("posted: %v", got)
	}
	ok(t, asToken(t, routes, bot, "chat.update", map[string]any{"channel": plans, "ts": posted["ts"], "text": "made again",
		"metadata": map[string]any{"event_type": "task_created", "event_payload": map[string]any{"id": "2"}}}), "update")
	if got := heard("message_metadata_updated"); got["previous_metadata"].(map[string]any)["event_payload"].(map[string]any)["id"] != "1" {
		t.Fatalf("updated: %v", got)
	}
	ok(t, asToken(t, routes, bot, "chat.delete", map[string]any{"channel": plans, "ts": posted["ts"]}), "delete")
	if got := heard("message_metadata_deleted"); got["deleted_ts"] == nil || got["message_ts"] != posted["ts"] {
		t.Fatalf("deleted: %v", got)
	}

	// A group's people changed, and the person added told by their token.
	group := ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Planners", "handle": "planners"}), "usergroups.create")["usergroup"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "usergroups.users.update", map[string]string{"usergroup": group, "users": adminID + "," + memberID}), "users.update")
	if got := heard("subteam_members_changed"); got["subteam_id"] != group || got["added_users_count"] != "2" || !strings.Contains(strings.Join(anyStrings(got["added_users"]), ","), memberID) {
		t.Fatalf("members changed: %v", got)
	}
	if got := heard("subteam_self_added"); got["subteam_id"] != group || got["_self"] != nil {
		t.Fatalf("self added: %v", got)
	}

	// A member made a guest.
	ok(t, call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": memberID, "channel_ids": plans}), "setGuest")
	if got := heard("user_guest_status_changed"); got["user"].(map[string]any)["id"] != memberID || got["user"].(map[string]any)["is_restricted"] != true {
		t.Fatalf("guest: %v", got)
	}

	// Uninstalled: its tokens revoked first.
	ok(t, call(t, routes, admin, "apps.remove", map[string]string{"app_id": app}), "apps.remove")
	if got := heard("tokens_revoked"); len(got["tokens"].(map[string]any)["bot"].([]any)) != 1 || len(got["tokens"].(map[string]any)["oauth"].([]any)) != 1 {
		t.Fatalf("revoked: %v", got)
	}
}

// A channel made private, made public again and its posting rule changed
// says so in a line of its own each, as Slack's; saving the same rule again
// says nothing.
func TestChannelLines(t *testing.T) {
	routes := server(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "admin.conversations.convertToPrivate", map[string]string{"channel_id": plans}), "convertToPrivate")
	ok(t, call(t, routes, admin, "admin.conversations.convertToPublic", map[string]string{"channel_id": plans}), "convertToPublic")
	prefs := `{"who_can_post":{"type":["admin"]}}`
	ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": plans, "prefs": prefs}), "prefs")
	ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": plans, "prefs": prefs}), "prefs again")
	subtypes := []string{}
	for _, raw := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}), "history")["messages"].([]any) {
		if subtype, _ := raw.(map[string]any)["subtype"].(string); subtype != "channel_join" {
			subtypes = append([]string{subtype}, subtypes...)
		}
	}
	if got := strings.Join(subtypes, ","); got != "channel_convert_to_private,channel_convert_to_public,channel_posting_permissions" {
		t.Fatalf("the lines: %s", got)
	}
}

const placesManifest = `
display_information:
  name: Second's
features:
  bot_user:
    display_name: seconds
oauth_config:
  scopes:
    bot: [users:read, emoji:read]
settings:
  socket_mode_enabled: true
  event_subscriptions:
    bot_events: [user_change, emoji_changed]
`

// An app installed in one workspace of the organization hears what happens
// to its people there, not to the first workspace's; the organization's own
// (its emoji) it hears wherever it is.
func TestAppHearsItsWorkspace(t *testing.T) {
	routes := server(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "admin.teams.create")["team"].(string)
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": placesManifest, "team_id": second}), "apps.manifest.create")["app_id"].(string)
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app, "team_id": second}), "apps.install")
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app, "team_id": second}), "apps.tokens.create")["app_token"].(string)
	listening := connect(t, routes, own, func(map[string]any) any { return nil })
	ok(t, call(t, routes, admin, "users.profile.set", map[string]string{"profile": `{"title":"Synthetic first"}`}), "profile in the first")
	ok(t, call(t, routes, admin, "emoji.add", map[string]string{"name": "party", "mode": "alias", "alias_for": "tada"}), "emoji")
	deadline := time.After(3 * time.Second)
	for {
		select {
		case told := <-listening.told:
			payload, _ := told["payload"].(map[string]any)
			event, _ := payload["event"].(map[string]any)
			switch event["type"] {
			case "user_change":
				// Its own bot, made as it was installed there, is the second's.
				if user, _ := event["user"].(map[string]any); user["is_bot"] != true {
					t.Fatalf("heard the first workspace's person: %v", event)
				}
			case "emoji_changed":
				if event["_places"] != nil {
					t.Fatalf("the places' key told: %v", event)
				}
				return
			}
		case <-deadline:
			t.Fatal("never heard the organization's emoji")
		}
	}
}

const twoPlacesManifest = `
display_information:
  name: Everywhere
features:
  bot_user:
    display_name: everywhere
oauth_config:
  scopes:
    bot: [users:read]
settings:
  socket_mode_enabled: true
  event_subscriptions:
    bot_events: [app_uninstalled, app_uninstalled_team, team_access_granted, team_access_revoked]
`

// An app installed in two workspaces of an organization and taken out of
// one hears app_uninstalled_team for it, as an org-wide app does on Slack.
func TestAppUninstalledTeam(t *testing.T) {
	routes := server(t)
	const admin = "admin00000000001"
	first := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")["team"].(string)
	second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "admin.teams.create")["team"].(string)
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": twoPlacesManifest, "team_id": first}), "apps.manifest.create")["app_id"].(string)
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app, "team_id": first}), "install in the first")
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app, "team_id": second}), "install in the second")
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app, "team_id": second}), "apps.tokens.create")["app_token"].(string)
	listening := connect(t, routes, own, func(map[string]any) any { return nil })
	ok(t, call(t, routes, admin, "admin.apps.uninstall", map[string]string{"app_id": app, "team_id": second}), "out of the second")
	deadline := time.After(5 * time.Second)
	for {
		select {
		case told := <-listening.told:
			payload, _ := told["payload"].(map[string]any)
			event, _ := payload["event"].(map[string]any)
			if event["type"] == "app_uninstalled_team" {
				if event["team_id"] != second {
					t.Fatalf("taken out of which: %v", event)
				}
				return
			}
		case <-deadline:
			t.Fatal("never heard app_uninstalled_team")
		}
	}
}

// An app installed in one workspace of an organization and then another
// hears it may reach the second (team_access_granted), and taken out of it,
// that it may not (team_access_revoked), as an org-wide app does on Slack.
func TestTeamAccess(t *testing.T) {
	routes := server(t)
	const admin = "admin00000000001"
	first := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")["team"].(string)
	second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "admin.teams.create")["team"].(string)
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": twoPlacesManifest, "team_id": first}), "apps.manifest.create")["app_id"].(string)
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app, "team_id": first}), "install in the first")
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app, "team_id": first}), "apps.tokens.create")["app_token"].(string)
	listening := connect(t, routes, own, func(map[string]any) any { return nil })
	heard := func(kind string) map[string]any {
		deadline := time.After(5 * time.Second)
		for {
			select {
			case told := <-listening.told:
				payload, _ := told["payload"].(map[string]any)
				if event, _ := payload["event"].(map[string]any); event["type"] == kind {
					return event
				}
			case <-deadline:
				t.Fatalf("never heard %s", kind)
			}
		}
	}
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app, "team_id": second}), "install in the second")
	if teams, _ := heard("team_access_granted")["team_ids"].([]any); len(teams) != 1 || teams[0] != second {
		t.Fatalf("granted: %v", teams)
	}
	ok(t, call(t, routes, admin, "admin.apps.uninstall", map[string]string{"app_id": app, "team_id": second}), "out of the second")
	if teams, _ := heard("team_access_revoked")["team_ids"].([]any); len(teams) != 1 || teams[0] != second {
		t.Fatalf("revoked: %v", teams)
	}
}
