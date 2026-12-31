package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/appframe"
)

// An app's screen that reaches outside by itself — at network.direct's
// addresses, or by its peer connections — goes by the policy its page came
// with, which nothing changes in an open page. So the page around it follows
// here what of that stays open: it is told at once as an administrator shuts
// any of it, stops the app or takes it from the person, and has the screen
// ended there (platform-web/src/ways.ts, appframe.Narrow). The other ways out
// go through the server, which asks at each.
//
// It is a WebSocket, which a tab out of sight hears by too, whose timers rest:
// so the server says it again at the moments that page has something to do
// about a change (waysSoon). Asked without one it answers how that stands once, for a page whose socket
// isn't open. The screen's ticket opens it, as it opens the screen's files, to
// someone with no account as well.

// waysRoute is where the page around an app's screen follows its ways out.
const waysRoute = "GET " + Prefix + "{slug}/_/ways/{ticket}"

const (
	// waysAgain is how often how they stand is looked at with nothing said to
	// have changed: who belongs to a group an app is given to, say.
	waysAgain = 30 * time.Second
	// waysSoon is how soon a change is said again, waysTimes how often: the page gives the screen that long to end
	// what it has open there, and as long again to keep what it holds before it is opened anew.
	waysSoon, waysTimes = 3 * time.Second, 3
	// waysSure is how long after a change was seen it is looked at again before it is said.
	waysSure = 500 * time.Millisecond
	// waysGone is how long a page that answers nothing is taken as there.
	waysGone = 75 * time.Second
	// waysMost bounds the pages the server holds, waysFrom those from one caller; any past them ask now and then.
	waysMost, waysFrom = 4000, 500
)

// screenWays is what a screen reaches outside by itself.
type screenWays struct {
	// Rules are what the policy of its page says of the kinds of address it could be opened for, the server's own among them.
	Rules string `json:"rules"`
	// Direct are the outside addresses in them, each behind the kind it is open for: "connect https://api.example.com/".
	Direct []string `json:"direct"`
	WebRTC bool     `json:"webrtc"`
	// At is where the page around the screen follows them.
	At string `json:"at"`
}

// asksWays says a version asks for a way its screen would go out by itself.
func (manifest Manifest) asksWays() bool {
	return len(partOf(manifest.Network).Direct) > 0 || manifest.keepsWebRTC()
}

// directNow are the addresses a screen reaches itself now; out says whether what it carries leaves the server (carriesOut).
func (service *Service) directNow(ctx context.Context, app *installed, out bool) []directEntry {
	if !out || app.manifest.Network == nil || service.throughServer(ctx) {
		return nil
	}
	held, err := service.heldAddresses(ctx, app.manifest.ID)
	if err != nil {
		return nil
	}
	// A page can't be kept from one address of a place alone: with one below it shut it has none of it.
	return slices.DeleteFunc(slices.Clone(app.manifest.Network.Direct), func(entry directEntry) bool { return besideShut(held, entry.URL) })
}

// webrtcNow says a screen keeps its peer connections now.
func (service *Service) webrtcNow(ctx context.Context, app *installed, out bool) bool {
	return out && app.manifest.keepsWebRTC() && !service.outsideClosed(ctx)
}

// waysAtFirst is what an app's screen reaches as a person opens it, nil for one that never goes out by itself.
func (service *Service) waysAtFirst(request *http.Request, app *installed, person string) *screenWays {
	if !app.whole.asksWays() {
		return nil
	}
	slug := app.manifest.Slug
	return service.waysNow(request, slug, service.ticket(slug, person), person)
}

// waysNow is what the screen a person opened by a ticket reaches now: nothing
// where the app is no more, is stopped or isn't given to them. The ticket may
// be past its day, as a screen may stay open.
func (service *Service) waysNow(request *http.Request, slug, ticket, person string) *screenWays {
	ctx := request.Context()
	direct, webrtc := []directEntry(nil), false
	if app, held := service.app(slug); held && app.runs() && service.mayOpenFiles(ctx, app, person) {
		out := service.carriesOut(ctx, app, person) == nil
		direct, webrtc = service.directNow(ctx, app, out), service.webrtcNow(ctx, app, out)
	}
	ways := &screenWays{Direct: []string{}, WebRTC: webrtc, At: Prefix + slug + "/_/ways/" + ticket}
	// The server's own addresses stay in them, the rooms' too, for a screen that goes on.
	ways.Rules = appframe.DirectRules(service.rulesFor(request, Manifest{Slug: slug, Realtime: &realtimePart{}}, ticket, direct))
	for _, entry := range direct {
		for _, kind := range entry.Kinds {
			ways.Direct = append(ways.Direct, kind+" "+appframe.CSPSource(entry.URL))
		}
	}
	return ways
}

