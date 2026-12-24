package messenger

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
)

// Messages a channel's retention lets go of are told as its history changed
// at once (channel_history_changed); a group direct message closed is told
// as mpim_close and, by the Events API's older name for it, group_close.
func TestHistoryChangedAndGroupClose(t *testing.T) {
	routes, service := serverWith(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	var mu sync.Mutex
	heard := map[string]bool{}
	before := service.web.live.Heard
	service.web.live.Heard = func(event realtime.Event) {
		if kind, _ := event["type"].(string); kind != "" {
			mu.Lock()
			heard[kind] = true
			mu.Unlock()
		}
		if before != nil {
			before(event)
		}
	}
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "synthetic old"}), "post")
	ok(t, call(t, routes, admin, "admin.rules.set", map[string]string{"rules": `{"keep_messages":1}`}), "rules")
	service.web.now = func() time.Time { return time.Now().Add(3 * 24 * time.Hour) }
	service.web.keepRules(t.Context())
	service.web.now = time.Now
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	thirdID := ok(t, call(t, routes, third, "auth.test", nil), "auth.test")["user_id"].(string)
	group := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": memberID + "," + thirdID}), "open")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.close", map[string]string{"channel": group}), "close")
	until(t, "the events told", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return heard["channel_history_changed"] && heard["mpim_close"] && heard["group_close"]
	})
}

// A message with a file deleted tells its people the file is no longer
// shared there (file_unshared), without saying where.
func TestFileUnshared(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	var mu sync.Mutex
	var heard realtime.Event
	before := service.web.live.Heard
	service.web.live.Heard = func(event realtime.Event) {
		if event["type"] == "file_unshared" {
			mu.Lock()
			heard = event
			mu.Unlock()
		}
		if before != nil {
			before(event)
		}
	}
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "a.txt", "length": "9"}), "url")
	if status, _, _ := raw(t, routes, http.MethodPost, got["upload_url"].(string), "synthetic"); status != http.StatusOK {
		t.Fatalf("upload: %d", status)
	}
	file := got["file_id"].(string)
	ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + file + `"}]`, "channel_id": plans}), "complete")
	var ts string
	until(t, "the file's message", func() bool {
		for _, one := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}), "history")["messages"].([]any) {
			if message := one.(map[string]any); message["files"] != nil {
				ts = message["ts"].(string)
				return true
			}
		}
		return false
	})
	ok(t, call(t, routes, admin, "chat.delete", map[string]string{"channel": plans, "ts": ts}), "delete")
	until(t, "file_unshared", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return heard != nil
	})
	if heard["file_id"] != file || heard[channelKey] != plans {
		t.Fatalf("file_unshared: %v", heard)
	}
	if told := worded("file_unshared", heard, ""); told[channelKey] != nil {
		t.Fatalf("the place told: %v", told)
	}
}
