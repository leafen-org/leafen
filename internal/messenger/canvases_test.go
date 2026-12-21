package messenger

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/reearth/ygo/crdt"
	ygosync "github.com/reearth/ygo/sync"

	"leafen.org/leafen/internal/messenger/canvasdoc"
)

// canvasScreen is a screen with a canvas open, as the test sees one.
type canvasScreen struct {
	mu     sync.Mutex
	doc    *crdt.Doc
	socket *websocket.Conn
	ended  chan int
}

func openCanvas(t *testing.T, listening *httptest.Server, who, id string) *canvasScreen {
	t.Helper()
	opened := ok(t, call(t, listening.Config.Handler, who, "canvases.connect", map[string]string{"canvas_id": id}), "connect")
	socket, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(listening.URL, "http")+"/messenger/canvases/"+id+"?ticket="+opened["ticket"].(string), nil)
	if err != nil {
		t.Fatalf("%s opens %s: %v", who, id, err)
	}
	t.Cleanup(func() { _ = socket.Close() })
	screen := &canvasScreen{doc: crdt.New(), socket: socket, ended: make(chan int, 1)}
	screen.send(t, ygosync.EncodeSyncStep1(screen.doc))
	go func() {
		for {
			_, message, err := socket.ReadMessage()
			if err != nil {
				code := 0
				if closed, ok := err.(*websocket.CloseError); ok {
					code = closed.Code
				}
				screen.ended <- code
				return
			}
			if len(message) == 0 || message[0] != 0 {
				continue
			}
			screen.mu.Lock()
			_, _ = ygosync.ApplySyncMessage(screen.doc, message[1:], nil)
			screen.mu.Unlock()
		}
	}()
	return screen
}

func (screen *canvasScreen) send(t *testing.T, message []byte) {
	t.Helper()
	if err := screen.socket.WriteMessage(websocket.BinaryMessage, append([]byte{0}, message...)); err != nil {
		t.Fatal(err)
	}
}

// write changes the canvas on the screen, as its person typing would.
func (screen *canvasScreen) write(t *testing.T, change canvasdoc.Change) {
	t.Helper()
	screen.mu.Lock()
	before := screen.doc.StateVector()
	fragment := screen.doc.GetXmlFragment(canvasdoc.Fragment)
	err := screen.doc.TransactE(func(txn *crdt.Transaction) error { return canvasdoc.Apply(fragment, txn, change) })
	update := crdt.EncodeStateAsUpdateV1(screen.doc, before)
	screen.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	screen.send(t, ygosync.EncodeUpdate(update))
}

func (screen *canvasScreen) words() string {
	screen.mu.Lock()
	defer screen.mu.Unlock()
	canvas, err := canvasdoc.Read(crdt.EncodeStateAsUpdateV1(screen.doc, nil))
	if err != nil {
		return err.Error()
	}
	return canvasdoc.TitleText(canvas.Title) + "\n" + canvasdoc.Words(canvas.Blocks)
}

