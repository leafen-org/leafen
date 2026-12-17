package messenger

import (
	"slices"
	"testing"
)

// A search answers in Slack's shape: each kind's matches with paging and
// pagination, a message found with its iid and score, and a file found
// whole, as files.info has it — where it shows and its permalink.
func TestSearchAnswersAsSlack(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin = "admin00000000001"
	plans := channelOf(t, routes, admin, "plans")
	for _, text := range []string{"zebra one", "zebra two"} {
		ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": text}), "post")
	}
	file := textFile(t, routes, admin, plans, "zebra.txt", "synthetic")

	messages := ok(t, call(t, routes, admin, "search.messages", map[string]string{"query": "zebra", "count": "1"}), "search.messages")["messages"].(map[string]any)
	pagination, _ := messages["pagination"].(map[string]any)
	for name, want := range map[string]float64{"first": 1, "last": 1, "page": 1, "page_count": 2, "per_page": 1, "total_count": 2} {
		if pagination[name] != want {
			t.Fatalf("pagination's %s: %v", name, pagination)
		}
	}
	if paging := messages["paging"].(map[string]any); paging["pages"] != float64(2) || paging["total"] != float64(2) {
		t.Fatalf("paging: %v", paging)
	}
	match := messages["matches"].([]any)[0].(map[string]any)
	if iid, _ := match["iid"].(string); len(iid) != 36 || match["score"] == nil || match["channel"].(map[string]any)["is_shared"] != false {
		t.Fatalf("a message found: %v", match)
	}

	files := ok(t, call(t, routes, admin, "search.files", map[string]string{"query": "zebra"}), "search.files")["files"].(map[string]any)
	if files["pagination"] == nil {
		t.Fatalf("the files' pagination: %v", files)
	}
	found := files["matches"].([]any)[0].(map[string]any)
	channels, _ := found["channels"].([]any)
	if found["id"] != file || !slices.Contains(channels, any(plans)) || found["shares"] == nil || found["permalink"] == "" || found["is_public"] != true {
		t.Fatalf("a file found: %v", found)
	}
}
