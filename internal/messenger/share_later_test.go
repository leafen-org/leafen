package messenger

import (
	"context"
	"strconv"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
)

// A forward scheduled for later is listed with the scheduled messages,
// carrying the original, posts nothing now, refuses a time gone, and when
// its time comes is sent where it goes with the original under its note.
func TestShareLater(t *testing.T) {
	routes, service := serverWith(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	notes := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "notes"}), "create")["channel"].(map[string]any)["id"].(string)
	original := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "Budget review"}), "post")["ts"].(string)
	if got := call(t, routes, admin, "chat.shareMessage", map[string]string{"channel": plans, "timestamp": original, "share_channel": notes, "post_at": "1"}); got["error"] != "time_in_past" {
		t.Fatalf("a time gone: %v", got)
	}
	soon := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	later := ok(t, call(t, routes, admin, "chat.shareMessage", map[string]string{"channel": plans, "timestamp": original, "share_channel": notes, "text": "Later look", "post_at": soon}), "share later")
	if later["scheduled_message_id"] == nil || later["channel"] != notes {
		t.Fatalf("scheduled: %v", later)
	}
	listed := ok(t, call(t, routes, admin, "chat.scheduledMessages.list", nil), "list")["scheduled_messages"].([]any)
	if len(listed) != 1 || listed[0].(map[string]any)["attachments"] == nil {
		t.Fatalf("listed: %v", listed)
	}
	if history := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": notes}), "history")["messages"].([]any); len(history) != 1 {
		t.Fatalf("posted now (beside the join line): %v", history)
	}
	sender := &web{service: service, live: realtime.New(), people: newPeople(service, nil), now: func() time.Time { return time.Now().Add(2 * time.Hour) }}
	sender.sendDue(context.Background())
	sent := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": notes, "limit": "1"}), "history")["messages"].([]any)[0].(map[string]any)
	attachment := sent["attachments"].([]any)[0].(map[string]any)
	if sent["text"] != "Later look" || attachment["is_share"] != true || attachment["ts"] != original {
		t.Fatalf("sent: %v", sent)
	}
}
