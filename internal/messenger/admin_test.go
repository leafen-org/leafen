package messenger

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/store"
)

// TestAdmin looks after a workspace: its members' places, each changed only
// by who is above them; one taken out reads and writes nothing until had
// back; a guest reads their channels alone; its rules hold; and what was
// done is in the record.
func TestAdmin(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans, other := channelOf(t, routes, admin, "plans"), channelOf(t, routes, admin, "other")
	for _, channel := range []string{plans, other} {
		ok(t, call(t, routes, third, "conversations.join", map[string]string{"channel": channel}), "join")
	}
	if got := call(t, routes, member, "admin.users.list", nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member looks after members: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.users.setAdmin", map[string]string{"user_id": ids[member]}), "setAdmin")
	users := ok(t, call(t, routes, member, "admin.users.list", nil), "admin.users.list")["users"].([]any)
	if len(users) != 3 {
		t.Fatalf("the members: %v", users)
	}
	for method, want := range map[string]string{"admin.users.setOwner": "cannot_be_changed", "admin.users.remove": ""} {
		got := call(t, routes, member, method, map[string]string{"user_id": ids[third]})
		if want != "" && got["error"] != want || want == "" && got["ok"] != true {
			t.Fatalf("%s by an administrator: %v", method, got)
		}
	}
	if got := call(t, routes, member, "admin.users.remove", map[string]string{"user_id": ids[admin]}); got["error"] != "cannot_be_primary_owner" {
		t.Fatalf("the primary owner taken out: %v", got)
	}
	if got := call(t, routes, third, "conversations.list", nil); got["error"] != "account_inactive" {
		t.Fatalf("one taken out still reads: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.users.restore", map[string]string{"user_id": ids[third]}), "restore")
	ok(t, call(t, routes, third, "conversations.history", map[string]string{"channel": plans}), "history after")

	if got := call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": ids[third]}); got["error"] != "channels_required" {
		t.Fatalf("a guest of nowhere: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": ids[third], "channel_ids": plans, "is_ultra_restricted": "true"}), "setGuest")
	channels := ok(t, call(t, routes, third, "conversations.list", nil), "list")["channels"].([]any)
	if len(channels) != 1 || channels[0].(map[string]any)["id"] != plans {
		t.Fatalf("what a guest reads: %v", channels)
	}
	if got := call(t, routes, third, "emoji.add", map[string]string{"name": "x"}); got["error"] != "user_is_restricted" {
		t.Fatalf("a guest adds an emoji: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.users.setRegular", map[string]string{"user_id": ids[third]}), "setRegular")

	// The rules: who may call everyone, how long a message changes.
	ts := ok(t, call(t, routes, third, "chat.postMessage", map[string]string{"channel": plans, "text": "First"}), "post")["ts"].(string)
	if got := call(t, routes, third, "admin.rules.set", map[string]string{"rules": `{"everyone":"all"}`}); got["error"] != "not_an_admin" {
		t.Fatalf("a member sets the rules: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"everyone":"admins","edits":0,"deletes":"admins","invites":"admins"}`}), "rules")
	// @channel against the rules goes as its words, calling no one.
	said := ok(t, call(t, routes, third, "chat.postMessage", map[string]string{"channel": plans, "text": "<!channel> look"}), "post")["message"].(map[string]any)
	if said["text"] != "@channel look" {
		t.Fatalf("@channel against the rules: %v", said["text"])
	}
	if got := call(t, routes, third, "chat.delete", map[string]string{"channel": plans, "ts": ts}); got["error"] != "restricted_action" {
		t.Fatalf("chat.delete against the rules: %v", got)
	}
	// Where administrators alone invite, a member's is asked of them.
	asked := ok(t, call(t, routes, third, "users.invites.send", map[string]string{"emails": "new@example.com", "message": "She knows the plans"}), "ask")["invites"].([]any)[0].(map[string]any)
	if asked["ok"] != true || asked["requested"] != true {
		t.Fatalf("an invitation asked for: %v", asked)
	}
	waiting := ok(t, call(t, routes, admin, "admin.inviteRequests.list", nil), "requests")["invite_requests"].([]any)
	if len(waiting) != 1 || waiting[0].(map[string]any)["email"] != "new@example.com" || waiting[0].(map[string]any)["request_reason"] != "She knows the plans" {
		t.Fatalf("what waits: %v", waiting)
	}
	request := map[string]string{"invite_request_id": waiting[0].(map[string]any)["id"].(string)}
	ok(t, call(t, routes, admin, "admin.inviteRequests.deny", request), "deny")
	if got := call(t, routes, admin, "admin.inviteRequests.approve", request); got["error"] != "invite_request_not_found" {
		t.Fatalf("decided twice: %v", got)
	}
	if denied := ok(t, call(t, routes, admin, "admin.inviteRequests.denied.list", nil), "denied")["denied_requests"].([]any); len(denied) != 1 {
		t.Fatalf("those denied: %v", denied)
	}
	if got := call(t, routes, third, "chat.update", map[string]string{"channel": plans, "ts": ts, "text": "Changed"}); got["error"] != "edit_window_closed" {
		t.Fatalf("a message changed against the rules: %v", got)
	}
	ok(t, call(t, routes, admin, "chat.delete", map[string]string{"channel": plans, "ts": ts}), "an administrator deletes")
	entries := ok(t, call(t, routes, admin, "admin.logs.list", nil), "logs")["entries"].([]any)
	if len(entries) < 6 || entries[0].(map[string]any)["action"] != "invite_request_denied" || entries[1].(map[string]any)["action"] != "pref.rules" {
		t.Fatalf("the record: %v", entries)
	}

	// What is older than it is kept for goes, with a thread's place.
	data := service.Data()
	channel, err := data.ConversationByID(t.Context(), 1, must(data.Workspaces(t.Context()))[0], plans)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-40 * 24 * time.Hour)
	if err := data.Write(t.Context(), func(writer *store.Writer) error {
		parent := store.Old{Conversation: channel.PK, TS: old.UnixMicro(), Text: "Old"}
		if _, err := writer.Old(parent); err != nil {
			return err
		}
		_, err := writer.Old(store.Old{Conversation: channel.PK, TS: old.UnixMicro() + 5, ThreadTS: old.UnixMicro(), Text: "Old reply"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "New"}), "post")
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"keep_messages":30}`}), "rules")
	service.web.keepRules(t.Context())
	if texts := textsIn(t, routes, admin, plans); has(texts, "Old") || !has(texts, "New") {
		t.Fatalf("what is left: %v", texts)
	}
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// TestExport takes a workspace away in the form of a Slack export: what reads a
// Slack export reads it.
func TestExport(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	plans := channelOf(t, routes, admin, "plans")
	ts := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "Hello <@" + ids[member] + ">"}), "post")["ts"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "thread_ts": ts, "text": "A reply"}), "reply")
	if got := call(t, routes, member, "admin.export.link", nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member takes the workspace away: %v", got)
	}
	link := ok(t, call(t, routes, admin, "admin.export.link", nil), "export")["download_url"].(string)
	status, header, body := raw(t, routes, http.MethodGet, link, "")
	if status != http.StatusOK || header.Get("Content-Type") != "application/zip" {
		t.Fatalf("the download: %d %v", status, header)
	}
	export, err := slackexport.Open(strings.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	if len(export.Users) != 3 || len(export.Conversations) != 3 {
		t.Fatalf("the export: %v %v", export.Users, export.Conversations)
	}
	for _, channel := range export.Conversations {
		if channel.Name != "plans" {
			continue
		}
		days := export.Days(channel)
		if len(days) == 0 || len(days) > 2 {
			t.Fatalf("its days: %v", days)
		}
		texts := []string{}
		for _, day := range days {
			messages, err := export.Messages(day)
			if err != nil {
				t.Fatal(err)
			}
			for _, message := range messages {
				texts = append(texts, message.Text)
			}
		}
		if !has(texts, "Hello <@"+ids[member]+">") || !has(texts, "A reply") {
			t.Fatalf("its messages: %v", texts)
		}
	}
	if status, _, _ := raw(t, routes, http.MethodGet, strings.Replace(link, "sig=", "sig=0", 1), ""); status != http.StatusForbidden {
		t.Fatalf("a wrong signature downloads: %d", status)
	}
}
