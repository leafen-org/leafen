package realtime

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/account"
)

// next reads the connection's next event of a type, skipping others.
func next(t *testing.T, socket *websocket.Conn, kind string) Event {
	t.Helper()
	for {
		_ = socket.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, data, err := socket.ReadMessage()
		if err != nil {
			t.Fatalf("waiting for %s: %v", kind, err)
		}
		event := Event{}
		if err := json.Unmarshal(data, &event); err != nil {
			t.Fatal(err)
		}
		if event["type"] == kind {
			return event
		}
	}
}

// A person is active once their screen says they did something, away by
// their own word or after doing nothing for a while, and those who follow
// them hear each change once; a library's connection, which says nothing,
// counts as active while it is open; whom one may not see one can't follow.
func TestPresence(t *testing.T) {
	hub := New()
	now := time.Now()
	hub.now = func() time.Time { return now }
	server := httptest.NewServer(hub)
	defer server.Close()
	connect := func(who string, always bool) *websocket.Conn {
		ticket, err := hub.Ticket(account.Identity{UserID: who, SessionID: "s"}, always)
		if err != nil {
			t.Fatal(err)
		}
		socket, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/?ticket="+ticket, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = socket.Close() })
		next(t, socket, "hello")
		return socket
	}
	ada, mo := connect("ada", false), connect("mo", false)
	say := func(socket *websocket.Conn, event Event) {
		if err := socket.WriteJSON(event); err != nil {
			t.Fatal(err)
		}
	}
	say(ada, Event{"type": "presence_sub", "ids": []string{"mo", "bot"}})
	if first := next(t, ada, "presence_change"); first["presence"] != "away" || len(first["users"].([]any)) != 2 {
		t.Fatalf("before anyone did anything: %v", first)
	}
	say(mo, Event{"type": "tickle"})
	if change := next(t, ada, "presence_change"); change["presence"] != "active" || change["user"] != "mo" {
		t.Fatalf("mo came: %v", change)
	}
	bot := connect("bot", true)
	if change := next(t, ada, "presence_change"); change["presence"] != "active" || change["user"] != "bot" {
		t.Fatalf("the bot came: %v", change)
	}
	hub.SetManualAway("mo", true)
	if said := next(t, mo, "manual_presence_change"); said["presence"] != "away" {
		t.Fatalf("mo's own window: %v", said)
	}
	if change := next(t, ada, "presence_change"); change["presence"] != "away" || change["user"] != "mo" {
		t.Fatalf("mo set themselves away: %v", change)
	}
	if standing := hub.Standing("mo"); standing.Active || !standing.ManualAway || !standing.Online || standing.Connections != 1 {
		t.Fatalf("mo's standing: %+v", standing)
	}
	hub.SetManualAway("mo", false)
	if change := next(t, ada, "presence_change"); change["presence"] != "active" {
		t.Fatalf("mo is back: %v", change)
	}
	now = now.Add(idleAfter + time.Second)
	hub.Settle()
	if change := next(t, ada, "presence_change"); change["presence"] != "away" || change["user"] != "mo" {
		t.Fatalf("mo did nothing for a while: %v", change)
	}
	if !hub.Standing("bot").Active {
		t.Fatal("the bot's connection counts as active while it is open")
	}
	_ = bot.Close()
	for deadline := time.Now().Add(2 * time.Second); hub.Connected("bot") && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	now = now.Add(leaveGrace + time.Second)
	hub.Settle()
	if change := next(t, ada, "presence_change"); change["presence"] != "away" || change["user"] != "bot" {
		t.Fatalf("the bot left: %v", change)
	}
}
