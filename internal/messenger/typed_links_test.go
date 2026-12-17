package messenger

// To go in internal/messenger beside typed_links.go (not run by the worker).

import (
	"strconv"
	"testing"
	"time"
)

// TestTypedLinks: an address an agent writes as words in a message is a link
// as Slack's chat.postMessage makes it — in what it posts, edits and
// schedules — but in code, between < and >, and where asked not to
// (parse=none).
func TestTypedLinks(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	plans := channelOf(t, routes, admin, "plans")
	for _, one := range []struct{ said, parse, kept string }{
		{"see https://example.test/a, then", "", "see <https://example.test/a>, then"},
		{"at www.example.test/w.", "", "at <http://www.example.test/w|www.example.test/w>."},
		{"(https://example.test/wiki/A_(b))", "", "(<https://example.test/wiki/A_(b)>)"},
		{"named <https://example.test/b|here>", "", "named <https://example.test/b|here>"},
		{"code `https://example.test/c` ```https://example.test/d```", "", "code `https://example.test/c` ```https://example.test/d```"},
		{"&lt;https://example.test/e&gt;", "", "&lt;<https://example.test/e>&gt;"},
		{"as written https://example.test/f", "none", "as written https://example.test/f"},
	} {
		args := map[string]string{"channel": plans, "text": one.said}
		if one.parse != "" {
			args["parse"] = one.parse
		}
		posted := ok(t, call(t, routes, admin, "chat.postMessage", args), "post")
		if text := posted["message"].(map[string]any)["text"]; text != one.kept {
			t.Fatalf("posted %q: %q, not %q", one.said, text, one.kept)
		}
		args["ts"] = posted["ts"].(string)
		if text := ok(t, call(t, routes, admin, "chat.update", args), "edit")["text"]; text != one.kept {
			t.Fatalf("edited to %q: %q, not %q", one.said, text, one.kept)
		}
	}
	later := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	scheduled := ok(t, call(t, routes, admin, "chat.scheduleMessage", map[string]string{"channel": plans, "text": "later https://example.test/s", "post_at": later}), "schedule")
	if text := scheduled["message"].(map[string]any)["text"]; text != "later <https://example.test/s>" {
		t.Fatalf("scheduled: %q", text)
	}
}
