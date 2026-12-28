package liveline

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// What a screen says goes once and in order whatever a proxy on the way does
// to its requests, and what the server says is heard the same: a request may
// be passed on twice, its answer lost, or both.

// screen says and hears as shared-web/src/liveLine.ts does, over a way that
// loses answers and passes requests on twice.
type screen struct {
	t     *testing.T
	at    string
	tab   string
	fresh bool
	loses func() bool
	heard int64
}

func newKey() string {
	key := make([]byte, 16)
	_, _ = rand.Read(key)
	return hex.EncodeToString(key)
}

func pack(head said, messages ...[]byte) []byte {
	text, err := json.Marshal(head)
	if err != nil {
		panic(err)
	}
	whole := binary.BigEndian.AppendUint32(nil, uint32(len(text)))
	return append(append(whole, text...), bytes.Join(messages, nil)...)
}

// ask sends one request until an answer comes back.
func (one *screen) ask(head said, messages ...[]byte) (answer, [][]byte) {
	one.t.Helper()
	head.Tab, head.Fresh, head.Heard = one.tab, one.fresh, one.heard
	body := pack(head, messages...)
	for {
		response, err := http.Post(one.at+Path, "", bytes.NewReader(body))
		if err != nil {
			one.t.Fatal(err)
		}
		whole, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK {
			one.t.Fatalf("answered %d %q", response.StatusCode, whole)
		}
		if one.loses != nil && one.loses() {
			continue
		}
		one.fresh = false
		length := int(binary.BigEndian.Uint32(whole))
		told, rest, said := answer{}, whole[4+length:], [][]byte{}
		if err := json.Unmarshal(whole[4:4+length], &told); err != nil {
			one.t.Fatal(err)
		}
		for _, each := range told.Frames {
			said = append(said, rest[:each.Bytes])
			rest = rest[each.Bytes:]
		}
		return told, said
	}
}

// hear hears until enough says so.
func (one *screen) hear(enough func(frame, []byte) bool) {
	one.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); {
		told, said := one.ask(said{Hold: true, Seen: true})
		done := false
		for at, each := range told.Frames {
			number := told.First + int64(at)
			if number <= one.heard {
				continue
			}
			if number != one.heard+1 {
				one.t.Fatalf("heard %d after %d", number, one.heard)
			}
			one.heard = number
			done = enough(each, said[at]) || done
		}
		if done {
			return
		}
	}
	one.t.Fatal("not heard in time")
}

// place is a server whose every socket says back what it is told, and says
// what reached it.
type place struct {
	mu      sync.Mutex
	came    []string
	request *http.Request
}

func (here *place) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	if request.URL.Path == Path {
		return
	}
	if request.URL.Path == "/refused" {
		http.Error(response, "no", http.StatusForbidden)
		return
	}
	upgrader := websocket.Upgrader{Subprotocols: []string{"leafen"}, CheckOrigin: func(*http.Request) bool { return true }}
	conn, err := upgrader.Upgrade(response, request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	here.mu.Lock()
	here.request = request
	here.mu.Unlock()
	for {
		kind, message, err := conn.ReadMessage()
		if err != nil {
			return
		}
		here.mu.Lock()
		here.came = append(here.came, string(message))
		here.mu.Unlock()
		if string(message) == "end me" {
			_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1008, "logged out"), time.Now().Add(time.Second))
			continue
		}
		if conn.WriteMessage(kind, message) != nil {
			return
		}
	}
}

func openPlace(t *testing.T) (*place, *Door, *httptest.Server) {
	here := &place{}
	door := NewDoor(here)
	server := httptest.NewServer(door.Front(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.URL.Path == Path && request.Method == http.MethodPost {
			door.Meet(response, request)
			return
		}
		here.ServeHTTP(response, request)
	})))
	t.Cleanup(func() {
		// Every request held is let go as the server stops.
		door.Stop()
		server.Close()
	})
	return here, door, server
}

func chance(percent int64) bool {
	drawn, _ := rand.Int(rand.Reader, big.NewInt(100))
	return drawn.Int64() < percent
}