// soon waits for something that comes over a live connection.
func soon(t *testing.T, what string, is func() bool) {
	t.Helper()
	for range 200 {
		if is() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("%s never came", what)
}

func paragraph(words string) []canvasdoc.Node {
	return []canvasdoc.Node{{Type: canvasdoc.Paragraph, Content: []canvasdoc.Node{{Type: canvasdoc.Text, Text: words}}}}
}

// A channel's canvas is made once, at its top; its members write it
// together with what the Web API changes, its title follows what is written,
// and one who leaves a private channel loses it at once.
func TestChannelCanvas(t *testing.T) {
	routes, service := serverWith(t)
	listening := httptest.NewServer(routes)
	defer listening.Close()
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ids := map[string]string{}
	for _, who := range []string{admin, member, third} {
		ok(t, call(t, routes, who, "team.info", nil), "team.info")
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
	}
	private := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": private, "users": ids[member]}), "invite")

	made := ok(t, call(t, routes, admin, "conversations.canvases.create", map[string]string{"channel_id": private,
		"document_content": `{"type":"markdown","markdown":"# Goals\n\n- [ ] asparagus\n- [ ] coffee"}`}), "create")["canvas_id"].(string)
	if got := call(t, routes, admin, "conversations.canvases.create", map[string]string{"channel_id": private}); got["error"] != "channel_canvas_already_exists" {
		t.Fatalf("a second channel canvas: %v", got)
	}
	if got := call(t, routes, third, "canvases.info", map[string]string{"canvas_id": made}); got["error"] != "canvas_not_found" {
		t.Fatalf("someone outside the channel: %v", got)
	}
	if got := call(t, routes, third, "canvases.connect", map[string]string{"canvas_id": made}); got["error"] != "canvas_not_found" {
		t.Fatalf("someone outside the channel gets in: %v", got)
	}
	for _, ticket := range []string{"", "nothing"} {
		if _, answer, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(listening.URL, "http")+"/messenger/canvases/"+made+"?ticket="+ticket, nil); err == nil ||
			answer == nil || answer.StatusCode != http.StatusUnauthorized {
			t.Fatalf("in without a ticket: %v", err)
		}
	}
	tabs := func() []any {
		return ok(t, call(t, routes, member, "conversations.tabs.list", map[string]string{"channel": private}), "tabs")["tabs"].([]any)
	}
	if got := tabs(); len(got) != 1 || got[0].(map[string]any)["data"].(map[string]any)["file_id"] != made {
		t.Fatalf("its tab: %v", got)
	}

	ada, mo := openCanvas(t, listening, admin, made), openCanvas(t, listening, member, made)
	soon(t, "the canvas on both screens", func() bool { return strings.Contains(ada.words(), "coffee") && ada.words() == mo.words() })
	mo.write(t, canvasdoc.Change{Operation: "insert_at_end", Blocks: paragraph("from mo")})
	soon(t, "mo's words on ada's screen", func() bool { return strings.Contains(ada.words(), "from mo") })
	ada.write(t, canvasdoc.Change{Operation: "rename", Blocks: []canvasdoc.Node{{Type: canvasdoc.Text, Text: "Synthetic plan"}}})
	soon(t, "the tab's title", func() bool { return tabs()[0].(map[string]any)["data"].(map[string]any)["title"] == "Synthetic plan" })

	found := ok(t, call(t, routes, admin, "canvases.sections.lookup", map[string]string{"canvas_id": made, "criteria": `{"contains_text":"asparagus"}`}), "lookup")["sections"].([]any)
	if len(found) != 1 {
		t.Fatalf("the sections: %v", found)
	}
	ok(t, call(t, routes, member, "canvases.edit", map[string]string{"canvas_id": made, "changes": `[{"operation":"replace","section_id":"` +
		found[0].(map[string]any)["id"].(string) + `","document_content":{"type":"markdown","markdown":"- [x] asparagus"}}]`}), "edit")
	written := ok(t, call(t, routes, admin, "canvases.getContent", map[string]string{"canvas_id": made}), "getContent")
	if words := written["document_content"].(map[string]any)["markdown"].(string); words != "# Goals\n\n- [x] asparagus\n- [ ] coffee\n\nfrom mo\n" || written["title"] != "Synthetic plan" {
		t.Fatalf("the content: %q, titled %v", words, written["title"])
	}
	info := ok(t, call(t, routes, member, "canvases.info", map[string]string{"canvas_id": made}), "info")["canvas"].(map[string]any)
	if info["access"] != "write" || info["updated_by"] != ids[member] || info["owner"] != ids[admin] || info["channel_canvas_of"] != private {
		t.Fatalf("its info: %v", info)
	}
	if listed := ok(t, call(t, routes, member, "files.list", map[string]string{"types": "canvas"}), "files.list")["files"].([]any); len(listed) != 1 {
		t.Fatalf("among the files: %v", listed)
	}
	if listed := ok(t, call(t, routes, third, "files.list", map[string]string{"types": "canvas"}), "files.list")["files"].([]any); len(listed) != 0 {
		t.Fatalf("among another's files: %v", listed)
	}

	ok(t, call(t, routes, member, "conversations.leave", map[string]string{"channel": private}), "leave")
	select {
	case code := <-mo.ended:
		if code != closedAccess {
			t.Fatalf("mo's canvas ended with %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("mo left the channel and still has its canvas open")
	}

	// What was written is in the file: a canvas opened again has it.
	service.canvases.closeAll()
	again := openCanvas(t, listening, admin, made)
	soon(t, "the canvas opened again", func() bool { return strings.Contains(again.words(), "from mo") })
	ok(t, call(t, routes, admin, "canvases.delete", map[string]string{"canvas_id": made}), "delete")
	select {
	case <-again.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("a deleted canvas is still open")
	}
	if got := ok(t, call(t, routes, admin, "conversations.tabs.list", map[string]string{"channel": private}), "tabs"); len(got["tabs"].([]any)) != 0 || got["canvas"] != nil {
		t.Fatalf("a deleted canvas's tab: %v", got)
	}
}

// A canvas of one's own is nobody else's until it is given: to read, to
// write, to a channel, to everyone with its link, or away altogether.
func TestCanvasAccess(t *testing.T) {
	routes, _ := serverWith(t)
	listening := httptest.NewServer(routes)
	defer listening.Close()
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ids := map[string]string{}
	for _, who := range []string{admin, member, third} {
		ok(t, call(t, routes, who, "team.info", nil), "team.info")
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
	}
	made := ok(t, call(t, routes, admin, "canvases.create", map[string]string{"title": "Mine :white_check_mark:"}), "create")["canvas_id"].(string)
	can := func(who string) any {
		answer := call(t, routes, who, "canvases.info", map[string]string{"canvas_id": made})
		if answer["ok"] != true {
			return answer["error"]
		}
		// Whoever may write to it may give it to others; a reader may not.
		canvas := answer["canvas"].(map[string]any)
		if canvas["can_share"] != (canvas["access"] != "read") {
			t.Fatalf("what %s is told of sharing it: %v", who, canvas)
		}
		return canvas["access"]
	}
	set := func(who string, args map[string]string) map[string]any {
		args["canvas_id"] = made
		return call(t, routes, who, "canvases.access.set", args)
	}
	if can(admin) != "owner" || can(member) != "canvas_not_found" {
		t.Fatalf("a new canvas: %v, %v", can(admin), can(member))
	}
	ok(t, set(admin, map[string]string{"access_level": "read", "user_ids": `["` + ids[member] + `"]`}), "set")
	reader := openCanvas(t, listening, member, made)
	soon(t, "the canvas on the reader's screen", func() bool { return strings.Contains(reader.words(), "Mine") })
	reader.write(t, canvasdoc.Change{Operation: "insert_at_end", Blocks: paragraph("not theirs to write")})
	if answer := call(t, routes, member, "canvases.edit", map[string]string{"canvas_id": made,
		"changes": `[{"operation":"insert_at_end","document_content":{"type":"markdown","markdown":"no"}}]`}); answer["error"] != "restricted_action" {
		t.Fatalf("a reader edits: %v", answer)
	}
	if answer := set(member, map[string]string{"access_level": "read", "user_ids": ids[third]}); answer["error"] != "restricted_action" {
		t.Fatalf("a reader shares: %v", answer)
	}
	ok(t, set(admin, map[string]string{"access_level": "write", "user_ids": ids[member]}), "set")
	if code := <-reader.ended; code != closedAccess || can(member) != "write" {
		t.Fatalf("given more, the screen comes in again: %d, %v", code, can(member))
	}
	if words := ok(t, call(t, routes, admin, "canvases.getContent", map[string]string{"canvas_id": made}), "getContent")["document_content"].(map[string]any)["markdown"]; words != "\n" {
		t.Fatalf("a reader wrote: %q", words)
	}
	general := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "open-plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, set(member, map[string]string{"access_level": "write", "channel_ids": general}), "set")
	if can(third) != "read" {
		t.Fatalf("a public channel's reader: %v", can(third))
	}
	ok(t, call(t, routes, third, "conversations.join", map[string]string{"channel": general}), "join")
	if can(third) != "write" {
		t.Fatalf("its member: %v", can(third))
	}
	for _, args := range []map[string]string{{"access_level": "read"}, {"access_level": "owner", "channel_ids": general},
		{"access_level": "read", "channel_ids": general, "user_ids": ids[third]}, {"access_level": "all", "user_ids": ids[third]}} {
		if answer := set(admin, args); answer["error"] != "invalid_arguments" {
			t.Fatalf("%v: %v", args, answer)
		}
	}
	ok(t, call(t, routes, admin, "canvases.access.delete", map[string]string{"canvas_id": made, "channel_ids": general}), "access.delete")
	if can(third) != "canvas_not_found" {
		t.Fatalf("taken back: %v", can(third))
	}
	ok(t, set(admin, map[string]string{"access_level": "read", "everyone": "true"}), "everyone")
	if can(third) != "read" {
		t.Fatalf("with its link: %v", can(third))
	}
	if listed := ok(t, call(t, routes, third, "files.list", nil), "files.list")["files"].([]any); len(listed) != 0 {
		t.Fatalf("a canvas one may open by its link is in their list: %v", listed)
	}
	if answer := set(member, map[string]string{"access_level": "owner", "user_ids": ids[member]}); answer["error"] != "restricted_action" {
		t.Fatalf("taking it over: %v", answer)
	}
	ok(t, set(admin, map[string]string{"access_level": "owner", "user_ids": ids[member]}), "owner")
	if can(member) != "owner" || can(admin) != "write" {
		t.Fatalf("handed over: %v, %v", can(member), can(admin))
	}
	if answer := call(t, routes, third, "canvases.delete", map[string]string{"canvas_id": made}); answer["error"] != "restricted_action" {
		t.Fatalf("another deletes it: %v", answer)
	}
}

// A canvas keeps its versions as it is edited; one put back is an edit like
// any other, and a copy is the caller's own with none of its sections' IDs.
func TestCanvasVersions(t *testing.T) {
	routes, service := serverWith(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, admin, "team.info", nil), "team.info")
	// A canvas's edits in one minute are one version.
	later := time.Now().Truncate(time.Minute).Add(5 * time.Second)
	service.canvases.web.now = func() time.Time { return later }
	made := ok(t, call(t, routes, admin, "canvases.create", map[string]string{"title": "Plan", "document_content": `{"type":"markdown","markdown":"first"}`}), "create")["canvas_id"].(string)
	edit := func(words string) {
		t.Helper()
		ok(t, call(t, routes, admin, "canvases.edit", map[string]string{"canvas_id": made,
			"changes": `[{"operation":"replace","document_content":{"type":"markdown","markdown":"` + words + `"}}]`}), "edit")
	}
	content := func(id string) any {
		return ok(t, call(t, routes, admin, "canvases.getContent", map[string]string{"canvas_id": id}), "getContent")["document_content"].(map[string]any)["markdown"]
	}
	edit("second")
	later = later.Add(30 * time.Second)
	edit("third")
	later = later.Add(time.Hour)
	edit("fourth")
	versions := ok(t, call(t, routes, admin, "canvases.versions.list", map[string]string{"canvas_id": made}), "versions")["versions"].([]any)
	if len(versions) != 2 || versions[1].(map[string]any)["version"] != float64(1) {
		t.Fatalf("the versions: %v", versions)
	}
	if shown := ok(t, call(t, routes, admin, "canvases.versions.get", map[string]string{"canvas_id": made, "version": "1"}), "get")["blocks"].([]any); len(shown) != 1 {
		t.Fatalf("the first version: %v", shown)
	}
	ok(t, call(t, routes, admin, "canvases.versions.restore", map[string]string{"canvas_id": made, "version": "1"}), "restore")
	if got := content(made); got != "third\n" {
		t.Fatalf("put back: %q", got)
	}
	copied := ok(t, call(t, routes, admin, "canvases.copy", map[string]string{"canvas_id": made, "title": "Copy"}), "copy")["canvas_id"].(string)
	if copied == made || content(copied) != "third\n" {
		t.Fatalf("the copy: %q", content(copied))
	}
	if answer := call(t, routes, admin, "canvases.create", map[string]string{"document_content": `{"type":"markdown","markdown":"> - a list"}`}); answer["error"] != "canvas_creation_failed" ||
		!strings.Contains(answer["detail"].(string), "within block quote") {
		t.Fatalf("what a canvas can't hold: %v", answer)
	}
}
