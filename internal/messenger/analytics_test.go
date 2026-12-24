package messenger

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A workspace's analytics: a day's writing, reading and reactions count on the
// people and the channel of the next day's pages, and admin.analytics.getFile
// hands the day out as gzip JSON lines; members don't read them, and a day not
// over isn't there.
func TestAnalytics(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	said := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "one"}), "post")["ts"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "two"}), "post")
	ok(t, call(t, routes, member, "conversations.mark", map[string]string{"channel": plans, "ts": said}), "mark")
	ok(t, call(t, routes, member, "reactions.add", map[string]string{"channel": plans, "timestamp": said, "name": "tada"}), "react")

	today := time.Now().UTC().Format(dayLayout)
	if got := call(t, routes, admin, "admin.analytics.getFile", map[string]string{"type": "member", "date": today}); got["error"] != "file_not_yet_available" {
		t.Fatalf("a day not over: %v", got)
	}
	service.web.now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	if got := call(t, routes, member, "analytics.members", nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member reading the analytics: %v", got)
	}

	overview := ok(t, call(t, routes, admin, "analytics.overview", nil), "overview")
	days := overview["days"].([]any)
	last := days[len(days)-1].(map[string]any)
	// Everyone who read a conversation today is active: the two here, and whoever joining read #general.
	if overview["date"] != today || last["daily"].(float64) < 2 || last["posters_daily"] != float64(1) || last["messages"] != float64(2) {
		t.Fatalf("the overview's last day: %v %v", overview["date"], last)
	}
	if sent := overview["sent"].(map[string]any); sent["public"] != float64(2) {
		t.Fatalf("where messages were written: %v", overview["sent"])
	}

	rows := map[string]map[string]any{}
	for _, raw := range ok(t, call(t, routes, admin, "analytics.members", nil), "members")["members"].([]any) {
		row := raw.(map[string]any)
		rows[row["user_id"].(string)] = row
	}
	if one := rows[ids[admin]]; one["messages_posted"] != float64(2) || one["active_days"] != float64(1) || one["active_days_desktop"] != float64(1) {
		t.Fatalf("the admin's use: %v", one)
	}
	if one := rows[ids[member]]; one["messages_posted"] != float64(0) || one["active_days"] != float64(1) || one["reactions_added"] != float64(1) {
		t.Fatalf("the member's use: %v", one)
	}

	channels := ok(t, call(t, routes, admin, "analytics.channels", nil), "channels")["channels"].([]any)
	found := false
	for _, raw := range channels {
		if row := raw.(map[string]any); row["channel_id"] == plans {
			found = true
			// Both read it: the one who wrote there too. The lines the messenger
			// writes itself, who joined, are messages beside the people's.
			if row["messages_posted_by_members"] != float64(2) || row["messages_posted"].(float64) <= 2 || row["members_who_posted"] != float64(1) || row["members_who_viewed"] != float64(2) || row["members_who_reacted"] != float64(1) {
				t.Fatalf("the channel's use: %v", row)
			}
		}
	}
	if !found {
		t.Fatalf("the channel isn't on the page: %v", channels)
	}

	// The day as the Web API's file: gzip, one JSON object a line.
	form := url.Values{"type": {"member"}, "date": {today}}
	request := httptest.NewRequest(http.MethodPost, "/messenger/api/admin.analytics.getFile", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("X-Test-Account", admin)
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	if response.Header().Get("Content-Type") != "application/gzip" {
		t.Fatalf("the file's kind: %q %s", response.Header().Get("Content-Type"), response.Body.String())
	}
	unzipped, err := gzip.NewReader(bytes.NewReader(response.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	all, _ := io.ReadAll(unzipped)
	lines := strings.Split(strings.TrimSpace(string(all)), "\n")
	byUser := map[string]map[string]any{}
	for _, line := range lines {
		one := map[string]any{}
		if err := json.Unmarshal([]byte(line), &one); err != nil {
			t.Fatalf("a line of the file: %q", line)
		}
		byUser[one["user_id"].(string)] = one
	}
	if one := byUser[ids[admin]]; one["is_active"] != true || one["messages_posted_count"] != float64(2) || one["is_active_desktop"] != true {
		t.Fatalf("the admin's line of the day's file: %s", all)
	}
	if one := byUser[ids[member]]; one["is_active"] != true || one["messages_posted_count"] != float64(0) || one["reactions_added_count"] != float64(1) {
		t.Fatalf("the member's line of the day's file: %s", all)
	}
}
