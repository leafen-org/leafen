package messenger

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// A message makes a to-do due then, titled by its first line, once; one of
// one's own words needs them; the pending ones list unless others are asked
// for, sorted and a page at a time; one put off is snoozed until then; done
// ones go once removed.
func TestTodos(t *testing.T) {
	routes := server(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	made := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "conversations.create")
	plans := made["channel"].(map[string]any)["id"].(string)
	posted := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "Budget review\nsecond line"}), "chat.postMessage")
	soon := strconv.FormatInt(time.Now().Add(30*time.Minute).Unix(), 10)
	later := strconv.FormatInt(time.Now().Add(3*time.Hour).Unix(), 10)
	ts := posted["ts"].(string)
	first := ok(t, call(t, routes, admin, "todos.create", map[string]string{"channel_id": plans, "message_ts": ts, "date_due": soon, "title": "ignored"}), "todos.create")["todo"].(map[string]any)
	if first["title"] != "Budget review" || first["channel_id"] != plans || first["message_ts"] != ts || first["source_type"] != "message" || first["status"] != "pending" ||
		!strings.Contains(first["permalink"].(string), "/messenger/archives/"+plans+"/p") {
		t.Fatalf("the message's to-do: %v", first)
	}
	if got := call(t, routes, admin, "todos.create", map[string]string{"channel_id": plans, "message_ts": ts}); got["error"] != "already_saved" {
		t.Fatalf("a message saved twice: %v", got)
	}
	for args, want := range map[[2]string]string{{"", ""}: "title_required", {"  ", ""}: "title_required", {"x", "1"}: "invalid_arguments"} {
		given := map[string]string{"title": args[0]}
		if args[1] != "" {
			given["date_due"] = args[1]
		}
		if got := call(t, routes, admin, "todos.create", given); got["error"] != want {
			t.Fatalf("%v: %v, not %s", args, got, want)
		}
	}
	if got := call(t, routes, admin, "todos.create", map[string]string{"channel_id": plans}); got["error"] != "invalid_arguments" {
		t.Fatalf("a channel without a message: %v", got)
	}
	own := ok(t, call(t, routes, admin, "todos.create", map[string]string{"title": "Call the bank", "date_due": later}), "todos.create")["todo"].(map[string]any)
	third := ok(t, call(t, routes, admin, "todos.create", map[string]string{"title": "No time"}), "todos.create")["todo"].(map[string]any)
	if own["source_type"] != "manual" || own["channel_id"] != nil || third["date_due"] != nil {
		t.Fatalf("one's own: %v %v", own, third)
	}
	ok(t, call(t, routes, admin, "todos.update", map[string]string{"todo_id": first["id"].(string), "status": "completed"}), "todos.update")
	ids := func(args map[string]string) []any {
		listed := ok(t, call(t, routes, admin, "todos.list", args), "todos.list")["todos"].([]any)
		got := []any{}
		for _, one := range listed {
			got = append(got, one.(map[string]any)["id"])
		}
		return got
	}
	// Pending, by due time, the undated last.
	if got := ids(nil); len(got) != 2 || got[0] != own["id"] || got[1] != third["id"] {
		t.Fatalf("the pending: %v", got)
	}
	if got := ids(map[string]string{"status": "completed"}); len(got) != 1 || got[0] != first["id"] {
		t.Fatalf("the completed: %v", got)
	}
	page := ok(t, call(t, routes, admin, "todos.list", map[string]string{"status": "all", "sort_by": "date_created", "sort_direction": "desc", "limit": "2"}), "todos.list")
	cursor := page["response_metadata"].(map[string]any)["next_cursor"].(string)
	if got := ids(map[string]string{"status": "all", "sort_by": "date_created", "sort_direction": "desc", "limit": "2", "cursor": cursor}); len(page["todos"].([]any)) != 2 || len(got) != 1 {
		t.Fatalf("a page at a time: %v then %v", page, got)
	}
	// The page goes on though the to-do it ended at was finished meanwhile.
	pending := ok(t, call(t, routes, admin, "todos.list", map[string]string{"limit": "1"}), "todos.list")
	ended := pending["response_metadata"].(map[string]any)["next_cursor"].(string)
	ok(t, call(t, routes, admin, "todos.update", map[string]string{"todo_id": own["id"].(string), "status": "completed"}), "finish it")
	if got := ids(map[string]string{"limit": "1", "cursor": ended}); len(got) != 1 || got[0] != third["id"] {
		t.Fatalf("the page after a finished one: %v", got)
	}
	ok(t, call(t, routes, admin, "todos.update", map[string]string{"todo_id": own["id"].(string), "status": "pending"}), "back to pending")
	if got := call(t, routes, admin, "todos.list", map[string]string{"limit": "51"}); got["error"] != "invalid_limit" {
		t.Fatalf("too many: %v", got)
	}
	// Put off until a time.
	if got := call(t, routes, admin, "todos.update", map[string]string{"todo_id": own["id"].(string), "status": "snoozed"}); got["error"] != "date_snoozed_until_required" {
		t.Fatalf("snoozed with no time: %v", got)
	}
	snoozed := ok(t, call(t, routes, admin, "todos.update", map[string]string{"todo_id": own["id"].(string), "status": "snoozed", "date_snoozed_until": later}), "snooze")["todo"].(map[string]any)
	if snoozed["status"] != "snoozed" || strconv.FormatFloat(snoozed["date_snoozed_until"].(float64), 'f', 0, 64) != later {
		t.Fatalf("snoozed: %v", snoozed)
	}
	if got := ids(map[string]string{"status": "snoozed"}); len(got) != 1 || got[0] != own["id"] {
		t.Fatalf("the snoozed: %v", got)
	}
	if got := call(t, routes, admin, "todos.update", map[string]string{"todo_id": own["id"].(string)}); got["error"] != "no_fields_to_update" {
		t.Fatalf("nothing to change: %v", got)
	}
	if got := call(t, routes, admin, "todos.update", map[string]string{"todo_id": first["id"].(string), "title": "New words"}); got["error"] != "title_not_editable" {
		t.Fatalf("a message's to-do retitled: %v", got)
	}
	ok(t, call(t, routes, admin, "todos.remove", map[string]string{"todo_id": third["id"].(string)}), "todos.remove")
	if got := call(t, routes, admin, "todos.remove", map[string]string{"todo_id": third["id"].(string)}); got["error"] != "todo_not_found" {
		t.Fatalf("removing a removed to-do: %v", got)
	}
}

