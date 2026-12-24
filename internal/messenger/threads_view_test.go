package messenger

import "testing"

// TestThreadsView follows the threads someone began, replied in or was named
// in, and not one they only read or left; each says what of it is unread.
func TestThreadsView(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	say := func(who, text, thread string) string {
		t.Helper()
		return ok(t, call(t, routes, who, "chat.postMessage", map[string]string{"channel": plans, "text": text, "thread_ts": thread}), text)["ts"].(string)
	}
	view := func(who string) []any {
		t.Helper()
		return ok(t, call(t, routes, who, "subscriptions.thread.getView", nil), "getView")["threads"].([]any)
	}
	begun, others := say(admin, "Mine", ""), say(admin, "Not for Mo", "")
	say(admin, "To myself", others)
	say(member, "A reply", begun)
	say(member, "Another", begun)
	threads := view(admin)
	if len(threads) != 2 || threads[0].(map[string]any)["unread_count"] != 2.0 || len(threads[0].(map[string]any)["latest_replies"].([]any)) != 2 || threads[0].(map[string]any)["root_msg"].(map[string]any)["text"] != "Mine" {
		t.Fatalf("the threads of who began them: %v", threads)
	}
	if threads = view(member); len(threads) != 1 || threads[0].(map[string]any)["unread_count"] != 0.0 {
		t.Fatalf("the threads of who replied: %v", threads)
	}
	// Reading one doesn't follow it; being named in it does, unless it was left.
	last := say(admin, "More", others)
	// What waits unread stands before what was replied in later.
	if threads = view(admin); threads[0].(map[string]any)["root_msg"].(map[string]any)["text"] != "Mine" {
		t.Fatalf("the unread thread isn't first: %v", threads)
	}
	ok(t, call(t, routes, admin, "conversations.markAll", nil), "all read")
	if threads = view(admin); threads[0].(map[string]any)["root_msg"].(map[string]any)["text"] == "Mine" || threads[1].(map[string]any)["unread_count"] != 0.0 {
		t.Fatalf("with everything read: %v", threads)
	}
	ok(t, call(t, routes, member, "subscriptions.thread.mark", map[string]string{"channel": plans, "thread_ts": others, "ts": last}), "mark")
	if threads = view(member); len(threads) != 1 {
		t.Fatalf("one only read: %v", threads)
	}
	say(admin, "And <@"+ids[member]+">?", others)
	if threads = view(member); len(threads) != 2 || threads[0].(map[string]any)["unread_count"] != 1.0 {
		t.Fatalf("one they were named in: %v", threads)
	}
	ok(t, call(t, routes, member, "subscriptions.thread.remove", map[string]string{"channel": plans, "thread_ts": others}), "remove")
	say(admin, "Again <@"+ids[member]+">", others)
	if threads = view(member); len(threads) != 1 {
		t.Fatalf("one they left: %v", threads)
	}
	if got := ok(t, call(t, routes, member, "subscriptions.thread.get", map[string]string{"channel": plans, "thread_ts": others}), "get")["subscription"].(map[string]any); got["subscribed"] != false {
		t.Fatalf("whether it is followed: %v", got)
	}
	ok(t, call(t, routes, member, "subscriptions.thread.add", map[string]string{"channel": plans, "thread_ts": others}), "add")
	if threads = view(member); len(threads) != 2 {
		t.Fatalf("one followed again: %v", threads)
	}
}
