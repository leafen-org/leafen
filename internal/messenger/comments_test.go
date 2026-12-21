package messenger

import (
	"testing"
	"time"
)

// TestComments says things of a list's item in a thread: whoever opens the
// list reads and answers them, those who wrote in it and those named hear of
// it (the list's owner too only once they write in it, as an item's "알림
// 받기" begins at none), and each changes and deletes their own.
func TestComments(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	list := ok(t, call(t, routes, admin, "slackLists.create", map[string]string{"name": "Plan", "schema": `[{"key":"name","name":"Name","type":"text","is_primary_column":true}]`}), "create")["list_id"].(string)
	add := func(who string, args map[string]string) map[string]any {
		args["file"] = list
		return call(t, routes, who, "files.comments.add", args)
	}
	if got := add(member, map[string]string{"text": "Hello"}); got["error"] != "file_not_found" {
		t.Fatalf("someone it wasn't given to: %v", got)
	}
	ok(t, call(t, routes, admin, "slackLists.access.set", map[string]string{"list_id": list, "access_level": "read", "user_ids": ids[member]}), "access.set")
	first := ok(t, add(member, map[string]string{"text": "Is this ours?", "anchor": "Rec1"}), "add")["comment"].(map[string]any)
	activity := func(who string) []any {
		return ok(t, call(t, routes, who, "activity.feed", nil), "activity")["items"].([]any)
	}
	if heard := activity(admin); len(heard) != 0 {
		t.Fatalf("the owner, who never wrote on the item: %v", heard)
	}
	reply := ok(t, add(admin, map[string]string{"text": "Yes <@" + ids[third] + ">", "thread": first["id"].(string)}), "reply")["comment"].(map[string]any)
	if reply["anchor"] != "Rec1" || reply["thread"] != first["id"] {
		t.Fatalf("a reply: %v", reply)
	}
	if len(activity(member)) != 1 {
		t.Fatalf("who started the thread: %v", activity(member))
	}
	// One named who can't open the list hears nothing they could read.
	for _, item := range activity(third) {
		if item.(map[string]any)["item"].(map[string]any)["file_comment"] != nil {
			t.Fatalf("someone who can't open it: %v", item)
		}
	}
	if got := add(admin, map[string]string{"text": "Deeper", "thread": reply["id"].(string)}); got["error"] != "thread_not_found" {
		t.Fatalf("a thread in a thread: %v", got)
	}
	settled := ok(t, call(t, routes, admin, "files.comments.resolve", map[string]string{"file": list, "id": first["id"].(string)}), "resolve")["comment"].(map[string]any)
	if settled["resolved"] == nil || settled["resolved_by"] != ids[admin] {
		t.Fatalf("settled: %v", settled)
	}
	time.Sleep(2 * time.Millisecond)
	ok(t, add(member, map[string]string{"text": "One more thing", "thread": first["id"].(string)}), "reply")
	if got := call(t, routes, admin, "files.comments.edit", map[string]string{"id": first["id"].(string), "text": "No"}); got["error"] != "cant_edit" {
		t.Fatalf("another's comment changed: %v", got)
	}
	ok(t, call(t, routes, member, "files.comments.edit", map[string]string{"id": first["id"].(string), "text": "Is it?"}), "edit")
	comments := ok(t, call(t, routes, member, "files.comments.list", map[string]string{"file": list}), "list")["comments"].([]any)
	if len(comments) != 3 || comments[0].(map[string]any)["text"] != "Is it?" || comments[0].(map[string]any)["resolved"] != nil || comments[0].(map[string]any)["edited"] == nil {
		t.Fatalf("the comments: %v", comments)
	}
	// The list's owner may take any away, a thread's first with its replies.
	ok(t, call(t, routes, admin, "files.comments.delete", map[string]string{"file": list, "id": first["id"].(string)}), "delete")
	if left := ok(t, call(t, routes, member, "files.comments.list", map[string]string{"file": list}), "list")["comments"].([]any); len(left) != 0 {
		t.Fatalf("left: %v", left)
	}
}
