package messenger

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// What calls on a person reaches their activity, one item per what it is
// about: an invitation, a mention by name, one of everyone, a reaction to
// their message, a reply in their thread, a direct message, a reminder;
// reading the channel reads its mentions, items are marked and cleared by
// key, and a deleted message's or withdrawn reaction's item goes.
func TestActivity(t *testing.T) {
	routes, service := serverWith(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ids := map[string]string{}
	for _, who := range []string{member, third} {
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
		ok(t, call(t, routes, who, "team.info", nil), "team.info")
	}
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": ids[member] + "," + ids[third]}), "invite")
	// What one writes in a channel reads it up to there, so the person's own
	// message comes first.
	mine := ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": plans, "text": "mine"}), "post")["ts"].(string)
	ok(t, call(t, routes, third, "reactions.add", map[string]string{"channel": plans, "timestamp": mine, "name": "eyes"}), "react")
	ok(t, call(t, routes, member, "reactions.add", map[string]string{"channel": plans, "timestamp": mine, "name": "tada"}), "react")
	reply := ok(t, call(t, routes, third, "chat.postMessage", map[string]string{"channel": plans, "thread_ts": mine, "text": "a reply"}), "reply")["ts"].(string)
	named := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "hi <@" + ids[member] + ">"}), "post")["ts"].(string)
	everyone := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "<!channel> heads up"}), "post")["ts"].(string)
	talk := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": ids[member]}), "open")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": talk, "text": "a word"}), "dm")

	read := func(args map[string]string) (map[string]map[string]any, float64) {
		t.Helper()
		answer := ok(t, call(t, routes, member, "activity.feed", args), "activity.feed")
		items := map[string]map[string]any{}
		for _, raw := range answer["items"].([]any) {
			item := raw.(map[string]any)
			body := item["item"].(map[string]any)
			items[body["type"].(string)] = item
		}
		return items, answer["unread_count"].(float64)
	}
	items, unread := read(nil)
	for _, kind := range []string{"internal_channel_invite", "at_user", "at_channel", "message_reaction", "thread_v2", "dm"} {
		if items[kind] == nil || items[kind]["is_unread"] != true {
			t.Fatalf("%s: %v", kind, items)
		}
	}
	// A reaction is on the list, unread, but never badges.
	if len(items) != 6 || unread != 5 {
		t.Fatalf("items %d, unread %v: %v", len(items), unread, items)
	}
	body := func(kind string) map[string]any { return items[kind]["item"].(map[string]any) }
	if body("at_user")["message"].(map[string]any)["ts"] != named || body("at_channel")["message"].(map[string]any)["ts"] != everyone {
		t.Fatalf("mentions: %v %v", body("at_user"), body("at_channel"))
	}
	if body("message_reaction")["reaction"] != "eyes" || body("message_reaction")["user"] != ids[third] {
		t.Fatalf("the reaction: %v", body("message_reaction"))
	}
	if body("thread_v2")["message"].(map[string]any)["ts"] != reply || body("internal_channel_invite")["channel"] != plans {
		t.Fatalf("the thread or invitation: %v %v", body("thread_v2"), body("internal_channel_invite"))
	}
	// Nobody hears of their own: the reply's author has no thread item, but of
	// the channel what calls on another there.
	if others := ok(t, call(t, routes, third, "activity.feed", nil), "feed")["items"].([]any); len(others) != 3 {
		t.Fatalf("third's: %v", others)
	}
	if picked, _ := read(map[string]string{"types": "at_user,at_channel"}); len(picked) != 2 {
		t.Fatalf("picked: %v", picked)
	}
	if got := call(t, routes, member, "activity.feed", map[string]string{"types": "nonsense"}); got["error"] != "invalid_types" {
		t.Fatalf("a kind it doesn't know: %v", got)
	}

	// Reading the channel reads its mentions, not the thread nor the reaction.
	ok(t, call(t, routes, member, "conversations.mark", map[string]string{"channel": plans, "ts": everyone}), "mark")
	items, unread = read(nil)
	if items["at_user"]["is_unread"] != false || items["at_channel"]["is_unread"] != false || items["thread_v2"]["is_unread"] != true || unread != 3 {
		t.Fatalf("after reading the channel (%v): %v", unread, items)
	}
	ok(t, call(t, routes, member, "subscriptions.thread.mark", map[string]string{"channel": plans, "thread_ts": mine, "ts": reply}), "thread.mark")
	if items, _ = read(nil); items["thread_v2"]["is_unread"] != false {
		t.Fatalf("the read thread: %v", items["thread_v2"])
	}
	key := func(kind string) string { return items[kind]["key"].(string) }
	ok(t, call(t, routes, member, "activity.mark", map[string]string{"keys": key("thread_v2"), "mark": "unread"}), "unread")
	ok(t, call(t, routes, member, "activity.mark", map[string]string{"keys": key("message_reaction"), "mark": "clear"}), "clear")
	items, unread = read(nil)
	if items["thread_v2"]["is_unread"] != true || items["message_reaction"] != nil || unread != 3 {
		t.Fatalf("after marking (%v): %v", unread, items)
	}
	if cleared, _ := read(map[string]string{"cleared": "1"}); len(cleared) != 1 || cleared["message_reaction"] == nil {
		t.Fatalf("the cleared: %v", cleared)
	}
	if only, _ := read(map[string]string{"unread_only": "1"}); len(only) != 3 || only["at_user"] != nil {
		t.Fatalf("unread alone: %v", only)
	}

	// A withdrawn reaction's item goes when nobody else's is left; a deleted
	// message's goes.
	ok(t, call(t, routes, third, "reactions.remove", map[string]string{"channel": plans, "timestamp": mine, "name": "eyes"}), "unreact")
	if cleared, _ := read(map[string]string{"cleared": "1"}); len(cleared) != 0 {
		t.Fatalf("a withdrawn reaction stays: %v", cleared)
	}
	ok(t, call(t, routes, admin, "chat.delete", map[string]string{"channel": plans, "ts": named}), "delete")
	if items, _ = read(nil); items["at_user"] != nil {
		t.Fatalf("a deleted mention stays: %v", items["at_user"])
	}

	// Clearing through an item clears it and every older one.
	ok(t, call(t, routes, member, "activity.mark", map[string]string{"through": key("thread_v2"), "mark": "clear"}), "clear through")
	if items, _ = read(nil); items["thread_v2"] != nil || items["internal_channel_invite"] != nil || items["dm"] == nil || items["at_channel"] == nil {
		t.Fatalf("after clearing through: %v", items)
	}

	// A to-do's reminder comes on its due time.
	due := strconv.FormatInt(time.Now().Add(time.Minute).Unix(), 10)
	ok(t, call(t, routes, member, "todos.create", map[string]string{"channel_id": plans, "message_ts": mine, "date_due": due}), "todos.create")
	data := service.Data()
	if early, err := data.DueReminders(context.Background(), time.Now()); err != nil || len(early) != 0 {
		t.Fatalf("early: %v %v", early, err)
	}
	reminders, err := data.DueReminders(context.Background(), time.Now().Add(2*time.Minute))
	if err != nil || len(reminders) != 1 {
		t.Fatalf("due: %v %v", reminders, err)
	}
	if err := data.Write(context.Background(), func(writer *store.Writer) error { return writer.Remind(reminders[0]) }); err != nil {
		t.Fatal(err)
	}
	if again, _ := data.DueReminders(context.Background(), time.Now().Add(2*time.Minute)); len(again) != 0 {
		t.Fatalf("a reminder twice: %v", again)
	}
	items, _ = read(nil)
	if items["reminder"] == nil || items["reminder"]["item"].(map[string]any)["todo"].(map[string]any)["channel_id"] != plans {
		t.Fatalf("the reminder: %v", items["reminder"])
	}
}

