package messenger

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

// Canvas and list history and deleted files kept: a canvas past the
// workspace's canvas period goes; a deleted file the retention keeps stays
// in the store until its period is past.
func TestRetentionHistory(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	canvas := ok(t, call(t, routes, admin, "canvases.create", map[string]string{"title": "Old plan"}), "canvas")["canvas_id"].(string)
	lists := map[string]string{}
	for _, name := range []string{"left", "filled", "moved", "renamed"} {
		lists[name] = ok(t, call(t, routes, admin, "slackLists.create", map[string]string{"name": name}), "list")["list_id"].(string)
	}
	item := ok(t, call(t, routes, admin, "slackLists.items.create", map[string]string{"list_id": lists["moved"]}), "item")["item"].(map[string]any)["id"].(string)
	body := "synthetic kept"
	got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "kept.txt", "length": strconv.Itoa(len(body))}), "url")
	if status, _, _ := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
		t.Fatalf("upload: %d", status)
	}
	file := got["file_id"].(string)
	ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + file + `"}]`, "channel_id": plans}), "complete")
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"canvas_retention_days":10,"files_keep_deleted":true}`}), "settings")
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"keep_files":30}`}), "rules")
	ok(t, call(t, routes, admin, "files.delete", map[string]string{"file": file}), "delete")
	data := service.Data()
	stored := func() string {
		found, err := data.FileByID(t.Context(), file)
		if err != nil {
			t.Fatal(err)
		}
		return found.StoredKey
	}
	if stored() == "" {
		t.Fatal("a deleted file the retention keeps lost its bytes at once")
	}
	service.web.now = func() time.Time { return time.Now().Add(15 * 24 * time.Hour) }
	ok(t, call(t, routes, admin, "slackLists.items.create", map[string]string{"list_id": lists["filled"]}), "an item later")
	ok(t, call(t, routes, admin, "slackLists.items.move", map[string]string{"list_id": lists["moved"], "id": item, "first": "true"}), "a move later")
	ok(t, call(t, routes, admin, "slackLists.update", map[string]string{"id": lists["renamed"], "name": "Renamed"}), "a name later")
	there := func(name string) bool {
		return call(t, routes, admin, "slackLists.info", map[string]string{"list_id": lists[name]})["ok"] == true
	}
	service.web.now = func() time.Time { return time.Now().Add(20 * 24 * time.Hour) }
	service.web.keepRules(t.Context())
	for name, want := range map[string]bool{"left": false, "filled": true, "moved": true, "renamed": true} {
		if there(name) != want {
			t.Fatalf("the list %s, changed within its period or not: there %v, want %v", name, there(name), want)
		}
	}
	if got := call(t, routes, admin, "canvases.info", map[string]string{"canvas_id": canvas}); got["ok"] == true {
		t.Fatalf("a canvas past its period stayed: %v", got)
	}
	if stored() == "" {
		t.Fatal("a deleted file went before its period")
	}
	service.web.now = func() time.Time { return time.Now().Add(40 * 24 * time.Hour) }
	service.web.keepRules(t.Context())
	if stored() != "" {
		t.Fatal("a deleted file stayed past its period")
	}
	if there("filled") || there("moved") || there("renamed") {
		t.Fatal("a list stayed past its period after its last change")
	}
}
