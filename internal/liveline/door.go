// Package liveline has a screen's live connections go by plain requests where
// a proxy before the server stops WebSockets: many a reverse proxy passes
// them on only once it is told to (nginx without its Upgrade header, a NAS's
// proxy host), and a server behind one worked but for everything live — the
// words two people write on a page, a message as it comes —, each screen
// saying it was offline.
//
// What a screen says on its WebSockets comes in requests of its own, and what
// they say goes back in one the server holds until there is something
// (contracts/live-line-wire.json). For each of them the server opens a real
// WebSocket to itself, within its process, from where the request came with
// what it brought: so each place that takes one — a page's room, the
// messenger's, an app's — takes it by the code it always did, with the same
// sign-in, permission, limits and close codes, and knows nothing of the way
// it came. Nothing is kept: a server started again knows none of them, and a
// screen told so finds its connections closed, as after any restart.
package liveline

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Door is where a server takes them.
type Door struct {
	// Reaches says whether a page at an origin may open a line to a path; nil
	// for any. The path's own rules then hold as they do for a WebSocket.
	Reaches func(origin, path string) bool
	// Begins hears a tab begin, with the server's address as its page has it.
	Begins func(at string)

	within *inside
	holds  holds

	mu       sync.Mutex
	tabs     map[string]*tab
	stopping chan struct{}
	stopped  bool
}

// NewDoor is the door of a server that answers by handler.
func NewDoor(handler http.Handler) *Door {
	return &Door{within: newInside(handler), tabs: map[string]*tab{}, stopping: make(chan struct{}), holds: holds{of: map[string][]*hold{}}}
}

// keys are what a tab and a browser may be named by.
var keys = regexp.MustCompile(`^[0-9a-f]{32}$`)

type askedKey struct{}

// asked is a request read at the door.
type asked struct {
	said
	words []spoken
}

// reply is an answer with its frames' messages.
type reply struct {
	took, first int64
	words       []spoken
	bytes       int
	again       time.Duration
}

// Front stands before the server's routes: a request of a tab the door knows
// is answered here, as a WebSocket's messages pass no route once it is open.
// Any other goes on, and one to the door meets the server's limits and
// refusals on its way to Meet, as the opening of a WebSocket does.
func (door *Door) Front(routes http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		request = door.atDoor(request)
		if request.URL.Path != Path || request.Method != http.MethodPost {
			routes.ServeHTTP(response, request)
			return
		}
		came, err := read(request.Body)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, errTooMuch) {
				status = http.StatusRequestEntityTooLarge
			}
			allow(response)
			http.Error(response, "not what a live line says", status)
			return
		}
		if whole := door.known(came.Tab); whole != nil {
			door.answer(response, request, whole, came)
			return
		}
		request.Body = http.NoBody
		routes.ServeHTTP(response, request.WithContext(context.WithValue(request.Context(), askedKey{}, came)))
	})
}

// atDoor is a request as one to the door's own address, where it came to the
// name an app's page has for it (FrameName): under an address such a page may
// open by itself, and as nothing else there comes — a POST, or a WebSocket's
// opening, whole or stopped on its way.
func (door *Door) atDoor(request *http.Request) *http.Request {
	socket := request.Method == http.MethodGet && request.Header.Get("Sec-Websocket-Key") != ""
	if !socket && request.Method != http.MethodPost || !strings.HasSuffix(request.URL.Path, "/"+FrameName) ||
		door.Reaches == nil || !door.Reaches("null", request.URL.Path) {
		return request
	}
	here, address := request.WithContext(request.Context()), *request.URL
	address.Path, address.RawPath = Path, ""
	here.URL, here.RequestURI = &address, address.RequestURI()
	return here
}

// Meet answers a request at the door of a tab it doesn't know: one that asks
// only whether the door is there, or one that begins. A tab that was answered
// before and isn't known is gone.
func (door *Door) Meet(response http.ResponseWriter, request *http.Request) {
	came, _ := request.Context().Value(askedKey{}).(asked)
	switch {
	case came.Tab == "":
		allow(response)
		write(response, reply{})
	case !came.Fresh:
		allow(response)
		http.Error(response, "gone", http.StatusGone)
	default:
		if door.Begins != nil && came.At != "" && door.known(came.Tab) == nil {
			door.Begins(came.At)
		}
		whole := door.begin(came)
		if whole == nil {
			allow(response)
			response.Header().Set("Retry-After", "2")
			http.Error(response, "stopping", http.StatusServiceUnavailable)
			return
		}
		door.answer(response, request, whole, came)
	}
}

