package messenger

import (
	"strings"
	"testing"
	"time"
)

// A workspace's automated messages and channel prefixes, as Slack's: a
// keyword said as words of its own in a channel gets the workspace's answer
// in its name; the same letters inside another word don't; an answer isn't
// answered. Prefixes start as Slack's three and are added and taken away;
// administrators may keep both to themselves.
func TestAutomated(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	saved := ok(t, call(t, routes, member, "team.autoReplies.save", map[string]string{"keywords": "wifi, the password", "replies": "Ask the desk\nIt's on the wall"}), "save")
	id := saved["auto_reply"].(map[string]any)["id"].(string)
	if list := ok(t, call(t, routes, admin, "team.autoReplies.list", nil), "list")["auto_replies"].([]any); len(list) != 1 {
		t.Fatalf("the automated messages: %v", list)
	}
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "What's the WiFi?"}), "post")
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "wifiless here"}), "post")
	answers := func() []map[string]any {
		found := []map[string]any{}
		for _, raw := range ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": plans}), "history")["messages"].([]any) {
			if one := raw.(map[string]any); one["subtype"] == "slackbot_response" {
				found = append(found, one)
			}
		}
		return found
	}
	var got []map[string]any
	for at := time.Now(); time.Since(at) < 3*time.Second; time.Sleep(20 * time.Millisecond) {
		if got = answers(); len(got) > 0 {
			break
		}
	}
	time.Sleep(100 * time.Millisecond)
	if got = answers(); len(got) != 1 || got[0]["username"] != "Team" || !strings.Contains("Ask the desk It's on the wall", got[0]["text"].(string)) {
		t.Fatalf("the workspace's answers: %v", got)
	}
	ok(t, call(t, routes, member, "team.autoReplies.remove", map[string]string{"id": id}), "remove")

	prefixes := ok(t, call(t, routes, member, "team.channelPrefixes.list", nil), "prefixes")["prefixes"].([]any)
	if len(prefixes) != 3 || prefixes[0].(map[string]any)["prefix"] != "help" || prefixes[0].(map[string]any)["added_by"] != nil {
		t.Fatalf("the first prefixes: %v", prefixes)
	}
	ok(t, call(t, routes, member, "team.channelPrefixes.add", map[string]string{"prefix": "Ops", "description": "Running things"}), "add")
	if got := call(t, routes, member, "team.channelPrefixes.add", map[string]string{"prefix": "ops"}); got["error"] != "already_exists" {
		t.Fatalf("a prefix twice: %v", got)
	}
	if got := call(t, routes, member, "team.channelPrefixes.add", map[string]string{"prefix": "much-too-long"}); got["error"] != "invalid_arguments" {
		t.Fatalf("a prefix past ten letters: %v", got)
	}
	ok(t, call(t, routes, member, "team.channelPrefixes.remove", map[string]string{"prefix": "help"}), "remove")
	if prefixes := ok(t, call(t, routes, member, "team.channelPrefixes.list", nil), "prefixes")["prefixes"].([]any); len(prefixes) != 3 {
		t.Fatalf("after one added and one taken away: %v", prefixes)
	}

	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"auto_replies":"admins"}`}), "rules")
	if got := call(t, routes, member, "team.channelPrefixes.add", map[string]string{"prefix": "x"}); got["error"] != "restricted_action" {
		t.Fatalf("a member where administrators alone change them: %v", got)
	}
}