func TestWhatIsSaidComesOnceAndInOrder(t *testing.T) {
	here, _, server := openPlace(t)
	one := &screen{t: t, at: server.URL, tab: newKey(), fresh: true, loses: func() bool { return chance(30) }}
	one.ask(said{First: 1, Frames: []frame{{Line: 1, Is: isOpen, Path: "/room?x=1", Protocols: []string{"leafen", "leafen.token.t"}}}})
	one.hear(func(each frame, _ []byte) bool {
		if each.Is != isOpened || each.Protocol != "leafen" {
			t.Fatalf("opened as %+v", each)
		}
		return true
	})
	const words = 300
	speaks, spoke := *one, make(chan struct{})
	go func() {
		defer close(spoke)
		number := int64(2)
		for at := 0; at < words; {
			head, messages := said{First: number}, [][]byte{}
			for range 1 + at%7 {
				if at == words {
					break
				}
				word := fmt.Appendf(nil, "word %d", at)
				head.Frames = append(head.Frames, frame{Line: 1, Is: isText, Bytes: len(word)})
				messages = append(messages, word)
				at++
				number++
			}
			// Passed on twice, the two at once.
			twice := pack(func() said { again := head; again.Tab = one.tab; return again }(), messages...)
			both := sync.WaitGroup{}
			both.Go(func() {
				if response, err := http.Post(server.URL+Path, "", bytes.NewReader(twice)); err == nil {
					_ = response.Body.Close()
				}
			})
			told, _ := speaks.ask(head, messages...)
			both.Wait()
			if told.Took != number-1 {
				t.Errorf("took %d, want %d", told.Took, number-1)
			}
		}
	}()
	next := 0
	one.hear(func(each frame, message []byte) bool {
		if each.Is != isText || string(message) != fmt.Sprintf("word %d", next) {
			t.Fatalf("heard %q, want word %d", message, next)
		}
		next++
		return next == words
	})
	<-spoke
	here.mu.Lock()
	defer here.mu.Unlock()
	if len(here.came) != words {
		t.Fatalf("%d words came, want %d", len(here.came), words)
	}
	for at, word := range here.came {
		if word != fmt.Sprintf("word %d", at) {
			t.Fatalf("%q came in place %d", word, at)
		}
	}
	if here.request.URL.RawQuery != "x=1" || here.request.Header.Get("Sec-WebSocket-Protocol") == "" || !strings.HasPrefix(here.request.RemoteAddr, "127.0.0.1:") {
		t.Fatalf("opened as %s from %s with %v", here.request.URL, here.request.RemoteAddr, here.request.Header)
	}
}

func TestALongMessageInPartsIsOne(t *testing.T) {
	here, _, server := openPlace(t)
	one := &screen{t: t, at: server.URL, tab: newKey(), fresh: true}
	one.ask(said{First: 1, Frames: []frame{{Line: 4, Is: isOpen, Path: "/room"}}})
	part := bytes.Repeat([]byte("leafen "), partBytes/7)
	for at := range int64(5) {
		one.ask(said{First: 2 + at, Frames: []frame{{Line: 4, Is: isBinary, Bytes: len(part), More: at < 4}}}, part)
	}
	one.hear(func(each frame, message []byte) bool {
		if each.Is == isOpened {
			return false
		}
		if each.Is != isBinary || !bytes.Equal(message, bytes.Repeat(part, 5)) {
			t.Fatalf("heard %d bytes as %s", len(message), each.Is)
		}
		return true
	})
	if len(here.came) != 1 {
		t.Fatalf("%d messages came, want 1", len(here.came))
	}
}

func TestALineEndsAsItsSocketDoes(t *testing.T) {
	_, door, server := openPlace(t)
	one := &screen{t: t, at: server.URL, tab: newKey(), fresh: true}
	word := []byte("end me")
	one.ask(said{First: 1, Frames: []frame{
		{Line: 1, Is: isOpen, Path: "/room"}, {Line: 2, Is: isOpen, Path: "/refused"}, {Line: 3, Is: isOpen, Path: "/room"},
		{Line: 1, Is: isText, Bytes: len(word)}, {Line: 3, Is: isClose, Code: 4001, Reason: "left"},
	}}, word)
	ends := map[int]frame{}
	one.hear(func(each frame, _ []byte) bool {
		if each.Is == isClosed || each.Is == isRefused {
			ends[each.Line] = each
		}
		return len(ends) == 3
	})
	if ends[1].Code != 1008 || ends[1].Reason != "logged out" || ends[2].Status != http.StatusForbidden || ends[3].Code != 4001 {
		t.Fatalf("ended as %+v", ends)
	}
	// The server stopping closes what is open, which the screen still hears.
	one.ask(said{First: 6, Frames: []frame{{Line: 5, Is: isOpen, Path: "/room"}}})
	one.hear(func(each frame, _ []byte) bool { return each.Is == isOpened })
	door.Stop()
	one.hear(func(each frame, _ []byte) bool {
		if each.Is != isClosed || each.Code != abnormalClosure {
			t.Fatalf("stopped as %+v", each)
		}
		return true
	})
}

