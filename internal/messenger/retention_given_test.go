package messenger

import (
	"strings"
	"testing"
	"time"
)

// A deleted canvas or list is kept as a deleted file is: with its words, for
// as long as its workspace's retention or a hold keeps it, and for nobody to
// open; nothing keeping it, it goes once its owner can't put it back, a day
// on.
func TestDeletedGivenKept(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	data := service.Data()
	make := func(who, title string) (canvas, list string) {
		t.Helper()
		canvas = ok(t, call(t, routes, who, "canvases.create", map[string]string{"title": title, "document_content": `{"type":"markdown","markdown":"words of ` + title + `"}`}), "canvas")["canvas_id"].(string)
		list = ok(t, call(t, routes, who, "slackLists.create", map[string]string{"name": title}), "list")["list_id"].(string)
		ok(t, call(t, routes, who, "slackLists.items.create", map[string]string{"list_id": list}), "item")
		return canvas, list
	}
	gone := func(who string, which ...string) {
		t.Helper()
		for _, id := range which {
			method, name := "canvases.delete", "canvas_id"
			if found, err := data.FileByID(t.Context(), id); err != nil {
				t.Fatal(err)
			} else if found.Filetype == "list" {
				method, name = "files.delete", "file"
			}
			ok(t, call(t, routes, who, method, map[string]string{name: id}), "delete")
			if got := call(t, routes, who, map[string]string{"canvases.delete": "canvases.info", "files.delete": "slackLists.info"}[method], map[string]string{"canvas_id": id, "list_id": id}); got["ok"] == true {
				t.Fatalf("a deleted one opens: %v", got)
			}
		}
	}
	// hold says whether the words of each are in the store.
	holds := func(want bool, when string, which ...string) {
		t.Helper()
		for _, id := range which {
			file, err := data.FileByID(t.Context(), id)
			if err != nil {
				t.Fatal(err)
			}
			_, canvas := data.CanvasState(t.Context(), file.PK)
			_, list := data.ListOf(t.Context(), file.PK)
			if got := canvas == nil || list == nil; got != want {
				t.Fatalf("%s: %s there %v, want %v", when, file.Title, got, want)
			}
		}
	}
	plain, plainList := make(member, "plain")
	gone(member, plain, plainList)
	holds(true, "it may be put back", plain, plainList)
	service.web.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	service.web.keepRules(t.Context())
	holds(false, "a day on, nothing keeps it", plain, plainList)
	service.web.now = time.Now
	// The retention keeps deleted ones for ten days after their last change.
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"canvas_retention_days":10,"canvas_keep_deleted":true}`}), "settings")
	kept, keptList := make(member, "kept")
	gone(member, kept, keptList)
	holds(true, "kept by the retention", kept, keptList)
	service.web.now = func() time.Time { return time.Now().Add(9 * 24 * time.Hour) }
	service.web.keepRules(t.Context())
	holds(true, "within its period", kept, keptList)
	service.web.now = func() time.Time { return time.Now().Add(11 * 24 * time.Hour) }
	service.web.keepRules(t.Context())
	holds(false, "past its period", kept, keptList)
	service.web.now = time.Now
	ok(t, call(t, routes, admin, "admin.settings.set", map[string]string{"settings": `{"canvas_retention_days":0,"canvas_keep_deleted":false}`}), "settings")
	// A hold keeps its person's, gathered with their words, until released.
	hold := ok(t, call(t, routes, admin, "admin.legalHolds.create", map[string]string{"name": "Case", "users": ids[member]}), "hold")["hold_id"].(string)
	held, heldList := make(member, "evidence")
	gone(member, held, heldList)
	holds(true, "under a hold", held, heldList)
	link := ok(t, call(t, routes, admin, "admin.discovery.create", map[string]string{"users": ids[member]}), "gather")["export"].(map[string]any)["download_url"].(string)
	_, _, body := raw(t, routes, "GET", link, "")
	if gathered := unzipped(t, body); !strings.Contains(gathered, "words of evidence") || strings.Count(gathered, `"title": "evidence"`) != 2 || !strings.Contains(gathered, `"is_deleted": true`) {
		t.Fatalf("what was gathered: %s", gathered)
	}
	ok(t, call(t, routes, admin, "admin.legalHolds.release", map[string]string{"hold_id": hold}), "release")
	service.web.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	service.web.keepRules(t.Context())
	holds(false, "released", held, heldList)
}
