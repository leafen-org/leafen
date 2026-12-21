package messenger

import "testing"

// A message keeps the rich text blocks it was sent with and answers them
// in its history; with blocks and no text its text is their words. An edit
// without blocks keeps them, an empty array removes them, and blocks that
// aren't Slack's array of typed objects are refused.
func TestRichTextBlocks(t *testing.T) {
	routes := server(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	made := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "conversations.create")
	plans := made["channel"].(map[string]any)["id"].(string)
	blocks := `[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"bold","style":{"bold":true}}]},` +
		`{"type":"rich_text_list","style":"bullet","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"one"}]}]}]}]`
	link := func(address string) string {
		return `[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"link","url":"` + address + `","text":"notes"}]}]}]`
	}
	for raw, refusal := range map[string]string{`{"type":"rich_text"}`: "invalid_blocks_format", `[{"elements":[]}]`: "invalid_blocks",
		link("file:///etc/hosts"): "invalid_blocks", link("javascript:alert(1)"): "invalid_blocks", link("search-ms:query=x"): "invalid_blocks"} {
		if got := call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "blocks": raw}); got["error"] != refusal {
			t.Fatalf("blocks %s: %v", raw, got)
		}
	}
	// A message's links lead only to web and mail addresses, as the screens draw them.
	for _, address := range []string{"https://leafen.test/plan", "HTTP://leafen.test", "mailto:ada@leafen.test"} {
		ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "blocks": link(address)}), "a link to "+address)
	}
	posted := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "blocks": blocks}), "chat.postMessage")
	ts := posted["ts"].(string)
	message := posted["message"].(map[string]any)
	if message["text"] != "bold\none" {
		t.Fatalf("the text of blocks alone: %q", message["text"])
	}
	read := func() map[string]any {
		history := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans, "limit": "1"}), "conversations.history")
		return history["messages"].([]any)[0].(map[string]any)
	}
	if got, _ := read()["blocks"].([]any); len(got) != 1 || got[0].(map[string]any)["type"] != "rich_text" {
		t.Fatalf("the history's blocks: %v", read()["blocks"])
	}
	ok(t, call(t, routes, admin, "chat.update", map[string]string{"channel": plans, "ts": ts, "text": "*bold*"}), "chat.update")
	if got := read(); got["blocks"] != nil || got["text"] != "*bold*" {
		t.Fatalf("an edit of words alone kept the blocks that hide them: %v", got)
	}
	ok(t, call(t, routes, admin, "chat.update", map[string]string{"channel": plans, "ts": ts, "blocks": blocks}), "chat.update")
	ok(t, call(t, routes, admin, "chat.update", map[string]string{"channel": plans, "ts": ts, "text": "plain", "blocks": "[]"}), "chat.update")
	if got := read(); got["blocks"] != nil || got["text"] != "plain" {
		t.Fatalf("an edit with no blocks kept them: %v", got)
	}
}
