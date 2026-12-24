package messenger

import "testing"

// A draft is kept a place (a conversation, or a thread in it): made again
// there it is the same draft, changed and listed with its blocks, let go by
// a message sent there or deleted; the sent list has the newest of one's
// own messages a place, a thread's apart from its channel's.
func TestDraftsAndSent(t *testing.T) {
	routes := server(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	made := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "conversations.create")
	plans := made["channel"].(map[string]any)["id"].(string)
	blocks := `[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"half a thought"}]}]}]`
	place := `[{"channel_id":"` + plans + `"}]`
	if got := call(t, routes, admin, "drafts.create", map[string]string{"destinations": `[]`, "blocks": blocks}); got["error"] != "invalid_destinations" {
		t.Fatalf("a draft with no place: %v", got)
	}
	first := ok(t, call(t, routes, admin, "drafts.create", map[string]string{"destinations": place, "blocks": blocks}), "drafts.create")
	id := first["draft"].(map[string]any)["id"].(string)
	again := ok(t, call(t, routes, admin, "drafts.create", map[string]string{"destinations": place, "blocks": blocks, "text": "half a thought more"}), "drafts.create")
	if again["draft"].(map[string]any)["id"] != id {
		t.Fatalf("a second draft in one place: %v then %v", first, again)
	}
	ok(t, call(t, routes, admin, "drafts.update", map[string]string{"draft_id": id, "text": "a whole thought"}), "drafts.update")
	listed := ok(t, call(t, routes, admin, "drafts.list", nil), "drafts.list")["drafts"].([]any)
	if len(listed) != 1 || listed[0].(map[string]any)["text"] != "a whole thought" {
		t.Fatalf("the drafts: %v", listed)
	}
	sent := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "first"}), "chat.postMessage")
	if listed := ok(t, call(t, routes, admin, "drafts.list", nil), "drafts.list")["drafts"].([]any); len(listed) != 0 {
		t.Fatalf("a message sent there kept the draft: %v", listed)
	}
	if got := call(t, routes, admin, "drafts.delete", map[string]string{"draft_id": id}); got["error"] != "draft_not_found" {
		t.Fatalf("deleting a gone draft: %v", got)
	}
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "a reply", "thread_ts": sent["ts"].(string)}), "chat.postMessage")
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "second"}), "chat.postMessage")
	list := ok(t, call(t, routes, admin, "chat.sentMessages.list", nil), "chat.sentMessages.list")["messages"].([]any)
	texts := []string{}
	for _, raw := range list {
		texts = append(texts, raw.(map[string]any)["text"].(string))
	}
	if len(texts) != 2 || texts[0] != "second" || texts[1] != "a reply" {
		t.Fatalf("the sent list: %v", texts)
	}
	// A page at a time, as the Web API's lists: has_more and the next cursor,
	// the last page ending them.
	page := ok(t, call(t, routes, admin, "chat.sentMessages.list", map[string]string{"limit": "1"}), "chat.sentMessages.list")
	next := page["response_metadata"].(map[string]any)["next_cursor"].(string)
	if page["has_more"] != true || next == "" || page["messages"].([]any)[0].(map[string]any)["text"] != "second" {
		t.Fatalf("the sent list's first page: %v", page)
	}
	page = ok(t, call(t, routes, admin, "chat.sentMessages.list", map[string]string{"limit": "1", "cursor": next}), "chat.sentMessages.list")
	if page["has_more"] != false || page["response_metadata"].(map[string]any)["next_cursor"] != "" ||
		page["messages"].([]any)[0].(map[string]any)["text"] != "a reply" {
		t.Fatalf("the sent list's last page: %v", page)
	}
	if got := call(t, routes, admin, "chat.sentMessages.list", map[string]string{"cursor": "nonsense"}); got["error"] != "invalid_cursor" {
		t.Fatalf("a cursor it never gave: %v", got)
	}
}
