package v3

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Whoever has a link can be anyone, as often as they like: what the server
// keeps of them is bounded. A file read and downloaded over and over with no
// sign-in is a line of the log each, and archives asked for with none push
// out the oldest of their own and no person's.
func TestWhatThoseWithNoSignInHaveTheServerKeep(t *testing.T) {
	w := newLinkWorld(t)
	folder := w.folder("Open", "")
	file := w.file("notes.txt", "text/plain", "the words", folder)
	w.open(folder, "reader")
	content := w.do("", "POST", Root+"files/"+file+"/contentLink", "")["url"].(string)
	for range 5 {
		w.status(Root + "files/" + file + "?alt=media")
		w.status(content)
		w.status(content + "?download=1")
	}
	w.api.WriteLog(context.Background())
	for _, event := range []string{eventView, eventDownload} {
		var lines int
		if err := w.api.store.DB().QueryRowContext(context.Background(), `SELECT COUNT(*) FROM log_events WHERE event = ? AND actor_id = ?`, event, AnonymousID).Scan(&lines); err != nil {
			t.Fatal(err)
		}
		if lines != 1 {
			t.Errorf("read and downloaded five times with no sign-in, the log has %d lines of %s", lines, event)
		}
	}
	asked := `{"fileIds":["` + file + `"]}`
	bobs := w.do("bob", "POST", Root+"files/archive", asked)["downloadUrl"].(string)
	first := w.do("", "POST", Root+"files/archive", asked)["downloadUrl"].(string)
	last := ""
	for range anonymousArchives {
		last = w.do("", "POST", Root+"files/archive", asked)["downloadUrl"].(string)
	}
	if held := len(w.api.archives.asked); held != anonymousArchives+1 {
		t.Errorf("%d archives wait, not %d and a person's", held, anonymousArchives)
	}
	for what, each := range map[string]struct {
		address string
		wanted  int
	}{"the first asked for": {first, http.StatusForbidden}, "the last": {last, http.StatusOK}, "a person's": {bobs, http.StatusOK}} {
		if got := w.status(each.address); got != each.wanted {
			t.Errorf("%s answers %d, not %d", what, got, each.wanted)
		}
	}
	many := `{"fileIds":["` + file + strings.Repeat(`","`+file, anonymousPicked) + `"]}`
	if got := w.ask("", "POST", Root+"files/archive", "application/json", many).Code; got != http.StatusBadRequest {
		t.Errorf("more items than one archive is asked for with answer %d", got)
	}
}
