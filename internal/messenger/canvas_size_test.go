package messenger

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reearth/ygo/crdt"
	ygosync "github.com/reearth/ygo/sync"

	"leafen.org/leafen/internal/messenger/canvasdoc"
)

// nested is an edit that puts blocks one in the other at a document's end,
// as no editor writes it; its first is in the edit's own update or, split,
// in one of its own sent after.
func nested(doc *crdt.Doc, deep int) (within, first []byte) {
	before, fragment := doc.StateVector(), doc.GetXmlFragment(canvasdoc.Fragment)
	var outer *crdt.YXmlElement
	doc.Transact(func(txn *crdt.Transaction) {
		outer = crdt.NewYXmlElement(canvasdoc.Quote)
		fragment.InsertElement(txn, fragment.Len(), outer)
	})
	first = crdt.EncodeStateAsUpdateV1(doc, before)
	after := doc.StateVector()
	doc.Transact(func(txn *crdt.Transaction) {
		at := outer
		for range deep - 1 {
			inner := crdt.NewYXmlElement(canvasdoc.Quote)
			at.InsertElement(txn, 0, inner)
			at = inner
		}
	})
	return crdt.EncodeStateAsUpdateV1(doc, after), first
}

// A canvas takes no edit that stands its blocks deeper in one another than
// its readers go: not at once, not a little at a time, and not with what
// they stand on sent last. Whoever sends it is let go, and the canvas and
// the server go on as they were.
func TestCanvasTooDeep(t *testing.T) {
	routes, _ := serverWith(t)
	listening := httptest.NewServer(routes)
	defer listening.Close()
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	made := ok(t, call(t, routes, admin, "canvases.create", map[string]string{"title": "Plan"}), "create")["canvas_id"].(string)
	words := func() string {
		return ok(t, call(t, routes, admin, "canvases.getContent", map[string]string{"canvas_id": made}), "getContent")["document_content"].(map[string]any)["markdown"].(string)
	}
	open := func() *canvasScreen {
		screen := openCanvas(t, listening, admin, made)
		soon(t, "the canvas on the screen", func() bool { return strings.Contains(screen.words(), "Plan") })
		return screen
	}
	edit := func(screen *canvasScreen, deep int) (within, first []byte) {
		screen.mu.Lock()
		defer screen.mu.Unlock()
		return nested(screen.doc, deep)
	}

	at := open()
	within, first := edit(at, 20_000)
	at.send(t, ygosync.EncodeUpdate(first))
	at.send(t, ygosync.EncodeUpdate(within))
	if code := <-at.ended; code != closedRefused {
		t.Fatalf("blocks 20,000 deep: the screen ended with %d", code)
	}

	last := open()
	within, first = edit(last, 5_000)
	last.send(t, ygosync.EncodeUpdate(within))
	last.send(t, ygosync.EncodeUpdate(first))
	if code := <-last.ended; code != closedRefused {
		t.Fatalf("what they stand on sent last: the screen ended with %d", code)
	}

	slow := open()
	var at0 *crdt.YXmlElement
	refused := func() bool {
		select {
		case code := <-slow.ended:
			slow.ended <- code
			return true
		default:
			return false
		}
	}
	sent := 0
	for ; sent < 3*canvasdoc.Deepest && !refused(); sent++ {
		slow.mu.Lock()
		before, fragment := slow.doc.StateVector(), slow.doc.GetXmlFragment(canvasdoc.Fragment)
		slow.doc.Transact(func(txn *crdt.Transaction) {
			inner := crdt.NewYXmlElement(canvasdoc.Quote)
			if at0 == nil {
				fragment.InsertElement(txn, fragment.Len(), inner)
			} else {
				at0.InsertElement(txn, 0, inner)
			}
			at0 = inner
		})
		update := crdt.EncodeStateAsUpdateV1(slow.doc, before)
		slow.mu.Unlock()
		if slow.socket.WriteMessage(2, append([]byte{0}, ygosync.EncodeUpdate(update)...)) != nil {
			break
		}
	}
	if code := <-slow.ended; code != closedRefused {
		t.Fatalf("a block at a time: the screen ended with %d after %d", code, sent)
	}

	// What was taken before is there, read and written on as any canvas.
	if got := words(); strings.Contains(got, "deep") {
		t.Fatalf("the canvas: %q", got)
	}
	again := open()
	again.write(t, canvasdoc.Change{Operation: "insert_at_start", Blocks: paragraph("going on")})
	soon(t, "the next edit kept", func() bool { return strings.Contains(words(), "going on") })
}

// A document kept too deep is refused as it is read, and one as deep as a
// canvas may be is read whole.
func TestReadTooDeep(t *testing.T) {
	for deep, want := range map[int]error{canvasdoc.Deepest: nil, canvasdoc.Deepest + 1: canvasdoc.ErrTooDeep, 50_000: canvasdoc.ErrTooDeep} {
		doc := crdt.New()
		nested(doc, deep)
		if _, err := canvasdoc.Read(crdt.EncodeStateAsUpdateV1(doc, nil)); !errors.Is(err, want) {
			t.Errorf("%d deep: %v, want %v", deep, err, want)
		}
	}
}
