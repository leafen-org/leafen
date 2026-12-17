package messenger

import (
	"testing"
	"time"
)

// Past its events an hour in a workspace, an app is told no more of them
// and hears app_rate_limited once that minute.
func TestAppRateLimited(t *testing.T) {
	before := eventsAnHour
	eventsAnHour = 2
	t.Cleanup(func() { eventsAnHour = before })
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	channel := channelOf(t, routes, admin, "plans")
	app, token, own := installedBot(t, routes, admin)
	botUser := ok(t, asToken(t, routes, token, "auth.test", nil), "auth.test as the bot")["user_id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": botUser}), "invite the bot")
	listening := connect(t, routes, own, func(map[string]any) any { return nil })
	for _, text := range []string{"synthetic one", "synthetic two", "synthetic three", "synthetic four"} {
		ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": text}), "post")
	}
	messages, limited := 0, 0
	deadline := time.After(4 * time.Second)
	for waiting := true; waiting; {
		select {
		case told := <-listening.told:
			payload, _ := told["payload"].(map[string]any)
			if payload["type"] == "app_rate_limited" {
				if payload["api_app_id"] != app || payload["minute_rate_limited"] == nil {
					t.Fatalf("app_rate_limited: %v", payload)
				}
				limited++
			} else if event, _ := payload["event"].(map[string]any); event["type"] == "message" {
				messages++
			}
		case <-deadline:
			waiting = false
		}
	}
	if messages > 2 || limited != 1 {
		t.Fatalf("%d messages told and %d times held back", messages, limited)
	}
}