func (door *Door) answer(response http.ResponseWriter, request *http.Request, whole *tab, came asked) {
	whole.mu.Lock()
	whole.heard(came.Heard)
	whole.mu.Unlock()
	if len(came.words) > 0 {
		opening := arrivalOf(request)
		origin := request.Header.Get("Origin")
		for at, word := range came.words {
			if word.Is == isOpen && door.Reaches != nil && !door.Reaches(origin, word.Path) {
				// Opened to nowhere, it is refused in its turn.
				came.words[at].Path = ""
			}
		}
		whole.take(opening, came.First, came.words)
	}
	answer := reply{}
	if came.Hold {
		answer = whole.hears(request.Context(), came.said)
	} else {
		answer = whole.saysIt(came.said)
	}
	allow(response)
	write(response, answer)
}

func (door *Door) known(key string) *tab {
	if key == "" {
		return nil
	}
	door.mu.Lock()
	defer door.mu.Unlock()
	return door.tabs[key]
}

// begin is the tab a first request begins, or the one its other did.
func (door *Door) begin(came asked) *tab {
	door.mu.Lock()
	defer door.mu.Unlock()
	if whole := door.tabs[came.Tab]; whole != nil {
		return whole
	}
	if door.stopped {
		return nil
	}
	whole := newTab(door, came.Tab, came.Browser)
	door.tabs[came.Tab] = whole
	return whole
}

func (door *Door) forget(whole *tab) {
	door.mu.Lock()
	defer door.mu.Unlock()
	if door.tabs[whole.key] == whole {
		delete(door.tabs, whole.key)
	}
}

// Stop closes every line, which their screens hear of as they would of a
// connection the server's end cut, and begins no other.
func (door *Door) Stop() {
	door.mu.Lock()
	if !door.stopped {
		door.stopped = true
		close(door.stopping)
	}
	all := make([]*tab, 0, len(door.tabs))
	for _, whole := range door.tabs {
		all = append(all, whole)
	}
	door.mu.Unlock()
	for _, whole := range all {
		whole.cut()
	}
}

// Tabs is how many documents' connections come by the door now.
func (door *Door) Tabs() int {
	door.mu.Lock()
	defer door.mu.Unlock()
	return len(door.tabs)
}

// allow lets a page of any origin read an answer: an app's screen has none,
// and the packaged client's page another. It gives nothing by itself — a line
// is opened by what a WebSocket is, and spoken on by the tab's own key.
func allow(response http.ResponseWriter) {
	response.Header().Set("Access-Control-Allow-Origin", "*")
	response.Header().Set("Cache-Control", "no-store")
}

var errTooMuch = errors.New("more than a request says")

// read reads a request's body: its head and its frames' messages.
func read(body io.Reader) (asked, error) {
	whole, err := io.ReadAll(io.LimitReader(body, 4+headBytes+partBytes+1))
	if err != nil {
		return asked{}, err
	}
	if len(whole) > 4+headBytes+partBytes {
		return asked{}, errTooMuch
	}
	if len(whole) < 4 {
		return asked{}, errors.New("no head")
	}
	length := int64(binary.BigEndian.Uint32(whole))
	if length > headBytes || length > int64(len(whole)-4) {
		return asked{}, errors.New("a head cut short")
	}
	came, messages := asked{}, whole[4+length:]
	if err := json.Unmarshal(whole[4:4+length], &came.said); err != nil {
		return asked{}, err
	}
	if came.Tab != "" && !keys.MatchString(came.Tab) || came.Browser != "" && !keys.MatchString(came.Browser) || len(came.Frames) > framesMost {
		return asked{}, errors.New("not a tab's")
	}
	for _, one := range came.Frames {
		if one.Bytes < 0 || one.Bytes > len(messages) {
			return asked{}, errors.New("a message cut short")
		}
		if one.Is != isOpen {
			one.Path, one.Protocols, one.Protocol = "", nil, ""
		}
		// Its own bytes: it may wait long after its request, and would keep all of it.
		came.words = append(came.words, spoken{frame: one, message: bytes.Clone(messages[:one.Bytes])})
		messages = messages[one.Bytes:]
	}
	return came, nil
}

// write writes an answer whole, its length said first: a proxy that keeps
// answers back until they end passes it on at once.
func write(response http.ResponseWriter, answered reply) {
	head := answer{Took: answered.took, First: answered.first, Frames: make([]frame, 0, len(answered.words)), Again: answered.again.Milliseconds()}
	for _, word := range answered.words {
		head.Frames = append(head.Frames, word.frame)
	}
	said, err := json.Marshal(head)
	if err != nil {
		http.Error(response, "unwritten", http.StatusInternalServerError)
		return
	}
	whole := bytes.NewBuffer(make([]byte, 0, 4+len(said)+answered.bytes))
	_ = binary.Write(whole, binary.BigEndian, uint32(len(said)))
	whole.Write(said)
	for _, word := range answered.words {
		whole.Write(word.message)
	}
	response.Header().Set("Content-Type", "application/octet-stream")
	response.Header().Set("Content-Length", strconv.Itoa(whole.Len()))
	_, _ = response.Write(whole.Bytes())
}
