package media

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/pion/turn/v5"

	"leafen.org/leafen/internal/mediadoor"
)

// TestMedia gives someone a place in a huddle's room, which LiveKit takes
// at the server's own address; and the way there through the same door
// reaches its media and no other port of this computer.
func TestMedia(t *testing.T) {
	// Another LiveKit of this computer's, at its usual port.
	if other, err := net.Listen("tcp", ":7881"); err == nil {
		defer other.Close()
	}
	server := New()
	mux := http.NewServeMux()
	mux.Handle("/messenger/huddle/media/", server.Handler("/messenger/huddle/media/"))
	page := httptest.NewUnstartedServer(mux)
	page.Listener = mediadoor.Split(page.Listener)
	page.Start()
	t.Cleanup(page.Close)

	place, err := server.Join("R1", "U1", "Ada", page.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.now().stop)
	address, _ := url.Parse(page.URL)
	if len(place.Ways) != 1 || place.Ways[0].URLs[0] != "turn:"+address.Host+"?transport=tcp" {
		t.Fatalf("the ways there: %+v", place.Ways)
	}
	ask := func(path string) int {
		answer, err := http.Get(page.URL + "/messenger/huddle/media/" + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = answer.Body.Close()
		return answer.StatusCode
	}
	if got := ask("rtc/validate?access_token=" + place.Token); got != http.StatusOK {
		t.Fatalf("its word: %d", got)
	}
	if got := ask("rtc/validate?access_token=none"); got != http.StatusUnauthorized {
		t.Fatalf("a word that is none: %d", got)
	}
	if got := ask("twirp/livekit.RoomService/ListRooms"); got != http.StatusNotFound {
		t.Fatalf("LiveKit's administration from outside: %d", got)
	}

	// Another program's port here, which nobody reaches through the door.
	other, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	conn, err := net.Dial("tcp", address.Host)
	if err != nil {
		t.Fatal(err)
	}
	client, err := turn.NewClient(&turn.ClientConfig{TURNServerAddr: address.Host, Conn: turn.NewSTUNConn(conn), Username: place.Ways[0].Username, Password: place.Ways[0].Credential, Realm: "leafen"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := client.Listen(); err != nil {
		t.Fatal(err)
	}
	relay, err := client.Allocate()
	if err != nil {
		t.Fatalf("the door: %v", err)
	}
	defer relay.Close()
	if _, err := relay.WriteTo([]byte("hello"), other.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	_ = other.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	if n, _, err := other.ReadFrom(make([]byte, 100)); err == nil {
		t.Fatalf("another port of this computer was reached: %d bytes", n)
	}
	server.Leave(context.Background(), "R1", "U1")
	server.End(context.Background(), "R1")
}

func TestDoorOf(t *testing.T) {
	for origin, want := range map[string]string{"https://leafen.test": "turns:leafen.test:443?transport=tcp", "http://127.0.0.1:19080": "turn:127.0.0.1:19080?transport=tcp",
		"https://leafen.test:8443": "turns:leafen.test:8443?transport=tcp", "": "", "http://[::1]:80": "turn:[::1]:80?transport=tcp"} {
		if got := doorOf(origin); got != want {
			t.Errorf("%s: %s, not %s", origin, got, want)
		}
	}
}
