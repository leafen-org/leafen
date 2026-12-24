package messenger

import (
	"net/http"
	"strings"
	"testing"
)

// filesOfMessage are the names of a message's files, as its channel's
// history gives them to someone.
func filesOfMessage(history map[string]any, ts string) []string {
	names := []string{}
	for _, one := range history["messages"].([]any) {
		message := one.(map[string]any)
		if message["ts"] != ts {
			continue
		}
		files, _ := message["files"].([]any)
		for _, file := range files {
			names = append(names, file.(map[string]any)["name"].(string))
		}
	}
	return names
}

// An edit puts files on a message and takes them off: one taken off is its
// owner's still, never deleted; one with files says nothing beside them, one
// left with neither is refused; another person's upload is none of theirs to
// put there; and a message a hold covers keeps its files.
func TestEditFiles(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	who := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	upload := func(person, name string) string {
		t.Helper()
		got := ok(t, call(t, routes, person, "files.getUploadURLExternal", map[string]string{"filename": name, "length": "5"}), "upload url")
		if status, _, body := raw(t, routes, http.MethodPost, got["upload_url"].(string), "hello"); status != http.StatusOK {
			t.Fatalf("the bytes: %d %s", status, body)
		}
		return got["file_id"].(string)
	}
	ts := ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": plans, "text": "Synthetic"}), "post")["ts"].(string)
	edit := func(args map[string]string) map[string]any {
		t.Helper()
		args["channel"], args["ts"] = plans, ts
		return call(t, routes, member, "chat.update", args)
	}
	has := func(want string) {
		t.Helper()
		if got := strings.Join(filesOfMessage(ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}), "history"), ts), " "); got != want {
			t.Fatalf("its files: %q, not %q", got, want)
		}
	}
	one, two := upload(member, "one.txt"), upload(member, "two.txt")
	ok(t, edit(map[string]string{"files": `[{"id":"` + one + `"},{"id":"` + two + `"}]`}), "two put on it")
	has("one.txt two.txt")
	ok(t, edit(map[string]string{"text": "", "blocks": "[]"}), "no words beside its files")
	has("one.txt two.txt")
	ok(t, edit(map[string]string{"file_ids": two}), "one taken off")
	has("two.txt")
	if file := ok(t, call(t, routes, member, "files.info", map[string]string{"file": one}), "files.info")["file"].(map[string]any); file["name"] != "one.txt" {
		t.Fatalf("the one taken off: %v", file)
	}
	if got := edit(map[string]string{"file_ids": "[]"}); got["error"] != "no_text" {
		t.Fatalf("neither words nor files: %v", got)
	}
	if got := edit(map[string]string{"file_ids": two + "," + upload(admin, "theirs.txt")}); got["error"] != "file_not_found" {
		t.Fatalf("another's upload: %v", got)
	}
	has("two.txt")
	ok(t, call(t, routes, admin, "admin.legalHolds.create", map[string]string{"name": "Case", "users": who}), "hold")
	if got := edit(map[string]string{"text": "Synthetic", "file_ids": "[]"}); got["error"] != "file_kept" {
		t.Fatalf("a held message's file: %v", got)
	}
	has("two.txt")
}

// A message in a channel another server keeps is changed there: a file put on
// it here comes to it there and to the copy, and one taken off goes from both.
func TestEditFilesElsewhere(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	ts := ok(t, callAt(t, atB, member, "mo@b.test", "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic from the copy"}), "post on B")["ts"].(string)
	at := func(address, who, email string) string {
		return strings.Join(filesOfMessage(ok(t, callAt(t, address, who, email, "conversations.history", map[string]string{"channel": channel}), "history"), ts), " ")
	}
	upload := ok(t, callAt(t, atB, member, "mo@b.test", "files.getUploadURLExternal", map[string]string{"filename": "note.txt", "length": "5"}), "upload url")
	address := upload["upload_url"].(string)
	if strings.HasPrefix(address, "/") {
		address = strings.TrimSuffix(atB, "/messenger") + address
	}
	response, err := http.Post(address, "text/plain", strings.NewReader("hello"))
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("upload: %v %v", response, err)
	}
	response.Body.Close()
	ok(t, callAt(t, atB, member, "mo@b.test", "chat.update", map[string]string{"channel": channel, "ts": ts, "file_ids": upload["file_id"].(string)}), "put on it")
	if got := at(atA, admin, "ada@a.test"); got != "note.txt" {
		t.Fatalf("on A: %q", got)
	}
	eventually(t, "the file on B", func() bool { return at(atB, member, "mo@b.test") == "note.txt" })
	ok(t, callAt(t, atB, member, "mo@b.test", "chat.update", map[string]string{"channel": channel, "ts": ts, "file_ids": "[]"}), "taken off it")
	if got := at(atA, admin, "ada@a.test"); got != "" {
		t.Fatalf("still on A: %q", got)
	}
	eventually(t, "it gone from B", func() bool { return at(atB, member, "mo@b.test") == "" })
}
