package messenger

import (
	"testing"
	"time"
)

// An app in a channel hears a thread's reply as Slack's message_replied: the
// parent as it stands now, its replies counted.
func TestAppHearsReplied(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	channel := channelOf(t, routes, admin, "plans")
	_, token, own := installedBot(t, routes, admin)
	botUser := ok(t, asToken(t, routes, token, "auth.test", nil), "auth.test as the bot")["user_id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": botUser}), "invite the bot")
	listening := connect(t, routes, own, func(map[string]any) any { return nil })
	parent := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": "synthetic question"}), "post")["ts"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": "synthetic answer", "thread_ts": parent}), "reply")
	deadline := time.After(5 * time.Second)
	for {
		select {
		case told := <-listening.told:
			payload, _ := told["payload"].(map[string]any)
			event, _ := payload["event"].(map[string]any)
			if event["subtype"] == "message_replied" {
				message, _ := event["message"].(map[string]any)
				if message["ts"] != parent || message["reply_count"] != float64(1) {
					t.Fatalf("the parent told: %v", event)
				}
				return
			}
		case <-deadline:
			t.Fatal("never heard message_replied")
		}
	}
}

// An event's context lists, for the app's own token, who of its
// installations sees where it happened.
func TestEventAuthorizations(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	channel := channelOf(t, routes, admin, "plans")
	_, token, own := installedBot(t, routes, admin)
	botUser := ok(t, asToken(t, routes, token, "auth.test", nil), "auth.test as the bot")["user_id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": botUser}), "invite the bot")
	listening := connect(t, routes, own, func(map[string]any) any { return nil })
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": "synthetic context"}), "post")
	var context string
	for context == "" {
		payload := listening.next(t, "events_api")
		context, _ = payload["event_context"].(string)
	}
	found := ok(t, asToken(t, routes, own, "apps.event.authorizations.list", map[string]any{"event_context": context}), "authorizations")["authorizations"].([]any)
	if len(found) != 1 || found[0].(map[string]any)["user_id"] != botUser || found[0].(map[string]any)["is_bot"] != "true" {
		t.Fatalf("authorizations: %v", found)
	}
	if got := asToken(t, routes, own, "apps.event.authorizations.list", map[string]any{"event_context": "nothing"}); got["error"] != "invalid_event_context" {
		t.Fatalf("no context: %v", got)
	}
	if got := asToken(t, routes, token, "apps.event.authorizations.list", map[string]any{"event_context": context}); got["error"] != "not_allowed_token_type" {
		t.Fatalf("a bot's token: %v", got)
	}
}

// migration.exchange: a person's ID is the organization's from the start.
func TestMigrationExchange(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	got := ok(t, call(t, routes, admin, "migration.exchange", map[string]string{"users": ids[member] + ",UNOBODY0000000"}), "exchange")
	if mapped := got["user_id_map"].(map[string]any); mapped[ids[member]] != ids[member] || len(got["invalid_user_ids"].([]any)) != 1 {
		t.Fatalf("exchanged: %v", got)
	}
}