func TestATabTheServerDoesNotKnowIsGone(t *testing.T) {
	_, _, server := openPlace(t)
	for _, each := range []struct {
		head   said
		status int
	}{{said{Tab: newKey(), Heard: 4}, http.StatusGone}, {said{}, http.StatusOK}, {said{Tab: "../x"}, http.StatusBadRequest}} {
		response, err := http.Post(server.URL+Path, "", bytes.NewReader(pack(each.head)))
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != each.status {
			t.Errorf("%+v answered %d, want %d", each.head, response.StatusCode, each.status)
		}
	}
}

// Six tabs of one browser each with a request held would leave its other
// requests no connection to the server.
func TestABrowserHasOnlySoManyRequestsHeld(t *testing.T) {
	_, door, server := openPlace(t)
	browser, ends := newKey(), make(chan answer, 12)
	hold := func(seen bool) {
		one := &screen{t: t, at: server.URL, tab: newKey(), fresh: true}
		go func() {
			told, _ := one.ask(said{Browser: browser, Hold: true, Seen: seen})
			ends <- told
		}()
		time.Sleep(50 * time.Millisecond)
	}
	held := func() int {
		door.holds.mu.Lock()
		defer door.holds.mu.Unlock()
		return len(door.holds.of[browser])
	}
	for _, seen := range []bool{false, false, false, false} {
		hold(seen)
	}
	if told := <-ends; told.Again != againOutOfSight.Milliseconds() || held() != holdsMost {
		t.Fatalf("the fourth out of sight told %d with %d held", told.Again, held())
	}
	for range 3 {
		hold(true)
		if told := <-ends; told.Again != againOutOfSight.Milliseconds() || held() != holdsMost {
			t.Fatalf("one out of sight told %d with %d held", told.Again, held())
		}
	}
	hold(true)
	if told := <-ends; told.Again != againSeen.Milliseconds() || held() != holdsMost {
		t.Fatalf("one in view told %d with %d held", told.Again, held())
	}
}

// An app's page, of no origin, asks at the door by its name under the
// addresses it may open already; under any other the name is a page's own.
func TestTheDoorHasItsNameOnlyWhereAnAppsPageReaches(t *testing.T) {
	_, door, server := openPlace(t)
	door.Reaches = func(origin, path string) bool { return origin != "null" || strings.HasPrefix(path, "/rooms/") }
	for path, there := range map[string]bool{"/rooms/" + FrameName: true, "/rooms/a": false, "/files/" + FrameName: false} {
		response, err := http.Post(server.URL+path, "", bytes.NewReader(pack(said{})))
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if (response.StatusCode == http.StatusOK) != there {
			t.Errorf("asked at %s it answered %d", path, response.StatusCode)
		}
	}
}

// Whoever looks how live connections go at an address asks the door there as
// a screen does, and hears it only where the door itself answers.
func TestTheDoorAnswersWhoAsksWhetherItIsThere(t *testing.T) {
	door := NewDoor(http.NotFoundHandler())
	defer door.Stop()
	stops := false
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if stops {
			// A proxy's own page, or a sign-in's in front of the server.
			_, _ = io.WriteString(response, "<h1>proxy</h1>")
			return
		}
		door.Meet(response, request)
	}))
	defer server.Close()
	if !Answers(t.Context(), server.Client(), server.URL+"/") {
		t.Fatal("the door didn't answer")
	}
	stops = true
	if Answers(t.Context(), server.Client(), server.URL) {
		t.Fatal("a page of another's was taken for the door")
	}
}

// A tab that says and never hears keeps no more of the server than one whose
// messages wait: what it is told of its lines counts though it has no bytes,
// and anyone may begin a tab.
func TestWhatIsNotHeardIsBounded(t *testing.T) {
	door := NewDoor(&place{})
	server := httptest.NewServer(door.Front(http.HandlerFunc(door.Meet)))
	defer server.Close()
	defer door.Stop()
	key, client := newKey(), &http.Client{Timeout: 2 * time.Second}
	for request := range 200 {
		head := said{Tab: key, Fresh: true, First: int64(request*framesMost + 1)}
		for at := range framesMost {
			head.Frames = append(head.Frames, frame{Line: request*framesMost + at + 1, Is: isOpen, Path: "/refused"})
		}
		response, err := client.Post(server.URL+Path, "", bytes.NewReader(pack(head)))
		if err != nil {
			// It waits for the tab to hear, as a message to a full tab does.
			break
		}
		_ = response.Body.Close()
	}
	whole := door.known(key)
	if whole == nil {
		t.Fatal("the tab ended before it was silent")
	}
	whole.mu.Lock()
	waiting := len(whole.waiting)
	whole.mu.Unlock()
	if most := tabWaitingBytes/frameBytes + linesMost + 1; waiting > most {
		t.Fatalf("%d frames wait for a tab that hears nothing, over %d", waiting, most)
	}
}
