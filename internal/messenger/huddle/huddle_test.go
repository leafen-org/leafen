package huddle

import (
	"encoding/binary"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/account"
)

// seat is a person in a huddle of the test, with their two lines.
type seat struct {
	voice, picture *websocket.Conn
}

func sit(t *testing.T, relay *Relay, address, id string) seat {
	t.Helper()
	ticket, in := relay.Join("R1", id, account.Identity{UserID: id})
	if !in {
		t.Fatalf("%s isn't let in", id)
	}
	open := func(part string) *websocket.Conn {
		line, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(address, "http")+"?ticket="+ticket+"&part="+part, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = line.Close() })
		return line
	}
	return seat{voice: open("voice"), picture: open("picture")}
}

// next is the next frame of a kind on a line.
func next(t *testing.T, line *websocket.Conn, kind byte) []byte {
	t.Helper()
	_ = line.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		_, frame, err := line.ReadMessage()
		if err != nil {
			t.Fatalf("no frame of kind %d: %v", kind, err)
		}
		if frame[0] == kind {
			return frame
		}
	}
}

func frame(kind byte, whole bool, at time.Time, words string) []byte {
	made := make([]byte, head, head+len(words))
	made[0] = kind
	if whole {
		made[1] = 1
	}
	binary.BigEndian.PutUint64(made[4:], uint64(at.UnixMilli()))
	return append(made, words...)
}

// TestHuddle has two in a huddle hear and see each other, a picture begun
// from a whole one, the size asked for, what was sent answered for, and one
// cut off counted out after a while.
func TestHuddle(t *testing.T) {
	relay := New()
	relay.grace = 200 * time.Millisecond
	left := make(chan string, 4)
	relay.Left = func(_, person string) { left <- person }
	server := httptest.NewServer(relay)
	defer server.Close()
	ada, mo := sit(t, relay, server.URL, "ada"), sit(t, relay, server.URL, "mo")
	var here []map[string]any
	for len(here) != 2 {
		if err := json.Unmarshal(next(t, ada.voice, People)[head:], &here); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	send := func(line *websocket.Conn, what []byte) {
		t.Helper()
		if err := line.WriteMessage(websocket.BinaryMessage, what); err != nil {
			t.Fatal(err)
		}
	}
	send(ada.voice, frame(Voice, true, now, "hello"))
	if heard := next(t, mo.voice, Voice); string(heard[head:]) != "hello" || heard[2] == 0 {
		t.Fatalf("what Mo heard: %v", heard)
	}
	send(ada.voice, append([]byte{State, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, `{"muted":false}`...))
	for !strings.Contains(string(next(t, mo.voice, People)), `"muted":false`) {
	}
	// A picture that stands on one Mo never saw isn't handed on: a whole one
	// is asked for.
	send(ada.picture, frame(CameraLarge, false, now, "half"))
	if asked := next(t, ada.picture, Ask); asked[1] != CameraLarge {
		t.Fatalf("what is asked for: %v", asked)
	}
	send(ada.picture, frame(CameraLarge, true, time.Now(), "whole"))
	if seen := next(t, mo.picture, CameraLarge); string(seen[head:]) != "whole" {
		t.Fatalf("what Mo saw: %s", seen[head:])
	}
	if counted := next(t, ada.picture, Answer); binary.BigEndian.Uint64(counted[4:]) == 0 {
		t.Fatalf("how much came: %v", counted)
	}
	// Mo's screen has a small place for it: the small pictures come.
	send(mo.picture, append([]byte{Wants, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, `{"1:2":1}`...))
	time.Sleep(50 * time.Millisecond)
	send(ada.picture, frame(CameraSmall, true, time.Now(), "small"))
	if seen := next(t, mo.picture, CameraSmall); string(seen[head:]) != "small" {
		t.Fatalf("what Mo saw small: %s", seen[head:])
	}
	_ = mo.voice.Close()
	_ = mo.picture.Close()
	select {
	case who := <-left:
		if who != "mo" || len(relay.Here("R1")) != 1 {
			t.Fatalf("who is out: %s", who)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no one was counted out")
	}
	relay.Leave("R1", "ada")
	if len(relay.Here("R1")) != 0 || <-left != "ada" {
		t.Fatal("the huddle goes on with no one in it")
	}
}

// TestLineLets has a line that bears too little let its large pictures go
// for the small ones, and try the large again after a while.
func TestLineLets(t *testing.T) {
	l := newLine(nil)
	now := time.Now()
	l.now = func() time.Time { return now }
	if l.picture(frame(CameraLarge, true, now, "1")) || len(l.pictures) != 1 {
		t.Fatal("the first whole picture isn't kept")
	}
	// Nothing goes out, and the next comes half a second later.
	now = now.Add(500 * time.Millisecond)
	l.picture(frame(CameraLarge, false, now, "2"))
	if len(l.pictures) != 0 || l.showing["0:2"].kind != CameraSmall {
		t.Fatalf("what is late: %d waiting, %d handed on", len(l.pictures), l.showing["0:2"].kind)
	}
	if !l.picture(frame(CameraSmall, false, now, "3")) {
		t.Fatal("a small one that stands on another is handed on")
	}
	if l.picture(frame(CameraSmall, true, now, "4")) || len(l.pictures) != 1 {
		t.Fatal("the small one isn't handed on")
	}
	l.next()
	now = now.Add(30 * time.Second)
	if !l.picture(frame(CameraLarge, false, now, "5")) || l.picture(frame(CameraLarge, true, now, "6")) || l.showing["0:2"].kind != CameraLarge {
		t.Fatal("the large isn't tried again")
	}
}

// TestFall has a huddle go by its own lines once one in it says LiveKit
// doesn't reach them: everyone hears it, whoever comes after too.
func TestFall(t *testing.T) {
	relay := New()
	fell := make(chan string, 1)
	relay.Fell = func(huddle string) { fell <- huddle }
	server := httptest.NewServer(relay)
	defer server.Close()
	ada, mo := sit(t, relay, server.URL, "U1"), sit(t, relay, server.URL, "U2")
	next(t, mo.voice, People)
	if relay.Own("R1") {
		t.Fatal("it goes by its own lines from the start")
	}
	if err := ada.voice.WriteMessage(websocket.BinaryMessage, frame(Fall, true, time.Now(), "")); err != nil {
		t.Fatal(err)
	}
	next(t, mo.voice, Fall)
	if got := <-fell; got != "R1" || !relay.Own("R1") {
		t.Fatalf("%q fell", got)
	}
	next(t, sit(t, relay, server.URL, "U3").voice, Fall)
}

// TestInOrder keeps the people of a huddle in the order they came, whatever
// changes of how they stand.
func TestInOrder(t *testing.T) {
	relay := New()
	ids := []string{"U1", "U2", "U3", "U4", "U5", "U6"}
	for _, id := range ids {
		if _, ok := relay.Join("R1", id, account.Identity{UserID: id}); !ok {
			t.Fatalf("%s isn't let in", id)
		}
	}
	for range 20 {
		if here := relay.Here("R1"); !slices.Equal(here, ids) {
			t.Fatalf("who is here: %v", here)
		}
	}
}