var waysUpgrader = websocket.Upgrader{ReadBufferSize: 512, WriteBufferSize: 1024, CheckOrigin: func(*http.Request) bool { return true }}

// followWays tells the page around a screen what the screen reaches, and again each time that changes.
func (service *Service) followWays(response http.ResponseWriter, request *http.Request) {
	slug, ticket := request.PathValue("slug"), request.PathValue("ticket")
	person, _, sealed := service.ticketFor(slug, ticket)
	if !sealed {
		http.NotFound(response, request)
		return
	}
	now := func() *screenWays { return service.waysNow(request, slug, ticket, person) }
	if !websocket.IsWebSocketUpgrade(request) {
		response.Header().Set("Cache-Control", "no-store")
		answer(response, now())
		return
	}
	if service.restarts(response) {
		return
	}
	left, admitted := service.waysHeld.Take(service.publicCaller(request), waysFrom, waysMost)
	if !admitted {
		response.Header().Set("Retry-After", "30")
		refuse(response, http.StatusTooManyRequests, "busy", "Too many screens of apps are open from here.")
		return
	}
	defer left()
	conn, err := waysUpgrader.Upgrade(response, request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(64)
	heard := func(string) error { return conn.SetReadDeadline(time.Now().Add(waysGone)) }
	conn.SetPongHandler(heard)
	_ = heard("")
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		for {
			if _, _, err := conn.NextReader(); err != nil {
				return
			}
		}
	}()
	service.sayWays(conn, now, gone)
}

// sayWays says on a page's socket how its screen's ways stand, and again as they change, till the page is gone or the server stops.
//
// What is shut to a screen stays shut to it as long as it stands open, and a read that failed says that all is: so a
// change is said once it was seen twice, and none is as the server stops.
func (service *Service) sayWays(conn *websocket.Conn, now func() *screenWays, gone <-chan struct{}) {
	opening, seen, told, soon := service.openings.Now(), "", "", 0
	for {
		// Heard before it is looked at: a change made meanwhile has it looked at again.
		moved := service.waysMoved.next()
		stands, err := json.Marshal(now())
		if err != nil {
			return
		}
		said, wait := string(stands), waysAgain
		switch {
		case opening.Over():
			_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseServiceRestart, ""), time.Now().Add(time.Second))
			return
		case said != told && said != seen:
			moved, wait = nil, waysSure
		default:
			if said != told {
				told, soon = said, waysTimes
			}
			within := time.Now().Add(10 * time.Second)
			_ = conn.SetWriteDeadline(within)
			if conn.WriteMessage(websocket.TextMessage, stands) != nil || conn.WriteControl(websocket.PingMessage, nil, within) != nil {
				return
			}
			if soon > 0 {
				soon--
				wait = waysSoon
			}
		}
		seen = said
		rest := time.NewTimer(wait)
		select {
		case <-gone:
			rest.Stop()
			return
		case <-opening.Stopping():
		case <-moved:
		case <-rest.C:
		}
		rest.Stop()
	}
}

// woken has all who wait on it go on at once.
type woken struct {
	mu   sync.Mutex
	wake chan struct{}
}

// next is closed the next time all are woken.
func (waits *woken) next() <-chan struct{} {
	waits.mu.Lock()
	defer waits.mu.Unlock()
	if waits.wake == nil {
		waits.wake = make(chan struct{})
	}
	return waits.wake
}

func (waits *woken) all() {
	waits.mu.Lock()
	defer waits.mu.Unlock()
	if waits.wake != nil {
		close(waits.wake)
		waits.wake = nil
	}
}
