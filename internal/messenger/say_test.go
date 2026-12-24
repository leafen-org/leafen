package messenger

import (
	"context"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Whatever way something is said, the same rules look it over: how long it
// is, who may call everyone, what must not leak.
func TestSaidOneWay(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"everyone":"admins"}`}), "rules")
	soon := func() string { return strconv.FormatInt(time.Now().Unix()+1, 10) }
	later := strconv.FormatInt(time.Now().Unix()+3600, 10)
	// Calling everyone where they may not isn't refused: it goes as its words.
	ok(t, call(t, routes, member, "chat.scheduleMessage", map[string]string{"channel": plans, "text": "<!channel> later", "post_at": later}), "everyone, later")
	for method, args := range map[string]map[string]string{
		"reminders.add":        {"channel": plans, "text": strings.Repeat("x", maxText+1), "time": later},
		"chat.scheduleMessage": {"channel": plans, "text": strings.Repeat("x", maxText+1), "post_at": later},
	} {
		if got := call(t, routes, member, method, args); got["error"] != "msg_too_long" {
			t.Fatalf("%s too long: %v", method, got)
		}
	}
	ts := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "Synthetic to forward"}), "post")["ts"].(string)
	ok(t, call(t, routes, member, "chat.shareMessage", map[string]string{"channel": plans, "timestamp": ts, "share_channel": plans, "text": "<!here> look"}), "everyone, forwarding")
	// Said later, as the rules are then: what they refuse is a draft again.
	ok(t, call(t, routes, member, "chat.scheduleMessage", map[string]string{"channel": plans, "text": "the zzsecret, later", "post_at": soon()}), "schedule")
	ok(t, call(t, routes, member, "chat.scheduleMessage", map[string]string{"channel": plans, "text": "Synthetic to a closed channel", "post_at": soon()}), "schedule")
	ok(t, call(t, routes, admin, "admin.dlp.rules.set", map[string]string{"name": "Secrets", "action": "tombstone", "conditions": `{"words":["zzsecret"]}`}), "rule")
	time.Sleep(1200 * time.Millisecond)
	due, err := service.Data().Due(context.Background(), time.Now(), nil)
	if err != nil || len(due) != 2 {
		t.Fatalf("due: %v %v", due, err)
	}
	if !strings.Contains(due[0].Text, "zzsecret") {
		due[0] = due[1]
	}
	channel, err := service.Data().ChannelByPK(context.Background(), due[0].User, due[0].Conversation)
	if err != nil {
		t.Fatal(err)
	}
	service.web.sendScheduled(context.Background(), service.Data(), channel, due[0], false)
	ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": plans, "prefs": `{"who_can_post":"type:admin"}`}), "closed")
	service.web.sendDue(context.Background())
	if drafts := manifestText(ok(t, call(t, routes, member, "drafts.list", nil), "drafts")); !strings.Contains(drafts, "Synthetic to a closed channel") {
		t.Fatalf("its words are gone: %s", drafts)
	}
	// A file's words, and a forwarded message's.
	ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": plans, "prefs": `{"who_can_post":"type:everyone"}`}), "open")
	upload := ok(t, call(t, routes, member, "files.getUploadURLExternal", map[string]string{"filename": "a.txt", "length": "1"}), "url")
	put := httptest.NewRequest("POST", upload["upload_url"].(string), strings.NewReader("a"))
	routes.ServeHTTP(httptest.NewRecorder(), put)
	ok(t, call(t, routes, member, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + upload["file_id"].(string) + `"}]`, "channel_id": plans, "initial_comment": "the zzsecret file"}), "file")
	ok(t, call(t, routes, member, "chat.shareMessage", map[string]string{"channel": plans, "timestamp": ts, "share_channel": plans, "text": "the zzsecret note"}), "forward")
	said := manifestText(ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}), "history")["messages"])
	if strings.Contains(said, "zzsecret") || strings.Count(said, `"hidden_by":"dlp"`) != 3 || strings.Contains(said, "closed channel") {
		t.Fatalf("said: %s", said)
	}
	if alerts := ok(t, call(t, routes, admin, "admin.dlp.alerts.list", nil), "alerts")["alerts"].([]any); len(alerts) != 3 {
		t.Fatalf("alerts: %v", alerts)
	}
	// What waits still is the one for later, its call on everyone left as words.
	if left := ok(t, call(t, routes, member, "chat.scheduledMessages.list", nil), "scheduled")["scheduled_messages"].([]any); len(left) != 1 || left[0].(map[string]any)["text"] != "@channel later" {
		t.Fatalf("still waiting: %v", left)
	}
}
