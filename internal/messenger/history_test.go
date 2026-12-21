package messenger

import (
	"strconv"
	"testing"
)

// conversations.history reads any part of a conversation as Slack's does:
// up to a message (latest, with inclusive taking it too) and back by the
// cursor, on from a message (oldest alone reads the oldest after it first,
// newest first in the page, its cursor reading on), between two messages,
// and refuses a time it can't read.
func TestHistoryRanges(t *testing.T) {
	routes := server(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	made := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "conversations.create")
	plans := made["channel"].(map[string]any)["id"].(string)
	var ts []string
	for n := range 10 {
		posted := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "m" + strconv.Itoa(n)}), "chat.postMessage")
		ts = append(ts, posted["ts"].(string))
	}
	read := func(args map[string]string) ([]string, bool, string) {
		t.Helper()
		args["channel"] = plans
		answer := ok(t, call(t, routes, admin, "conversations.history", args), "conversations.history")
		var texts []string
		for _, raw := range answer["messages"].([]any) {
			texts = append(texts, raw.(map[string]any)["text"].(string))
		}
		// Where the next page starts is said while there is one, as Slack's.
		metadata, _ := answer["response_metadata"].(map[string]any)
		cursor, _ := metadata["next_cursor"].(string)
		if more := answer["has_more"] == true; more != (cursor != "") {
			t.Fatalf("more: %v, the next page at %q", more, cursor)
		}
		return texts, answer["has_more"] == true, cursor
	}
	same := func(got []string, want ...string) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}

	page, more, cursor := read(map[string]string{"latest": ts[5], "inclusive": "true", "limit": "3"})
	if !same(page, "m5", "m4", "m3") || !more {
		t.Fatalf("up to m5 taking it: %v %v", page, more)
	}
	// The channel's first line, its maker joining, is older still.
	page, more, _ = read(map[string]string{"cursor": cursor, "limit": "3"})
	if !same(page, "m2", "m1", "m0") || !more {
		t.Fatalf("back from m3: %v %v", page, more)
	}
	page, _, _ = read(map[string]string{"latest": ts[5], "limit": "2"})
	if !same(page, "m4", "m3") {
		t.Fatalf("up to m5 without it: %v", page)
	}
	page, more, cursor = read(map[string]string{"oldest": ts[5], "limit": "3"})
	if !same(page, "m8", "m7", "m6") || !more {
		t.Fatalf("on from m5: %v %v", page, more)
	}
	page, more, _ = read(map[string]string{"cursor": cursor, "limit": "3"})
	if !same(page, "m9") || more {
		t.Fatalf("on from m8: %v %v", page, more)
	}
	page, _, _ = read(map[string]string{"oldest": ts[5], "inclusive": "1", "limit": "2"})
	if !same(page, "m6", "m5") {
		t.Fatalf("on from m5 taking it: %v", page)
	}
	page, more, _ = read(map[string]string{"oldest": ts[2], "latest": ts[6], "limit": "10"})
	if !same(page, "m5", "m4", "m3") || more {
		t.Fatalf("between m2 and m6: %v %v", page, more)
	}
	// A last_read before anything is read ("0.000000") bounds nothing.
	page, _, _ = read(map[string]string{"oldest": "0.000000", "limit": "2"})
	if len(page) != 2 {
		t.Fatalf("from zero: %v", page)
	}
	for name, refusal := range map[string]string{"latest": "invalid_ts_latest", "oldest": "invalid_ts_oldest", "cursor": "invalid_cursor"} {
		if got := call(t, routes, admin, "conversations.history", map[string]string{"channel": plans, name: "soon"}); got["error"] != refusal {
			t.Fatalf("%s soon: %v", name, got)
		}
	}
}