// A to-do's reminder changes and goes, its own words change, and a
// message's to-do carries the message's words and says so once the message
// is deleted.
func TestTodoUpdatesAndMessages(t *testing.T) {
	routes := server(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	made := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "conversations.create")
	plans := made["channel"].(map[string]any)["id"].(string)
	posted := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "Budget review\n• one"}), "chat.postMessage")
	onMessage := ok(t, call(t, routes, admin, "todos.create", map[string]string{"channel_id": plans, "message_ts": posted["ts"].(string)}), "todos.create")["todo"].(map[string]any)
	if onMessage["text"] != "Budget review\n• one" || onMessage["message_deleted"] != nil {
		t.Fatalf("a message's to-do: %v", onMessage)
	}
	own := ok(t, call(t, routes, admin, "todos.create", map[string]string{"title": "Call the bank"}), "todos.create")["todo"].(map[string]any)
	id := own["id"].(string)
	soon := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	changed := ok(t, call(t, routes, admin, "todos.update", map[string]string{"todo_id": id, "date_due": soon}), "todos.update")["todo"].(map[string]any)
	if strconv.FormatFloat(changed["date_due"].(float64), 'f', 0, 64) != soon || changed["title"] != "Call the bank" {
		t.Fatalf("a reminder set: %v", changed)
	}
	changed = ok(t, call(t, routes, admin, "todos.update", map[string]string{"todo_id": id, "title": "Call the bank today"}), "todos.update")["todo"].(map[string]any)
	if changed["title"] != "Call the bank today" || changed["date_due"] == nil {
		t.Fatalf("new words keep the reminder: %v", changed)
	}
	changed = ok(t, call(t, routes, admin, "todos.update", map[string]string{"todo_id": id, "date_due": "0"}), "todos.update")["todo"].(map[string]any)
	if changed["date_due"] != nil {
		t.Fatalf("the reminder taken away: %v", changed)
	}
	if got := call(t, routes, admin, "todos.update", map[string]string{"todo_id": id, "title": " "}); got["error"] != "invalid_arguments" {
		t.Fatalf("no words: %v", got)
	}
	if got := call(t, routes, "member0000000002", "todos.update", map[string]string{"todo_id": id, "date_due": "0"}); got["error"] != "todo_not_found" {
		t.Fatalf("another person's to-do: %v", got)
	}
	ok(t, call(t, routes, admin, "chat.delete", map[string]string{"channel": plans, "ts": posted["ts"].(string)}), "chat.delete")
	for _, raw := range ok(t, call(t, routes, admin, "todos.list", map[string]string{"status": "all"}), "todos.list")["todos"].([]any) {
		todo := raw.(map[string]any)
		if todo["id"] == onMessage["id"] && todo["message_deleted"] != true {
			t.Fatalf("a deleted message's to-do: %v", todo)
		}
	}
}
