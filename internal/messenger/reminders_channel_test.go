package messenger

import (
	"context"
	"strings"
	"testing"
	"time"
)

// A reminder set for a channel is kept there, written as the setter's line
// (reminder_add), listed for its people and let go by any of them; a direct
// message takes none.
func TestChannelReminders(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	added := ok(t, call(t, routes, admin, "reminders.add", map[string]string{"channel": channel, "text": "synthetic check", "time": "in 2 hours"}), "add")["reminder"].(map[string]any)
	id, _ := added["id"].(string)
	if !strings.HasPrefix(id, "Rm") || added["channel"] != channel || added["creator"] != ids[admin] || added["text"] != "synthetic check" {
		t.Fatalf("the reminder: %v", added)
	}
	var line map[string]any
	for _, one := range ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
		if message := one.(map[string]any); message["subtype"] == "reminder_add" {
			line = message
		}
	}
	if line == nil || line["user"] != ids[admin] || !strings.Contains(line["text"].(string), "set up a reminder “synthetic check” in this channel at") {
		t.Fatalf("the line: %v", line)
	}
	listed := ok(t, call(t, routes, member, "reminders.list", map[string]string{"channel": channel}), "list")["reminders"].([]any)
	if len(listed) != 1 || listed[0].(map[string]any)["id"] != id {
		t.Fatalf("listed: %v", listed)
	}
	// One's own list stays one's to-dos.
	if mine := ok(t, call(t, routes, admin, "reminders.list", nil), "list mine")["reminders"].([]any); len(mine) != 0 {
		t.Fatalf("own reminders: %v", mine)
	}
	ok(t, call(t, routes, member, "reminders.delete", map[string]string{"reminder": id}), "delete")
	if listed := ok(t, call(t, routes, member, "reminders.list", map[string]string{"channel": channel}), "list")["reminders"].([]any); len(listed) != 0 {
		t.Fatalf("still listed: %v", listed)
	}
	if got := call(t, routes, member, "reminders.delete", map[string]string{"reminder": id}); got["error"] != "not_found" {
		t.Fatalf("deleted twice: %v", got)
	}
	dm := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": ids[member]}), "open")["channel"].(map[string]any)["id"].(string)
	if got := call(t, routes, admin, "reminders.add", map[string]string{"channel": dm, "text": "synthetic", "time": "in 2 hours"}); got["error"] != "channel_not_found" {
		t.Fatalf("a DM's reminder: %v", got)
	}
}

// The line reads as Slack writes it, in Korean too.
func TestReminderSetLine(t *testing.T) {
	seoul, err := time.LoadLocation("Asia/Seoul")
	if err != nil {
		t.Skip("no zone data")
	}
	now := time.Date(2026, 12, 15, 5, 29, 0, 0, seoul)
	if got := reminderSetLine("ko", "synthetic channel check", now.Add(2*time.Hour), now); got != " 이 채널 오늘 오전 7:29, 한국 표준시에서 리마인더 “synthetic channel check”을(를) 설정했습니다." {
		t.Fatalf("ko: %q", got)
	}
	if got := reminderSetLine("en", "x", now.Add(20*time.Hour), now); got != " set up a reminder “x” in this channel at 1:29AM tomorrow, Korea Standard Time." {
		t.Fatalf("en: %q", got)
	}
}

// A channel's reminder comes as Slackbot's line there, as Slack's, and is let
// go.
func TestChannelReminderComes(t *testing.T) {
	routes, service, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	ok(t, call(t, routes, admin, "reminders.add", map[string]string{"channel": channel, "text": "synthetic check", "time": "in 2 hours"}), "add")
	methods := service.canvases.web
	methods.now = func() time.Time { return time.Now().Add(3 * time.Hour) }
	methods.remindDue(context.Background())
	var line map[string]any
	for _, one := range ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
		if message := one.(map[string]any); message["user"] == "USLACKBOT" {
			line = message
		}
	}
	if line == nil || line["text"] != "Reminder: synthetic check." || line["bot_id"] != "B01" || line["subtype"] != nil ||
		line["metadata"].(map[string]any)["event_type"] != "slack_system.reminders.posted_in_channel" {
		t.Fatalf("the line: %v", line)
	}
	if listed := ok(t, call(t, routes, member, "reminders.list", map[string]string{"channel": channel}), "list")["reminders"].([]any); len(listed) != 0 {
		t.Fatalf("still listed: %v", listed)
	}
}
