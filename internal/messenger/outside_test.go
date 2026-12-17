package messenger

import (
	"net/http/httptest"
	"testing"

	"leafen.org/leafen/internal/account"
)

// TestOutside has an app installed on the server write for its person where
// a guest reads too, as Slack's apps do once let in: nobody is asked each
// time (the message keeps which app sent it — saidByApp).
func TestOutside(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	const app = member + "@app:test.notes"
	plans, other := channelOf(t, routes, admin, "plans"), channelOf(t, routes, admin, "other")
	for _, who := range []string{member, third} {
		for _, channel := range []string{plans, other} {
			ok(t, call(t, routes, who, "conversations.join", map[string]string{"channel": channel}), "join")
		}
	}
	said := ok(t, call(t, routes, app, "chat.postMessage", map[string]string{"channel": plans, "text": "Inside"}), "post inside")["ts"].(string)
	ok(t, call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": ids[third], "channel_ids": plans}), "a guest")
	for _, one := range []struct {
		method string
		args   map[string]string
	}{
		{"chat.postMessage", map[string]string{"channel": plans, "text": "Out"}},
		{"chat.postMessage", map[string]string{"channel": ids[third], "text": "Out"}},
		{"chat.update", map[string]string{"channel": plans, "ts": said, "text": "Out"}},
		{"chat.meMessage", map[string]string{"channel": plans, "text": "is out"}},
		{"chat.scheduleMessage", map[string]string{"channel": plans, "text": "Out", "post_at": "4102444800"}},
		{"conversations.setTopic", map[string]string{"channel": plans, "topic": "Out"}},
		{"files.completeUploadExternal", map[string]string{"channel_id": plans, "files": `[{"id":"F0"}]`}},
	} {
		if got := call(t, routes, app, one.method, one.args); got["error"] == "restricted_action" {
			t.Fatalf("an app is kept from saying it where a guest reads: %s %v", one.method, got)
		}
		if rule := AppRule(httptest.NewRequest("POST", Prefix+"api/"+one.method, nil)); rule != account.AppOpen {
			t.Fatalf("%s is asked of an app each time: %q", one.method, rule)
		}
	}
	out := ok(t, call(t, routes, app, "chat.postMessage", map[string]string{"channel": plans, "text": "Out"}), "an app where a guest reads")["ts"].(string)
	line := ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": plans, "latest": out, "inclusive": "true", "limit": "1"}), "history")["messages"].([]any)[0].(map[string]any)
	if line["text"] != "Out" {
		t.Fatalf("an app's message where a guest reads: %v", line)
	}
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": plans, "text": "Out"}), "the person themself")
	_ = other
}
