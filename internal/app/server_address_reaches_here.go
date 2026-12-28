package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether an address of the server's still reaches it. A hosting platform
// that renames a service's address lets the old name go at once (Railway
// answered its own 404 for it), while the server's start settings
// (LEAFEN_PUBLIC_URL) keep the old address until they're changed and the
// service deployed again: links, invitations and QR codes went out at an
// address that reached nothing, with no word to anyone, and the new
// address's notice told everyone they stayed logged in. The server asks the
// address's health and knows its own answer by its data's epoch (health.go):
// another's answer, a platform's page or none means the address no longer
// reaches it. A server whose outward connections are off asks nothing, and
// nothing is said then.

const (
	addressReachCacheFor = time.Minute
	addressReachTimeout  = 6 * time.Second
)

type addressReachAnswer struct {
	reaches bool
	known   bool
	at      time.Time
}

var (
	addressReachMu     sync.Mutex
	addressReachCache  = map[string]addressReachAnswer{}
	addressReachAsking = map[string]bool{}
	addressReachClient = sync.OnceValue(func() *http.Client {
		return &http.Client{Timeout: addressReachTimeout, Transport: http.DefaultTransport.(*http.Transport).Clone()}
	})
)

// addressReachesThisServer says whether origin reaches this server now, and
// whether that is known; asked at most once a minute for an address. With
// wait false it answers at once from the last ask — a page's start reads it
// and never waits on the internet — and asks again behind when that is old.
func addressReachesThisServer(app core.App, origin string, wait bool) (reaches bool, known bool) {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if app == nil || origin == "" || outwardConnectionsOff() {
		return false, false
	}
	addressReachMu.Lock()
	cached, found := addressReachCache[origin]
	fresh := found && time.Since(cached.at) < addressReachCacheFor
	asking := addressReachAsking[origin]
	if !fresh && !wait && !asking {
		addressReachAsking[origin] = true
		go func() {
			// A defect in the ask leaves the address unknown, asked again
			// later (panic_guard.go).
			var answer addressReachAnswer
			runGuarded(app, "address reach", func() { answer = askAddressHealth(app, origin) })
			addressReachMu.Lock()
			addressReachCache[origin], addressReachAsking[origin] = answer, false
			addressReachMu.Unlock()
			// The start settings' address reaching nothing: the administrators are told, once for it.
			if answer.known && !answer.reaches && origin == strings.TrimRight(standingStartAddress(), "/") {
				runGuarded(app, "address reach notice", func() {
					notifyAdministratorsOfAddress(app, startAddressUnreachedActivityPrefix, origin, setupHostingPlatform(), "/server/tunnel", false)
				})
			}
		}()
	}
	addressReachMu.Unlock()
	if fresh || !wait {
		return cached.reaches, cached.known
	}
	answer := askAddressHealth(app, origin)
	addressReachMu.Lock()
	addressReachCache[origin] = answer
	addressReachMu.Unlock()
	return answer.reaches, answer.known
}

// askAddressHealth asks origin's health and compares its data's epoch with
// this server's.
func askAddressHealth(app core.App, origin string) addressReachAnswer {
	ctx, cancel := context.WithTimeout(context.Background(), addressReachTimeout)
	defer cancel()
	reaches, known := addressAnswersAs(ctx, origin, currentDataEpoch(app))
	return addressReachAnswer{at: time.Now(), reaches: reaches, known: known}
}

// addressAnswersAs asks origin's health: whether the server answering there
// is the one whose data's epoch is epoch, and whether anything answered.
func addressAnswersAs(ctx context.Context, origin, epoch string) (reaches bool, known bool) {
	return addressAnswersBy(ctx, addressReachClient(), origin, epoch)
}

func addressAnswersBy(ctx context.Context, client *http.Client, origin, epoch string) (reaches bool, known bool) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(origin, "/")+"/api/leafen/v1/health", nil)
	if err != nil {
		return false, true
	}
	response, err := client.Do(request)
	if err != nil {
		// No answer at all: the name is gone, or this server can't reach
		// out to its own address from inside — not known either way.
		return false, false
	}
	defer response.Body.Close()
	said := struct {
		DataEpoch string `json:"dataEpoch"`
	}{}
	body, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if json.Unmarshal(body, &said) != nil || said.DataEpoch == "" {
		return false, true
	}
	return said.DataEpoch == epoch, true
}

// startAddressUnreached is the start settings' address while it is the
// server's address and no longer reaches it ("" otherwise): links made with
// it lead nowhere until it's changed where the server is started.
func startAddressUnreached(app core.App) string {
	configured := standingStartAddress()
	if configured == "" {
		return ""
	}
	if reaches, known := addressReachesThisServer(app, configured, false); known && !reaches {
		return configured
	}
	return ""
}
