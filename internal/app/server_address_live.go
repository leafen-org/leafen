package app

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/liveline"
	"leafen.org/leafen/internal/netproxy"
)

// How live connections go at the server's address. Many a reverse proxy
// stops WebSockets until it is told to pass them on; the screens then go by
// plain requests (internal/liveline) and tell no one, as nothing is wrong for
// whoever works in them. The administrator is told, where the address is:
// that it works, what makes it faster, and where that is turned on.
//
// The server looks by itself, as it looks at the address's certificate. From
// some networks a server can't reach its own address (server_public_address_check.go):
// then it goes by what comes to it there — a WebSocket, or a screen that
// begins by plain requests, which one does only once it found WebSockets
// stopped — and the settings' screen looks too (web/src/lib/addressLive.ts).
// What comes is anyone's word: it never says more than which line of advice
// an administrator reads, a WebSocket that opens there ends it, and the
// server's own look, where it has one, decides over it.

const (
	liveByWebSockets = "websockets"
	// WebSockets are stopped, and plain requests carry what they would.
	liveByRequests = "requests"
	// Neither gets through, while the server's other requests do.
	liveByNone = "none"

	addressLiveLookLimit = 20 * time.Second
	addressLiveDialLimit = 8 * time.Second
	// The settings' screen, reading again, has the server look again this
	// long after its last look, until WebSockets open there.
	addressLiveLookAgain = 10 * time.Second
	// Known to open there and told otherwise by a screen, it looks no oftener.
	addressLiveLookOpened = time.Minute
	// Where a WebSocket opened within this at the address, one stopped was
	// stopped by its own person's network.
	addressLiveOpenedLately = 15 * time.Minute
)

// serverLiveConnections is how live connections go at the server's address;
// with no Way it isn't known yet.
type serverLiveConnections struct {
	Address string `json:"address"`
	Way     string `json:"way,omitempty"`
	// Screens there said it; the server can't reach the address from here.
	ByScreens bool `json:"byScreens,omitzero"`
}

// addressLive is what the server knows of it for the address it is at now.
type addressLive struct {
	mu      sync.Mutex
	address string
	way     string
	// When a WebSocket came there last, and the last look: its end, and what
	// it found, "" where it couldn't tell.
	openedAt, lookedAt time.Time
	found              string
	// The look under way, closed as it ends.
	looking chan struct{}
	// A screen said WebSockets are stopped, and it is being looked at.
	told bool
}

// sameOrigin is an address as this file compares them.
func sameOrigin(address string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(address), "/"))
}

// addressWithLive is the address a proxy of the administrator's may stand
// before: their own, or their tunnel's; with none chosen the start
// settings', else the outside one the server was opened at last.
func addressWithLive(settings serverTunnelSettings, reached []serverReachedFrom) string {
	switch settings.Mode {
	case serverTunnelOwnAddress, serverTunnelToken:
		return settings.Address
	case serverTunnelOff, "":
		if configured := configuredServerAddress(); configured != "" {
			return configured
		}
		if len(reached) > 0 {
			return reached[0].Origin
		}
	}
	return ""
}

// of turns to the address, forgetting another's, and says what is known of it.
func (live *addressLive) of(address string) *serverLiveConnections {
	live.mu.Lock()
	defer live.mu.Unlock()
	if at := sameOrigin(address); live.address != at {
		live.address, live.way, live.found, live.openedAt, live.lookedAt = at, "", "", time.Time{}, time.Time{}
	}
	if address == "" {
		return nil
	}
	return &serverLiveConnections{Address: address, Way: live.way, ByScreens: live.way != "" && live.found == ""}
}

// is says whether the address is the one the server is at, under the lock.
func (live *addressLive) is(address string) bool {
	return live.address != "" && live.address == sameOrigin(address)
}

// setLiveLocked takes a way, and has the administrators' open settings follow it.
func (tunnel *serverTunnel) setLiveLocked(way string) {
	if tunnel.live.way != way {
		tunnel.live.way = way
		noteServerSettingsChangedSoon(tunnel.app)
	}
}

// lookAtLiveConnections looks from here, or waits for a look under way, or
// goes by one just ended, and answers what it found: "" where it couldn't tell.
func (tunnel *serverTunnel) lookAtLiveConnections(ctx context.Context, address string) string {
	if tunnel.app == nil || outwardConnectionsOff() {
		return ""
	}
	live := &tunnel.live
	live.mu.Lock()
	if !live.is(address) || live.looking == nil && time.Since(live.lookedAt) < addressLiveLookAgain {
		defer live.mu.Unlock()
		return live.found
	}
	looking := live.looking
	if looking == nil {
		looking = make(chan struct{})
		live.looking = looking
		go func() {
			found, began := "", time.Now()
			runGuarded(tunnel.app, "live connections check", func() {
				within, cancel := context.WithTimeout(serverBackgroundOf(tunnel.app).ctx, addressLiveLookLimit)
				defer cancel()
				found = liveConnectionsAt(within, address, currentDataEpoch(tunnel.app))
			})
			live.mu.Lock()
			defer live.mu.Unlock()
			live.looking = nil
			close(looking)
			if !live.is(address) {
				return
			}
			live.found, live.lookedAt = found, time.Now()
			// A WebSocket that came meanwhile says more.
			if found != "" && !live.openedAt.After(began) {
				tunnel.setLiveLocked(found)
			}
		}()
	}
	live.mu.Unlock()
	select {
	case <-looking:
	case <-ctx.Done():
		return ""
	}
	live.mu.Lock()
	defer live.mu.Unlock()
	return live.found
}

