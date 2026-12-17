package realtime

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/account"
)

// open connects to the hub as a person, reading its hello.
func open(t *testing.T, hub *Hub, server *httptest.Server, who string) *websocket.Conn {
	t.Helper()
	ticket, err := hub.Ticket(account.Identity{UserID: who, SessionID: "s"}, true)
	if err != nil {
		t.Fatal(err)
	}
	socket, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/?ticket="+ticket, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = socket.Close() })
	_ = socket.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, data, err := socket.ReadMessage(); err != nil || !strings.Contains(string(data), "hello") {
		t.Fatalf("hello: %s %v", data, err)
	}
	return socket
}

// An open connection whose person may no longer act is closed at the next
// check, saying account_inactive, and gets nothing sent after; another
// person's stays; opening one again is refused. Drop closes at once.
func TestConnectionsFollowWhetherTheirPersonMayAct(t *testing.T) {
	var off atomic.Value
	off.Store("")
	hub := New()
	hub.checkEvery = 50 * time.Millisecond
	hub.MayAct = func(_ context.Context, id string) (bool, error) { return id != off.Load().(string), nil }
	server := httptest.NewServer(hub)
	defer server.Close()

	gone := open(t, hub, server, "gone")
	stays := open(t, hub, server, "stays")
	off.Store("gone")
	_ = gone.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, err := gone.ReadMessage()
	closed := &websocket.CloseError{}
	if !errors.As(err, &closed) || closed.Code != ClosedInactive || closed.Text != "account_inactive" {
		t.Fatalf("the switched-off person's connection: %v", err)
	}
	hub.Send([]string{"stays", "gone"}, Event{"type": "message", "text": "after"})
	_ = stays.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, data, err := stays.ReadMessage(); err != nil || !strings.Contains(string(data), "after") {
		t.Fatalf("the other person's connection: %s %v", data, err)
	}
	if hub.Connected("gone") {
		t.Fatal("the switched-off person is still connected")
	}
	ticket, _ := hub.Ticket(account.Identity{UserID: "gone", SessionID: "s"}, true)
	if _, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/?ticket="+ticket, nil); err == nil || response == nil || response.StatusCode != 403 {
		t.Fatalf("connecting again: %v", err)
	}

	hub.checkEvery = time.Hour
	dropped := open(t, hub, server, "stays")
	hub.Drop("stays")
	_ = dropped.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := dropped.ReadMessage(); !errors.As(err, &closed) || closed.Code != ClosedInactive {
		t.Fatalf("a dropped connection: %v", err)
	}
}

// A connection whose sign-in was logged out is closed at the next check, the
// same person's connection from another sign-in staying; opening one with
// the logged-out sign-in is refused.
func TestConnectionsFollowTheirSignIn(t *testing.T) {
	var out atomic.Value
	out.Store("")
	hub := New()
	hub.checkEvery = 50 * time.Millisecond
	hub.SessionAlive = func(_ context.Context, person account.Identity) (bool, error) {
		return person.SessionID != out.Load().(string), nil
	}
	server := httptest.NewServer(hub)
	defer server.Close()
	dial := func(session string) *websocket.Conn {
		t.Helper()
		ticket, _ := hub.Ticket(account.Identity{UserID: "ada", SessionID: session}, true)
		socket, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/?ticket="+ticket, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, data, err := socket.ReadMessage(); err != nil || !strings.Contains(string(data), "hello") {
			t.Fatalf("hello: %s %v", data, err)
		}
		return socket
	}
	laptop, phone := dial("laptop"), dial("phone")
	defer phone.Close()
	out.Store("laptop")
	_ = laptop.SetReadDeadline(time.Now().Add(2 * time.Second))
	closed := &websocket.CloseError{}
	if _, _, err := laptop.ReadMessage(); !errors.As(err, &closed) || closed.Code != ClosedInactive {
		t.Fatalf("the logged-out sign-in's connection: %v", err)
	}
	hub.Send([]string{"ada"}, Event{"type": "message", "text": "after"})
	_ = phone.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, data, err := phone.ReadMessage(); err != nil || !strings.Contains(string(data), "after") {
		t.Fatalf("the other sign-in's connection: %s %v", data, err)
	}
	ticket, _ := hub.Ticket(account.Identity{UserID: "ada", SessionID: "laptop"}, true)
	if _, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/?ticket="+ticket, nil); err == nil || response == nil || response.StatusCode != 401 {
		t.Fatalf("connecting again with the logged-out sign-in: %v", err)
	}
}
