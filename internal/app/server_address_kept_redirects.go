package app

import (
	"hash/maphash"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An earlier address sends on only until it is chosen again, so a browser is
// told not to keep its redirect (sendOn). Until 0.10.2 it wasn't, and Chrome
// keeps a 308 that says nothing about it until its cache lets go of it,
// through restarts: with the server back at that address, a picture or a part
// of a screen asked for there while it forwarded went on to the other address,
// which sent it back, and never came (2026-12-23; Safari keeps none). Where
// such a redirect may be kept and the server answers again, each browser is
// asked once to drop what it keeps for the address: its cache of files, not
// what it stores or its sign-in.

const (
	// keptRedirectsFor is how long an address that forwarded before is one
	// where browsers may keep a redirect, and keptRedirectsHere how long the
	// server's address at the update is, which may have come back before it.
	keptRedirectsFor  = 365 * 24 * time.Hour
	keptRedirectsHere = 30 * 24 * time.Hour
	// keptRedirectsAskedMost is how many browsers are remembered as asked.
	keptRedirectsAskedMost = 20_000
)

// keptRedirects is an address where a browser may keep a redirect elsewhere.
type keptRedirects struct {
	Origin string `json:"origin"`
	Until  int64  `json:"until"`
}

var (
	keptRedirectsSeed    = maphash.MakeSeed()
	keptRedirectsAskedMu sync.Mutex
	keptRedirectsAsked   = map[uint64]struct{}{}
)

// noteKeptRedirects writes down, once, the addresses the forwards made before
// this update may have left redirects at, and lets the ones past their time
// go. It says whether it changed anything.
func (forwarding *addressForwarding) noteKeptRedirects(now time.Time) bool {
	changed := false
	kept := []keptRedirects{}
	for _, at := range forwarding.Kept {
		if at.Until > now.UnixMilli() {
			kept = append(kept, at)
		} else {
			changed = true
		}
	}
	note := func(origin string, lasts time.Duration) {
		for _, at := range kept {
			if sameAddress(at.Origin, origin) {
				return
			}
		}
		kept = append(kept, keptRedirects{Origin: origin, Until: now.Add(lasts).UnixMilli()})
	}
	for index := range forwarding.Forwards {
		if forwarding.Forwards[index].NotKept {
			continue
		}
		forwarding.Forwards[index].NotKept, changed = true, true
		note(forwarding.Forwards[index].From, keptRedirectsFor)
		note(forwarding.Forwards[index].To, keptRedirectsHere)
	}
	forwarding.Kept = kept
	return changed
}

// sendOn answers a request at an earlier address with a redirect to the same
// place at the new one, keeping its method and body, which nothing on the way
// keeps.
func (forward addressForward) sendOn(writer http.ResponseWriter, request *http.Request) {
	allowForwardAcrossOrigins(writer, request)
	writer.Header().Set("Cache-Control", "no-store")
	http.Redirect(writer, request, strings.TrimRight(forward.To, "/")+request.URL.RequestURI(), http.StatusPermanentRedirect)
}

// allowForwardAcrossOrigins lets a page on another origin — the apps'
// window — follow the redirect, which answers before the CORS middleware
// would: a cross-origin redirect without it is refused, and the app never
// learns where its server went (2026-10-20).
func allowForwardAcrossOrigins(writer http.ResponseWriter, request *http.Request) {
	if request.Header.Get("Origin") != "" {
		writer.Header().Set("Access-Control-Allow-Origin", "*")
	}
}

// dropKeptRedirects asks a browser, the first time it is answered at an
// address where it may keep a redirect, to drop its cache of that address: a
// sign-in's once each, those not signed in by where they come from.
func dropKeptRedirects(event *core.RequestEvent) {
	active := forwardingKept.Load()
	if active == nil || len(*active) == 0 || event.Request.Header.Get("Sec-Fetch-Site") == "" {
		return
	}
	now := time.Now().UnixMilli()
	for _, at := range *active {
		if at.Until <= now || !addressAtHost(at.Origin, event.Request.Host) {
			continue
		}
		who := bearerToken(event.Request)
		if who == "" {
			who = event.RealIP() + "\n" + event.Request.UserAgent()
		}
		if firstKeptRedirectsAsk(at.Origin + "\n" + who) {
			event.Response.Header().Set("Clear-Site-Data", `"cache"`)
		}
		return
	}
}

func firstKeptRedirectsAsk(who string) bool {
	key := maphash.String(keptRedirectsSeed, who)
	keptRedirectsAskedMu.Lock()
	defer keptRedirectsAskedMu.Unlock()
	if _, asked := keptRedirectsAsked[key]; asked || len(keptRedirectsAsked) >= keptRedirectsAskedMost {
		return false
	}
	keptRedirectsAsked[key] = struct{}{}
	return true
}