// liveToLookAt says whether the server looks as its state is read: not where
// WebSockets are known to open, nor before the address's own check has found
// this server there.
func (status serverTunnelStatus) liveToLookAt() bool {
	if status.LiveConnections == nil || status.LiveConnections.Way == liveByWebSockets {
		return false
	}
	given := status.Mode == serverTunnelOwnAddress || status.Mode == serverTunnelToken
	return !given || status.AddressCheck != nil && status.AddressCheck.answers()
}

// lookAtLiveSoon has the server look behind an administrator's read.
func (tunnel *serverTunnel) lookAtLiveSoon(known *serverLiveConnections) {
	if tunnel.app != nil {
		go tunnel.lookAtLiveConnections(serverBackgroundOf(tunnel.app).ctx, known.Address)
	}
}

// noteLiveOpened hears a WebSocket come to the server at an address.
func (tunnel *serverTunnel) noteLiveOpened(address string) {
	tunnel.live.mu.Lock()
	defer tunnel.live.mu.Unlock()
	if tunnel.live.is(address) {
		tunnel.live.openedAt = time.Now()
		tunnel.setLiveLocked(liveByWebSockets)
	}
}

// noteLiveStopped hears that a screen found WebSockets stopped at an address
// and goes by way: the server looks, and where it can't tell takes it at its
// word — but for one said soon after a WebSocket opened there, which its own
// person's network stopped.
func (tunnel *serverTunnel) noteLiveStopped(address, way string) {
	live := &tunnel.live
	live.mu.Lock()
	defer live.mu.Unlock()
	if tunnel.app == nil || !live.is(address) || live.way == way || live.told {
		return
	}
	live.told = true
	wait := time.Duration(0)
	if live.way == liveByWebSockets {
		wait = addressLiveLookOpened - time.Since(live.lookedAt)
	}
	go runGuarded(tunnel.app, "live connections stopped", func() {
		defer func() {
			live.mu.Lock()
			live.told = false
			live.mu.Unlock()
		}()
		ctx := serverBackgroundOf(tunnel.app).ctx
		if !waitUnlessStopped(ctx, wait) || tunnel.lookAtLiveConnections(ctx, address) != "" {
			return
		}
		live.mu.Lock()
		defer live.mu.Unlock()
		if live.is(address) && time.Since(live.openedAt) > addressLiveOpenedLately {
			tunnel.setLiveLocked(way)
		}
	})
}

// newAddressLiveClient asks the server's address as whoever it is given to
// would: nothing it says is a secret, so a certificate only its people's
// devices trust is no reason not to look.
func newAddressLiveClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = outwardDial((&net.Dialer{Timeout: addressLiveDialLimit}).DialContext)
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	return &http.Client{Timeout: addressLiveDialLimit, Transport: transport}
}

var addressLiveClient = sync.OnceValue(newAddressLiveClient)

// liveConnectionsAt looks how live connections go at an address, as a screen
// there finds it (shared-web/src/liveWay.ts): "" unless this server answered
// there before and after.
func liveConnectionsAt(ctx context.Context, address, epoch string) string {
	parsed, err := url.Parse(strings.TrimRight(address, "/"))
	if err != nil || parsed.Host == "" {
		return ""
	}
	answers := func() bool {
		reaches, known := addressAnswersBy(ctx, addressLiveClient(), address, epoch)
		return reaches && known
	}
	if !answers() {
		return ""
	}
	target := *parsed
	target.Scheme, target.Path = strings.Replace(parsed.Scheme, "http", "ws", 1), liveline.Path
	dialer := websocket.Dialer{HandshakeTimeout: addressLiveDialLimit, Proxy: netproxy.ForRequest,
		NetDialContext:  outwardDial((&net.Dialer{Timeout: addressLiveDialLimit}).DialContext),
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	conn, _, err := dialer.DialContext(ctx, target.String(), nil)
	if err == nil {
		_ = conn.Close()
		return liveByWebSockets
	}
	way := liveByNone
	if liveline.Answers(ctx, addressLiveClient(), parsed.String()) {
		way = liveByRequests
	}
	if !answers() {
		return ""
	}
	return way
}

// liveConnectionsNote is what an agent, or whoever set the address from the
// command line, is told of it: "" where WebSockets open, or it isn't known.
func liveConnectionsNote(known *serverLiveConnections) string {
	if known == nil {
		return ""
	}
	turnOn := "WebSockets on for this address in that proxy (Nginx Proxy Manager: edit its Proxy Host and turn on \"Websockets Support\" under Details)."
	switch known.Way {
	case liveByRequests:
		return "A proxy in front of " + known.Address + " stops WebSockets, so live editing and messages go by plain requests there. " +
			"Everything works; to make it faster, turn " + turnOn
	case liveByNone:
		return "A proxy in front of " + known.Address + " stops live connections, WebSockets and the plain requests in their place alike: " +
			"there, what others change doesn't show at once and what is typed in a page waits on its device. Turn " + turnOn
	}
	return ""
}
