package messenger

import (
	"slices"
	"testing"
	"time"
)

const channelsManifest = `
display_information:
  name: Channels
features:
  bot_user:
    display_name: channels
oauth_config:
  scopes:
    bot: [channels:history, channels:read, groups:history, groups:read, chat:write]
settings:
  socket_mode_enabled: true
  event_subscriptions:
    bot_events: [member_joined_channel, member_left_channel, channel_left, group_left, channel_deleted, group_deleted]
`

// heard is the next event an app is told of one of some kinds, the others
// passed over.
func (app *bolt) heard(t *testing.T, kinds ...string) map[string]any {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case told := <-app.told:
			payload, _ := told["payload"].(map[string]any)
			event, _ := payload["event"].(map[string]any)
			if kind, _ := event["type"].(string); told["type"] == "events_api" && slices.Contains(kinds, kind) {
				return event
			}
		case <-deadline:
			t.Fatalf("the app was never told any of %v", kinds)
		}
	}
}

// An app hears its channels as Slack's Events API tells them: who joined
// with the channel's kind as a letter, who left — channel_left only when it
// is its own bot that left, a line in a private channel either way —, and a
// channel deleted, public or private.
func TestAppHearsChannelsComeAndGo(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": channelsManifest}), "apps.manifest.create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "apps.install")["bot_token"].(string)
	botID := ok(t, asToken(t, routes, bot, "auth.test", nil), "auth.test")["user_id"].(string)
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app}), "apps.tokens.create")["app_token"].(string)
	listening := connect(t, routes, own, func(map[string]any) any { return nil })

	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	secret := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "secret", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	for channel, letter := range map[string]string{plans: "C", secret: "G"} {
		ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": botID}), "invite the bot")
		if got := listening.heard(t, "member_joined_channel"); got["channel"] != channel || got["user"] != botID || got["channel_type"] != letter {
			t.Fatalf("the bot came in: %v", got)
		}
		ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": memberID}), "invite")
		if got := listening.heard(t, "member_joined_channel"); got["user"] != memberID || got["channel_type"] != letter {
			t.Fatalf("someone came in: %v", got)
		}
	}

	// Someone else taken out: their leaving, never their own group_left.
	ok(t, call(t, routes, admin, "conversations.kick", map[string]string{"channel": secret, "user": memberID}), "kick")
	if got := listening.heard(t, "member_left_channel", "group_left", "channel_left"); got["type"] != "member_left_channel" || got["user"] != memberID || got["channel_type"] != "G" {
		t.Fatalf("someone taken out: %v", got)
	}
	lines := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": secret}), "history")["messages"].([]any)
	if last := lines[0].(map[string]any); last["subtype"] != "channel_leave" || last["user"] != memberID {
		t.Fatalf("the private channel's last line: %v", last)
	}
	// The bot itself taken out hears it; the next it hears is its own.
	ok(t, call(t, routes, admin, "conversations.kick", map[string]string{"channel": plans, "user": botID}), "kick the bot")
	if got := listening.heard(t, "group_left", "channel_left"); got["type"] != "channel_left" || got["channel"] != plans {
		t.Fatalf("the bot taken out: %v", got)
	}

	// Deleted: a public channel heard where it was, a private one by those in it.
	ok(t, call(t, routes, admin, "admin.conversations.delete", map[string]string{"channel_id": plans}), "delete")
	if got := listening.heard(t, "channel_deleted", "group_deleted"); got["type"] != "channel_deleted" || got["channel"] != plans || got["_members"] != nil || got["_places"] != nil {
		t.Fatalf("a public channel deleted: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.conversations.delete", map[string]string{"channel_id": secret}), "delete")
	if got := listening.heard(t, "channel_deleted", "group_deleted"); got["type"] != "group_deleted" || got["channel"] != secret {
		t.Fatalf("a private channel deleted: %v", got)
	}
}
