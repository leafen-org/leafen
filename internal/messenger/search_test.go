package messenger

import (
	"net/http"
	"testing"
)

// Search as Slack's Web API answers it: words, "phrases" and -words left
// out; in:, from:, has:, is: and days; relevance or time; a page at a time;
// only what the person may read; files by their names.
func TestSearchMethods(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	adminID := ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["user_id"].(string)
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	hidden := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "hidden", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	post := func(who, channel, text, thread string) string {
		t.Helper()
		args := map[string]string{"channel": channel, "text": text}
		if thread != "" {
			args["thread_ts"] = thread
		}
		return ok(t, call(t, routes, who, "chat.postMessage", args), "post")["ts"].(string)
	}
	first := post(admin, plans, "budget plan for the first quarter", "")
	post(admin, plans, "the BUDGET review <https://example.com/r|notes>", "")
	post(admin, plans, "budget follow-up", first)
	post(member, plans, "lunch menu", "")
	post(admin, hidden, "budget secret", "")
	search := func(query string, extra map[string]string) (float64, []any) {
		t.Helper()
		args := map[string]string{"query": query}
		for key, value := range extra {
			args[key] = value
		}
		found := ok(t, call(t, routes, member, "search.messages", args), "search.messages")["messages"].(map[string]any)
		return found["total"].(float64), found["matches"].([]any)
	}
	text := func(match any) string { return match.(map[string]any)["text"].(string) }
	for query, want := range map[string]float64{
		"budget": 3, "budget -review": 2, `"plan for"`: 1, "budget in:#plans": 3, "budget in:#nowhere": 0,
		"has:link budget": 1, "is:thread budget": 2, "on:today budget": 3, "before:2000-01-01 budget": 0,
		"from:<@" + adminID + ">": 3, "from:me": 1, "with:me": 0, "budget with:<@" + adminID + ">": 2,
	} {
		if total, _ := search(query, nil); total != want {
			t.Fatalf("%q found %v, want %v", query, total, want)
		}
	}
	_, newest := search("budget", map[string]string{"sort": "timestamp"})
	_, oldest := search("budget", map[string]string{"sort": "timestamp", "sort_dir": "asc"})
	if text(newest[0]) != "budget follow-up" || text(oldest[0]) != "budget plan for the first quarter" {
		t.Fatalf("by time: %v then %v", text(newest[0]), text(oldest[0]))
	}
	total, page := search("budget", map[string]string{"count": "1", "page": "2"})
	if total != 3 || len(page) != 1 {
		t.Fatalf("the second page: %v %v", total, page)
	}
	match := page[0].(map[string]any)
	if match["channel"].(map[string]any)["name"] != "plans" || match["permalink"] == "" {
		t.Fatalf("a match's channel and link: %v", match)
	}
	if got := call(t, routes, member, "search.messages", map[string]string{"query": " "}); got["error"] != "invalid_arguments" {
		t.Fatalf("an empty search: %v", got)
	}
	// A channel the searcher leaves out is searched only when named.
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "search_exclude", "value": plans}), "leave out")
	if total, _ := search("budget", nil); total != 0 {
		t.Fatalf("a channel left out was searched: %v", total)
	}
	if total, _ := search("budget in:#plans", nil); total != 3 {
		t.Fatalf("a channel left out but named: %v", total)
	}
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "search_exclude", "value": ""}), "leave none out")
	got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "budget-sheet.csv", "length": "3"}), "url")
	if status, _, _ := raw(t, routes, http.MethodPost, got["upload_url"].(string), "a,b"); status != http.StatusOK {
		t.Fatal("upload")
	}
	ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + got["file_id"].(string) + `"}]`, "channel_id": plans}), "complete")
	// The message it came on is found by its kind, and carries it.
	total, page = search("type:spreadsheets", nil)
	if files, _ := page[0].(map[string]any)["files"].([]any); total != 1 || len(files) != 1 || files[0].(map[string]any)["name"] != "budget-sheet.csv" {
		t.Fatalf("a message by its file: %v %v", total, page)
	}
	all := ok(t, call(t, routes, member, "search.all", map[string]string{"query": "budget"}), "search.all")
	if files := all["files"].(map[string]any); files["total"] != float64(1) {
		t.Fatalf("files found: %v", files)
	}
}