// How a person hears of a channel: set to every new post, its newest post
// is on their activity; muted, nothing but what calls on them; their
// keywords call on them too; and what they chose not to see there leaves
// it.
func TestChannelNotifications(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	id := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": id}), "invite")
	kinds := func() (map[string]map[string]any, float64) {
		t.Helper()
		answer := ok(t, call(t, routes, member, "activity.feed", nil), "activity.feed")
		items := map[string]map[string]any{}
		for _, raw := range answer["items"].([]any) {
			item := raw.(map[string]any)
			items[item["item"].(map[string]any)["type"].(string)] = item
		}
		return items, answer["unread_count"].(float64)
	}
	post := func(text string) string {
		t.Helper()
		return ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": text}), "post")["ts"].(string)
	}

	// A channel left at a default of every new post has its newest on the
	// activity, read with the channel; at one of mentions it has none, unless
	// it is set so itself.
	said := post("nothing for anyone")
	if items, unread := kinds(); items["channel_post"] == nil || items["channel_post"]["is_unread"] != true || unread != 2 {
		t.Fatalf("a default channel's post (%v unread): %v", unread, items)
	}
	ok(t, call(t, routes, member, "conversations.mark", map[string]string{"channel": plans, "ts": said}), "read")
	if items, unread := kinds(); items["channel_post"]["is_unread"] != false || unread != 1 {
		t.Fatalf("read with its channel (%v unread): %v", unread, items)
	}
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "notify_default", "value": "mentions"}), "mentions alone")
	if items, _ := kinds(); items["channel_post"] != nil {
		t.Fatalf("a post of a channel heard of by mentions: %v", items)
	}
	ok(t, call(t, routes, member, "users.prefs.setNotifications", map[string]string{"channel_id": plans, "name": "desktop", "value": "everything"}), "desktop")
	post("first news")
	newest := post("second news")
	items, _ := kinds()
	if items["channel_post"] == nil || items["channel_post"]["item"].(map[string]any)["message"].(map[string]any)["ts"] != newest {
		t.Fatalf("every new post: %v", items["channel_post"])
	}
	// Cleared, it comes back with the next post.
	mark := func(how string) {
		t.Helper()
		ok(t, call(t, routes, member, "activity.mark", map[string]string{"keys": items["channel_post"]["key"].(string), "mark": how}), how)
	}
	mark("clear")
	if items, _ := kinds(); items["channel_post"] != nil {
		t.Fatalf("a cleared channel: %v", items)
	}
	mark("unread")
	if items, unread := kinds(); items["channel_post"]["is_unread"] != true || items["channel_post"]["unread_count"] != 2.0 || unread != 2 {
		t.Fatalf("put back unread (%v): %v", unread, items)
	}
	mark("clear")
	newest = post("more news")
	if items, _ = kinds(); items["channel_post"] == nil || items["channel_post"]["item"].(map[string]any)["message"].(map[string]any)["ts"] != newest {
		t.Fatalf("a post after it was cleared: %v", items)
	}
	prefs := ok(t, call(t, routes, member, "users.prefs.get", nil), "prefs.get")["prefs"].(map[string]any)
	var notifications struct {
		Channels map[string]map[string]any `json:"channels"`
	}
	if err := json.Unmarshal([]byte(prefs["all_notifications_prefs"].(string)), &notifications); err != nil || notifications.Channels[plans]["desktop"] != "everything" {
		t.Fatalf("the prefs: %v %v", prefs, err)
	}

	// Muted, its posts are no longer activity but mentions still are; a short
	// mute must end later.
	ok(t, call(t, routes, member, "users.prefs.setNotifications", map[string]string{"channel_id": plans, "name": "muted", "value": "true"}), "mute")
	post("third news")
	post("hey <@" + id + ">")
	if items, _ = kinds(); items["channel_post"] != nil || items["at_user"] == nil {
		t.Fatalf("muted: %v", items)
	}
	if got := call(t, routes, member, "users.prefs.setNotifications", map[string]string{"channel_id": plans, "name": "muted", "value": "true", "until": "1000"}); got["error"] != "invalid_until" {
		t.Fatalf("a mute that ended already: %v", got)
	}
	later := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	ok(t, call(t, routes, member, "users.prefs.setNotifications", map[string]string{"channel_id": plans, "name": "muted", "value": "true", "until": later}), "mute an hour")
	prefs = ok(t, call(t, routes, member, "users.prefs.get", nil), "prefs.get")["prefs"].(map[string]any)
	_ = json.Unmarshal([]byte(prefs["all_notifications_prefs"].(string)), &notifications)
	if notifications.Channels[plans]["muted"] != true || notifications.Channels[plans]["muted_until"] == nil {
		t.Fatalf("an hour's mute: %v", notifications.Channels[plans])
	}
	ok(t, call(t, routes, member, "users.prefs.setNotifications", map[string]string{"channel_id": plans, "name": "desktop", "value": "default"}), "back to default")
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "notify_default", "value": ""}), "every new post again")

	// Keywords call on their person, whatever their case.
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "highlight_words", "value": "launch, Beta"}), "keywords")
	beta := post("the BETA is out")
	if items, _ = kinds(); items["keyword"] == nil || items["keyword"]["item"].(map[string]any)["message"].(map[string]any)["ts"] != beta {
		t.Fatalf("a keyword: %v", items["keyword"])
	}

	// What they chose not to see leaves the list and its count.
	_, before := kinds()
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "activity_all_posts", "value": "0"}), "hide channel posts")
	items, after := kinds()
	if items["channel_post"] != nil || after != before-1 {
		t.Fatalf("hidden channel posts (%v then %v): %v", before, after, items)
	}
	if got := call(t, routes, member, "users.prefs.set", map[string]string{"name": "activity_dms", "value": "maybe"}); got["error"] != "invalid_value" {
		t.Fatalf("a value it doesn't take: %v", got)
	}
}
