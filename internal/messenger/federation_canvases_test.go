package messenger

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"

	"leafen.org/leafen/internal/messenger/realtime"
)

// A shared channel's canvas is its host's: made from the copy it is there,
// the copy's tabs and reads are the host's, and the copy's screen joins the
// host's room through the copy.
func TestSharedCanvas(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	made := ok(t, callAt(t, atB, member, "mo@b.test", "conversations.canvases.create", map[string]string{"channel_id": channel,
		"document_content": `{"type":"markdown","markdown":"# Synthetic plan\n\nfrom the copy"}`}), "create on B")["canvas_id"].(string)
	hasTab := func(at, who, email string) bool {
		for _, one := range ok(t, callAt(t, at, who, email, "conversations.tabs.list", map[string]string{"channel": channel}), "tabs")["tabs"].([]any) {
			if detail, _ := one.(map[string]any)["data"].(map[string]any); detail["file_id"] == made {
				return true
			}
		}
		return false
	}
	if !hasTab(atA, admin, "ada@a.test") || !hasTab(atB, member, "mo@b.test") {
		t.Fatal("the canvas isn't a tab on both")
	}
	content := ok(t, callAt(t, atB, member, "mo@b.test", "canvases.getContent", map[string]string{"canvas_id": made}), "content on B")
	if !strings.Contains(content["document_content"].(map[string]any)["markdown"].(string), "from the copy") {
		t.Fatalf("content on B: %v", content)
	}
	connected := ok(t, callAt(t, atB, member, "mo@b.test", "canvases.connect", map[string]string{"canvas_id": made}), "connect on B")
	if connected["access"] != "write" && connected["access"] != "owner" {
		t.Fatalf("access: %v", connected)
	}
	socket := strings.Replace(atB, "http", "ws", 1) + "/canvases/" + connected["room"].(string) + "?ticket=" + connected["ticket"].(string)
	conn, _, err := gws.DefaultDialer.Dial(socket, nil)
	if err != nil {
		t.Fatalf("joining through B: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, message, err := conn.ReadMessage(); err != nil || len(message) == 0 {
		t.Fatalf("nothing from A's room: %v", err)
	}
	// The ticket is spent.
	if _, _, err := gws.DefaultDialer.Dial(socket, nil); err == nil {
		t.Fatal("a ticket taken twice")
	}
}

// A connection passed to its host's room is asked again as any canvas's is:
// it ends as its person may no longer act, as they leave the channel and as
// the host is cut off.
func TestSharedCanvasAskedAgain(t *testing.T) {
	_, serviceB, atA, atB := twoServers(t)
	const admin, member = "admin00000000001", "member0000000002"
	var stopped atomic.Bool
	serviceB.web.live.MayAct = func(_ context.Context, who string) (bool, error) { return who != member || !stopped.Load(), nil }
	for _, at := range []string{atA, atB} {
		ok(t, callAt(t, at, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		ok(t, callAt(t, at, member, "mo@b.test", "team.info", nil), "team.info")
	}
	onB := func(method string, args map[string]string) map[string]any {
		return callAt(t, atB, member, "mo@b.test", method, args)
	}
	share := func(name string) string {
		channel := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.create", map[string]string{"name": name}), "create")["channel"].(map[string]any)["id"].(string)
		link := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test"}), "invite")["url"].(string)
		ok(t, onB("conversations.acceptSharedInvite", map[string]string{"link": link}), "accept")
		return channel
	}
	canvases := map[string]string{}
	open := func(channel string) chan int {
		t.Helper()
		if canvases[channel] == "" {
			canvases[channel] = ok(t, onB("conversations.canvases.create", map[string]string{"channel_id": channel,
				"document_content": `{"type":"markdown","markdown":"# Synthetic"}`}), "canvas")["canvas_id"].(string)
		}
		connected := ok(t, onB("canvases.connect", map[string]string{"canvas_id": canvases[channel]}), "connect")
		conn, _, err := gws.DefaultDialer.Dial(strings.Replace(atB, "http", "ws", 1)+"/canvases/"+connected["room"].(string)+"?ticket="+connected["ticket"].(string), nil)
		if err != nil {
			t.Fatalf("joining through B: %v", err)
		}
		t.Cleanup(func() { conn.Close() })
		ended, first := make(chan int, 1), make(chan bool, 1)
		go func() {
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					code := 0
					if closed, ok := err.(*gws.CloseError); ok {
						code = closed.Code
					}
					ended <- code
					return
				}
				select {
				case first <- true:
				default:
				}
			}
		}()
		<-first
		return ended
	}
	still := func(ended chan int, what string) {
		t.Helper()
		select {
		case code := <-ended:
			t.Fatalf("%s: ended with %d", what, code)
		case <-time.After(300 * time.Millisecond):
		}
	}
	gone := func(ended chan int, want int, what string) {
		t.Helper()
		select {
		case code := <-ended:
			if code != want {
				t.Fatalf("%s: ended with %d, want %d", what, code, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: goes on", what)
		}
	}
	me, _, err := serviceB.Data().UserPK(t.Context(), ok(t, onB("auth.test", nil), "who")["user_id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	first := share("first-plans")
	ended := open(first)
	serviceB.web.canvases.recheckPerson(me)
	still(ended, "nothing changed")
	stopped.Store(true)
	serviceB.web.canvases.recheckPerson(me)
	gone(ended, realtime.ClosedInactive, "its person may not act")
	stopped.Store(false)

	ended = open(first)
	ok(t, onB("conversations.leave", map[string]string{"channel": first}), "leave")
	gone(ended, closedAccess, "its person left the channel")

	second := share("second-plans")
	ended = open(second)
	team := ok(t, callAt(t, atB, admin, "ada@a.test", "team.externalTeams.list", nil), "teams")["organizations"].([]any)[0].(map[string]any)["team_id"].(string)
	ok(t, callAt(t, atB, admin, "ada@a.test", "team.externalTeams.disconnect", map[string]string{"target_team": team}), "cut off")
	gone(ended, closedAccess, "its host cut off")
}

// A list made as a shared channel's tab from a copy is the host's, and its
// items are written and read there.
func TestSharedList(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	list := ok(t, callAt(t, atB, member, "mo@b.test", "slackLists.create", map[string]string{"name": "Synthetic list", "channel_id": channel,
		"schema": `[{"key":"name","name":"Name","type":"text","is_primary_column":true}]`}),
		"create on B")["list_id"].(string)
	ok(t, callAt(t, atB, member, "mo@b.test", "conversations.tabs.add", map[string]string{"channel": channel, "file_id": list}), "tab on B")
	if got := ok(t, callAt(t, atA, admin, "ada@a.test", "slackLists.info", map[string]string{"list_id": list}), "info on A"); got["list"] == nil {
		t.Fatalf("not on A: %v", got)
	}
	info := ok(t, callAt(t, atB, member, "mo@b.test", "slackLists.info", map[string]string{"list_id": list}), "info on B")
	task := listColumn(t, info, "name")
	ok(t, callAt(t, atB, member, "mo@b.test", "slackLists.items.create", map[string]string{"list_id": list,
		"initial_fields": `[{"column_id":"` + task + `","text":"Synthetic task from the copy"}]`}), "item on B")
	items := ok(t, callAt(t, atA, admin, "ada@a.test", "slackLists.items.list", map[string]string{"list_id": list}), "items on A")["items"].([]any)
	if len(items) == 0 {
		t.Fatal("no item on A")
	}
}
