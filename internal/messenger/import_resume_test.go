package messenger

import (
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
)

// An import that brought a thread's replies and stopped before settling
// the thread ends, run on, as one that never stopped: the run that brings
// the rest counts the replies the first brought.
func TestImportGoneOn(t *testing.T) {
	routes, service, ids := listServer(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	open := func(body string) string {
		t.Helper()
		got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "export.zip", "length": strconv.Itoa(len(body))}), "upload url")
		if status, _, said := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
			t.Fatalf("the bytes: %d %s", status, said)
		}
		return ok(t, call(t, routes, admin, "imports.open", map[string]string{"upload_id": got["file_id"].(string)}), "imports.open")["import"].(map[string]any)["id"].(string)
	}
	run := func(id string) {
		t.Helper()
		ok(t, call(t, routes, admin, "imports.start", map[string]string{"import_id": id, "files": "false", "people": `{"U01ADA":"` + ids[admin] + `","U02MO":"` + ids[member] + `"}`}), "imports.start")
		until(t, "the import", func() bool {
			info := ok(t, call(t, routes, admin, "imports.info", map[string]string{"import_id": id}), "imports.info")["import"].(map[string]any)
			return info["status"] != "running" && info["status"] != "queued"
		})
	}
	// The first run is canceled once the thread's replies are written,
	// before the thread is settled; it is started again.
	first := open(packedExport(t, nil))
	org := ""
	if workspaces, err := service.Data().Workspaces(t.Context()); err == nil && len(workspaces) > 0 {
		org = workspaces[0].Org
	}
	var stopped atomic.Bool
	service.web.imports.kept = func(int) {
		ops, err := service.Data().ChannelNamed(t.Context(), org, "ops")
		if err != nil || ops == 0 || stopped.Load() {
			return
		}
		if _, err := service.Data().Message(t.Context(), ops, 1700090001_000100); err == nil {
			stopped.Store(true)
			call(t, routes, admin, "imports.cancel", map[string]string{"import_id": first})
		}
	}
	run(first)
	if !stopped.Load() {
		t.Fatal("the first run was never stopped")
	}
	service.web.imports.kept = nil
	run(first)
	var ops string
	for _, one := range ok(t, call(t, routes, admin, "conversations.list", nil), "list")["channels"].([]any) {
		if channel := one.(map[string]any); channel["name"] == "ops" {
			ops = channel["id"].(string)
		}
	}
	for _, one := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": ops}), "history")["messages"].([]any) {
		if message := one.(map[string]any); message["ts"] == "1700000000.000100" {
			if message["reply_count"] != 2.0 || message["latest_reply"] != "1700090001.000100" {
				t.Fatalf("the thread run on: %v", message)
			}
			return
		}
	}
	t.Fatal("the thread's first message didn't come")
}
