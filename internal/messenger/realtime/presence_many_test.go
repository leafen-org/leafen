package realtime

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/account"
)

// A screen following as many people as one connection follows, of IDs as
// long as any, stays on its line and hears how they stand.
func TestPresenceManyFollowed(t *testing.T) {
	hub := New()
	server := httptest.NewServer(hub)
	defer server.Close()
	ticket, err := hub.Ticket(account.Identity{UserID: "ada", SessionID: "s"}, false)
	if err != nil {
		t.Fatal(err)
	}
	socket, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/?ticket="+ticket, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	next(t, socket, "hello")
	ids := make([]string, followMost)
	for at := range ids {
		ids[at] = fmt.Sprintf("U%015d", at)
	}
	if err := socket.WriteJSON(Event{"type": "presence_sub", "ids": ids}); err != nil {
		t.Fatal(err)
	}
	if told := next(t, socket, "presence_change"); len(told["users"].([]any)) != followMost {
		t.Fatalf("how they stand: %d", len(told["users"].([]any)))
	}
}
