package messenger

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/realtime"
)

// Typing: one person's line says they type in a channel; another in it
// hears user_typing, at most once in a few seconds; nobody hears of
// typing in a channel the typist isn't in.
func TestTyping(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	adminID := ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["user_id"].(string)
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	elsewhere := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "elsewhere", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	listening := httptest.NewServer(routes)
	defer listening.Close()
	line := func(who string) *websocket.Conn {
		address, _ := url.Parse(ok(t, call(t, routes, who, "rtm.connect", nil), "rtm.connect")["url"].(string))
		socket, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(listening.URL, "http")+address.Path+"?"+address.RawQuery, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { socket.Close() })
		var hello map[string]any
		_ = socket.SetReadDeadline(time.Now().Add(5 * time.Second))
		if err := socket.ReadJSON(&hello); err != nil || hello["type"] != "hello" {
			t.Fatalf("hello: %v %v", hello, err)
		}
		return socket
	}
	typist, hearer := line(admin), line(member)
	heard := func(within time.Duration) []map[string]any {
		got := []map[string]any{}
		_ = hearer.SetReadDeadline(time.Now().Add(within))
		for {
			var event map[string]any
			if hearer.ReadJSON(&event) != nil {
				return got
			}
			if event["type"] == "user_typing" {
				got = append(got, event)
			}
		}
	}
	for range 3 {
		if err := typist.WriteJSON(map[string]any{"type": "typing", "channel": elsewhere}); err != nil {
			t.Fatal(err)
		}
		if err := typist.WriteJSON(map[string]any{"type": "typing", "channel": plans, "thread_ts": "1700000000.000100"}); err != nil {
			t.Fatal(err)
		}
	}
	got := heard(1500 * time.Millisecond)
	if len(got) != 1 || got[0]["channel"] != plans || got[0]["user"] != adminID || got[0]["thread_ts"] != "1700000000.000100" {
		t.Fatalf("typing heard: %v", got)
	}
}

// However many places one person's client says they type in, few are kept
// and told, and what is no place leaves nothing.
func TestTypingKeepsLittle(t *testing.T) {
	_, service := serverWith(t)
	who := account.Identity{UserID: "member0000000002"}
	typing := func(channel, thread string) {
		service.web.heardTyping(who, realtime.Event{"type": "typing", "channel": channel, "thread_ts": thread})
	}
	typing("C0000000001", strings.Repeat("x", 100_000))
	typing(strings.Repeat("C", 100_000), "")
	typing("not a channel", "")
	if kept := len(service.web.typing.last); kept != 0 {
		t.Fatalf("%d people kept of what is no place", kept)
	}
	before := runtime.NumGoroutine()
	for i := range 20_000 {
		typing("C0000000001", fmt.Sprintf("1700000000.%06d", i))
	}
	if kept := len(service.web.typing.last[who.UserID]); kept > typingPlaces {
		t.Fatalf("%d places kept of one person", kept)
	}
	if more := runtime.NumGoroutine() - before; more > 2*typingPlaces {
		t.Fatalf("%d more going on for one person", more)
	}
}
