package messenger

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A workspace's rule reaches its own conversations alone: with one workspace
// keeping thirty days and another for good, the first's old messages and
// files go and the second's stay; a direct message, in no workspace, keeps
// as long as the longest; a file of a held channel stays as its messages do,
// and goes once the hold is released.
func TestRetentionByPlace(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	first := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "first")["team"].(string)
	second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "second")["team"].(string)
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	made := func(name, team string) string {
		return ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": name, "team_id": team}), "create "+name)["channel"].(map[string]any)["id"].(string)
	}
	short, kept, held := made("short", first), made("kept", second), made("held", first)
	share := func(channel, name string) {
		t.Helper()
		body := "synthetic " + name
		got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": name, "length": strconv.Itoa(len(body))}), "url")
		if status, _, _ := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
			t.Fatalf("upload %s: %d", name, status)
		}
		ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + got["file_id"].(string) + `"}]`, "channel_id": channel}), "complete")
	}
	for _, channel := range []string{short, kept, held} {
		ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": "old words"}), "post")
	}
	share(short, "short.txt")
	share(kept, "kept.txt")
	share(held, "held.txt")
	direct := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": memberID}), "open")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": direct, "text": "old words"}), "direct")
	hold := ok(t, call(t, routes, admin, "admin.legalHolds.create", map[string]string{"name": "Case", "channels": held, "team_id": first}), "hold")["hold_id"].(string)
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"keep_messages":30,"keep_files":30}`, "team_id": first}), "thirty days in the first")

	service.web.now = func() time.Time { return time.Now().Add(40 * 24 * time.Hour) }
	service.web.keepRules(t.Context())
	words := func(channel string) string {
		return manifestText(ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel}), "history")["messages"])
	}
	files := func() string {
		names := []string{}
		for _, one := range ok(t, call(t, routes, admin, "files.list", nil), "files")["files"].([]any) {
			names = append(names, one.(map[string]any)["name"].(string))
		}
		return strings.Join(names, " ")
	}
	if strings.Contains(words(short), "old words") || !strings.Contains(words(kept), "old words") || !strings.Contains(words(direct), "old words") || !strings.Contains(words(held), "old words") {
		t.Fatalf("by place: short %q, kept %q, direct %q, held %q", words(short), words(kept), words(direct), words(held))
	}
	if got := files(); strings.Contains(got, "short.txt") || !strings.Contains(got, "kept.txt") || !strings.Contains(got, "held.txt") {
		t.Fatalf("the files left: %s", got)
	}
	ok(t, call(t, routes, admin, "admin.legalHolds.release", map[string]string{"hold_id": hold}), "release")
	service.web.keepRules(t.Context())
	if got := files(); strings.Contains(got, "held.txt") || strings.Contains(words(held), "old words") {
		t.Fatalf("after the hold: %s / %s", got, words(held))
	}
}

// A file its uploader deletes while a hold covers it is gone for everyone,
// its bytes kept; released, the next clean-up lets them go.
func TestHeldFileDeleted(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin = "admin00000000001"
	team := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")["team"].(string)
	channel := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "case", "team_id": team}), "create")["channel"].(map[string]any)["id"].(string)
	body := "synthetic held"
	got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "held.txt", "length": strconv.Itoa(len(body))}), "url")
	if status, _, _ := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
		t.Fatalf("upload: %d", status)
	}
	id := got["file_id"].(string)
	ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + id + `"}]`, "channel_id": channel}), "complete")
	hold := ok(t, call(t, routes, admin, "admin.legalHolds.create", map[string]string{"name": "Case", "channels": channel}), "hold")["hold_id"].(string)
	ok(t, call(t, routes, admin, "files.delete", map[string]string{"file": id}), "delete")
	if got := call(t, routes, admin, "files.info", map[string]string{"file": id}); got["ok"] == true {
		t.Fatalf("a deleted file is shown: %v", got)
	}
	stored := func() bool {
		file, err := service.Data().FileByID(t.Context(), id)
		return err == nil && file.StoredKey != ""
	}
	service.web.keepRules(t.Context())
	if !stored() {
		t.Fatal("a held file's bytes went")
	}
	link := ok(t, call(t, routes, admin, "admin.discovery.create", map[string]string{"channels": channel}), "gather")["export"].(map[string]any)["download_url"].(string)
	_, _, zipped := raw(t, routes, "GET", link, "")
	if gathered := unzipped(t, zipped); !strings.Contains(gathered, "files_deleted") || !strings.Contains(gathered, "held.txt") {
		t.Fatalf("what was gathered: %s", gathered)
	}
	ok(t, call(t, routes, admin, "admin.legalHolds.release", map[string]string{"hold_id": hold}), "release")
	service.web.keepRules(t.Context())
	if stored() {
		t.Fatal("a released file's bytes stayed")
	}
}
