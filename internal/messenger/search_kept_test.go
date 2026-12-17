package messenger

import (
	"testing"
)

// What a search keeps to beside its words, as Slack's filters turn it on:
// direct messages, what the searcher saved or was told of, reactions by
// anyone or by them, kinds of files, whole words alone — each with words and
// alone, and only of what they may read.
func TestSearchKeepsTo(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	open, aside := channelOf(t, routes, admin, "open"), channelOf(t, routes, admin, "aside")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": open}), "join")
	direct := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": memberID}), "open")["channel"].(map[string]any)["id"].(string)
	post := func(who, channel, text string) string {
		t.Helper()
		return ok(t, call(t, routes, who, "chat.postMessage", map[string]string{"channel": channel, "text": text}), "post")["ts"].(string)
	}
	called := post(admin, open, "budget for <@"+memberID+">")
	cheered := post(admin, open, "budget planning")
	post(admin, direct, "budget between us")
	post(admin, aside, "budget aside")
	ok(t, call(t, routes, member, "stars.add", map[string]string{"channel": open, "timestamp": cheered}), "stars.add")
	ok(t, call(t, routes, member, "reactions.add", map[string]string{"channel": open, "timestamp": cheered, "name": "tada"}), "reactions.add")
	ok(t, call(t, routes, admin, "reactions.add", map[string]string{"channel": open, "timestamp": called, "name": "wave::skin-tone-3"}), "reactions.add")
	found := func(args map[string]string) float64 {
		t.Helper()
		return ok(t, call(t, routes, member, "search.messages", args), "search.messages")["messages"].(map[string]any)["total"].(float64)
	}
	for query, want := range map[string]float64{
		"budget": 4, "budget is:dm": 1, "is:dm": 1,
		"budget is:saved": 1, "is:saved": 1, "is:saved is:dm": 0, "is:todo": 0,
		"budget in:activity": 2, "in:activity is:saved": 0,
		"has::tada:": 1, "budget has::tada:": 1, "hasmy::tada:": 1, "has::wave:": 1, "hasmy::wave:": 0, "budget hasmy::wave:": 0,
		"type:images": 0, "budget type:images": 0, "budget has:nothing": 0,
	} {
		if total := found(map[string]string{"query": query}); total != want {
			t.Errorf("%q found %v, want %v", query, total, want)
		}
	}
	// What is found carries its reactions, as in its conversation.
	match := ok(t, call(t, routes, member, "search.messages", map[string]string{"query": "hasmy::tada:"}), "search.messages")["messages"].(map[string]any)["matches"].([]any)[0].(map[string]any)
	if reactions, _ := match["reactions"].([]any); len(reactions) != 1 || reactions[0].(map[string]any)["name"] != "tada" {
		t.Errorf("a match's reactions: %v", match["reactions"])
	}
	if total := found(map[string]string{"query": "budget", "only_my_channels": "true"}); total != 3 {
		t.Errorf("of their own channels: %v", total)
	}
	if whole, start := found(map[string]string{"query": "plan", "exact": "true"}), found(map[string]string{"query": "plan"}); whole != 0 || start != 1 {
		t.Errorf("whole words: %v of %v", whole, start)
	}
}
