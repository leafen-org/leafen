package messenger

import (
	"strings"
	"testing"
)

// A message's link opens it in its conversation at the server's public
// address, as Slack's: /messenger/archives/<channel>/p<time without the
// dot>, a reply kept in its thread with ?thread_ts=…&cid=…, a reply also
// sent to the channel without them; it is given only to someone who reads
// the conversation, for a message that is there.
func TestMessageLinks(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	secret := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "secret", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	parent := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "parent"}), "post")["ts"].(string)
	reply := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "reply", "thread_ts": parent}), "post")["ts"].(string)
	also := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "also", "thread_ts": parent, "reply_broadcast": "true"}), "post")["ts"].(string)

	link := func(who, channel, ts string) map[string]any {
		return call(t, routes, who, "chat.getPermalink", map[string]string{"channel": channel, "message_ts": ts})
	}
	got := ok(t, link(member, plans, parent), "chat.getPermalink")
	if want := "https://leafen.test/messenger/archives/" + plans + "/p" + strings.ReplaceAll(parent, ".", ""); got["permalink"] != want || got["channel"] != plans {
		t.Fatalf("a message's link: %v, want %s", got, want)
	}
	if got := ok(t, link(admin, plans, reply), "chat.getPermalink")["permalink"].(string); !strings.HasSuffix(got, "?thread_ts="+parent+"&cid="+plans) {
		t.Fatalf("a reply's link: %s", got)
	}
	if got := ok(t, link(admin, plans, also), "chat.getPermalink")["permalink"].(string); strings.Contains(got, "thread_ts") {
		t.Fatalf("a reply sent to the channel too: %s", got)
	}
	inside := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": secret, "text": "inside"}), "post")["ts"].(string)
	if got := link(member, secret, inside); got["error"] != "channel_not_found" {
		t.Fatalf("a link from a private channel one isn't in: %v", got)
	}
	if got := link(admin, plans, "1.000001"); got["error"] != "message_not_found" {
		t.Fatalf("a message that isn't there: %v", got)
	}
	ok(t, call(t, routes, admin, "chat.delete", map[string]string{"channel": plans, "ts": also}), "chat.delete")
	if got := link(admin, plans, also); got["error"] != "message_not_found" {
		t.Fatalf("a deleted message: %v", got)
	}
}
