package messenger

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// A picture's words for what it shows: given as its upload begins, as it
// completes, or by its uploader after; files.info says them as alt_txt.
func TestFileAlt(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "auth.test", nil), "auth.test")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	upload := func(begun, completed string) string {
		t.Helper()
		args := map[string]string{"filename": "photo.png", "length": "4"}
		if begun != "" {
			args["alt_txt"] = begun
		}
		got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", args), "upload url")
		if status, _, said := raw(t, routes, http.MethodPost, got["upload_url"].(string), "png!"); status != http.StatusOK {
			t.Fatalf("the bytes: %d %s", status, said)
		}
		id := got["file_id"].(string)
		one := `{"id":"` + id + `"`
		if completed != "" {
			one += `,"alt_txt":` + strconv.Quote(completed)
		}
		ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": "[" + one + "}]", "channel_id": plans}), "complete")
		return id
	}
	alt := func(file string) any {
		return ok(t, call(t, routes, member, "files.info", map[string]string{"file": file}), "files.info")["file"].(map[string]any)["alt_txt"]
	}
	first := upload("A red circle", "")
	if got := alt(first); got != "A red circle" {
		t.Fatalf("the words given as the upload began: %v", got)
	}
	second := upload("Not these", "A yellow dot")
	if got := alt(second); got != "A yellow dot" {
		t.Fatalf("the words given as it completed: %v", got)
	}
	if got := alt(upload("", "")); got != nil {
		t.Fatalf("a picture with no words: %v", got)
	}
	if got := call(t, routes, member, "files.edit", map[string]string{"file": first, "alt_txt": "Mine now"}); got["error"] != "not_allowed" {
		t.Fatalf("someone not its uploader changed its words: %v", got)
	}
	if got := call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "x.png", "length": "1", "alt_txt": strings.Repeat("a", 1001)}); got["error"] != "invalid_arguments" {
		t.Fatalf("too many words: %v", got)
	}
	ok(t, call(t, routes, admin, "files.edit", map[string]string{"file": first, "alt_txt": "  A red ring  "}), "files.edit")
	if got := alt(first); got != "A red ring" {
		t.Fatalf("the words changed after: %v", got)
	}
}

// A message with files reads as any message that carries them, as Slack's
// (file_share is how it is told as it comes); its sender still edits it.
func TestFileShareSubtype(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	body := "synthetic"
	got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "a.txt", "length": strconv.Itoa(len(body))}), "url")
	if status, _, _ := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
		t.Fatalf("upload: %d", status)
	}
	ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + got["file_id"].(string) + `"}]`, "channel_id": plans, "initial_comment": "the notes"}), "complete")
	var shared map[string]any
	until(t, "the file's message", func() bool {
		for _, one := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}), "history")["messages"].([]any) {
			if message := one.(map[string]any); message["files"] != nil {
				shared = message
				return true
			}
		}
		return false
	})
	if shared["subtype"] != nil || shared["team"] != nil || shared["upload"] != true || shared["display_as_bot"] != false {
		t.Fatalf("a file's message: %v", shared)
	}
	ok(t, call(t, routes, admin, "chat.update", map[string]string{"channel": plans, "ts": shared["ts"].(string), "text": "the notes, read"}), "edit")
}
