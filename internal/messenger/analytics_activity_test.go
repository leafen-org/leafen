package messenger

import (
	"testing"
	"time"
)

// A day's activity of members and channels, as Slack's
// admin.analytics.members.activity and channels.activity: the day's counts
// by ID, a page at a time, the private channels on asking; a day not over
// isn't there. And admin.analytics.messages.activity: what became of a
// channel's messages.
func TestAnalyticsActivity(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	said := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "one"}), "post")["ts"].(string)
	ok(t, call(t, routes, member, "reactions.add", map[string]string{"channel": plans, "timestamp": said, "name": "tada"}), "react")
	hidden := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "hidden", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)

	today := time.Now().UTC().Format(dayLayout)
	if got := call(t, routes, admin, "admin.analytics.members.activity", map[string]string{"date": today}); got["error"] != "data_not_available_for_date" {
		t.Fatalf("a day not over: %v", got)
	}
	service.web.now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	if got := call(t, routes, member, "admin.analytics.members.activity", nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member reading it: %v", got)
	}

	day := ok(t, call(t, routes, admin, "admin.analytics.members.activity", map[string]string{"limit": "1"}), "members")
	if day["date"] != today || day["available_date_range"].(map[string]any)["end_date"] != today || day["total_count"].(float64) < 2 {
		t.Fatalf("the day: %v", day)
	}
	first := day["members"].([]any)[0].(map[string]any)
	next := day["response_metadata"].(map[string]any)["next_cursor"].(string)
	if next != first["user_id"] {
		t.Fatalf("the next page's cursor: %v", day)
	}
	rows := map[string]map[string]any{}
	for cursor := ""; ; {
		page := ok(t, call(t, routes, admin, "admin.analytics.members.activity", map[string]string{"limit": "1", "cursor": cursor}), "page")
		for _, raw := range page["members"].([]any) {
			row := raw.(map[string]any)
			rows[row["user_id"].(string)] = row
		}
		more, _ := page["response_metadata"].(map[string]any)
		if cursor, _ = more["next_cursor"].(string); cursor == "" {
			break
		}
	}
	if one := rows[ids[admin]]; one["message_count"] != float64(1) || one["active_day_count"] != float64(1) || one["is_primary_owner"] != true {
		t.Fatalf("the admin's day: %v", one)
	}
	if one := rows[ids[member]]; one["message_count"] != float64(0) || one["reaction_count"] != float64(1) || one["account_type"] != "member" {
		t.Fatalf("the member's day: %v", one)
	}
	guests := ok(t, call(t, routes, admin, "admin.analytics.members.activity", map[string]string{"member_types": "single_channel_guests"}), "guests")
	if guests["total_count"] != float64(0) {
		t.Fatalf("guests: %v", guests)
	}

	channels := func(privacy string) map[string]map[string]any {
		t.Helper()
		found := map[string]map[string]any{}
		for _, raw := range ok(t, call(t, routes, admin, "admin.analytics.channels.activity", map[string]string{"privacy": privacy}), "channels")["channels"].([]any) {
			row := raw.(map[string]any)
			found[row["channel_id"].(string)] = row
		}
		return found
	}
	public := channels("")
	if one := public[plans]; one == nil || one["member_message_count"] != float64(1) || one["message_count"].(float64) <= 1 || one["members_who_reacted_count"] != float64(1) {
		t.Fatalf("the channel's day: %v", public)
	}
	if _, there := public[hidden]; there {
		t.Fatal("a private channel among the public ones")
	}
	if _, there := channels("private")[hidden]; !there {
		t.Fatal("the private channel isn't among the private ones")
	}
	if got := call(t, routes, admin, "admin.analytics.channels.activity", map[string]string{"channel_ids": "C0NOTONE"}); got["error"] != "invalid_arguments" {
		t.Fatalf("a channel that isn't one: %v", got)
	}

	// What became of each message: reacted to, shared elsewhere, read up to
	// by the member (its writer not counted), the newest first, a page at a time.
	ok(t, call(t, routes, member, "conversations.mark", map[string]string{"channel": plans, "ts": said}), "read")
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": hidden, "users": ids[member]}), "invite")
	ok(t, call(t, routes, member, "chat.shareMessage", map[string]string{"channel": plans, "timestamp": said, "share_channel": hidden}), "share")
	later := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "two"}), "post")["ts"].(string)
	page := ok(t, call(t, routes, admin, "admin.analytics.messages.activity", map[string]string{"channel": plans, "limit": "1"}), "messages")
	newest := page["message_activities"].([]any)[0].(map[string]any)
	if newest["timestamp"] != later || newest["unique_user_views_count"] != float64(0) {
		t.Fatalf("the newest: %v", page)
	}
	cursor := page["response_metadata"].(map[string]any)["next_cursor"].(string)
	older := ok(t, call(t, routes, admin, "admin.analytics.messages.activity", map[string]string{"channel": plans, "cursor": cursor}), "older")["message_activities"].([]any)
	one := older[0].(map[string]any)
	if one["timestamp"] != said || one["unique_user_reactions_count"] != float64(1) || one["unique_user_shares_count"] != float64(1) || one["unique_user_views_count"] != float64(1) {
		t.Fatalf("what became of it: %v", older)
	}
	if got := call(t, routes, member, "admin.analytics.messages.activity", map[string]string{"channel": plans}); got["error"] != "not_an_admin" {
		t.Fatalf("a member reading it: %v", got)
	}
}

// The analytics' metadata: the members, the channels with their counts, and
// a channel's messages without their words.
func TestAnalyticsMetadata(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "plans")
	ts := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": "synthetic twelve"}), "post")["ts"].(string)
	ok(t, call(t, routes, admin, "reactions.add", map[string]string{"channel": channel, "timestamp": ts, "name": "eyes"}), "react")
	if got := call(t, routes, member, "admin.analytics.members.metadata", nil); got["ok"] == true {
		t.Fatalf("a member: %v", got)
	}
	members := ok(t, call(t, routes, admin, "admin.analytics.members.metadata", map[string]string{"limit": "1"}), "members")
	if rows := members["members"].([]any); len(rows) != 1 || members["response_metadata"] == nil {
		t.Fatalf("members: %v", members)
	}
	channels := ok(t, call(t, routes, admin, "admin.analytics.channels.metadata", map[string]string{"query": "plan"}), "channels")["channels"].([]any)
	if len(channels) != 1 || channels[0].(map[string]any)["channel_id"] != channel || channels[0].(map[string]any)["total_member_count"] == nil {
		t.Fatalf("channels: %v", channels)
	}
	messages := ok(t, call(t, routes, admin, "admin.analytics.messages.metadata", map[string]string{"channel": channel}), "messages")["messages"].([]any)
	var found map[string]any
	for _, one := range messages {
		if one.(map[string]any)["ts"] == ts {
			found = one.(map[string]any)
		}
	}
	if found == nil || found["text_character_count"] != float64(16) || found["user_id"] != ids[admin] || found["text"] != nil || len(found["reactions"].([]any)) != 1 {
		t.Fatalf("the message: %v", found)
	}
}
