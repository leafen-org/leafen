package app

import (
	"net/http"
	"net/netip"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/servedfiles"
)

// The narrow counts of their own — an agent's sign-in asked for, a program's
// connection asked for, an account made with an invitation, a guest link
// opened, an endpoint open to anyone (requestPublicCaller) — count a request
// as the server's limits count any (requestLimitHolders): by where it comes
// from, and behind a hidden place by its browser there, all of the place's
// together at requestLimitHiddenShare times as many. The counts of tries at
// a code — wrong tokens, device codes and numbers — stay by the bare address
// (requestLimitAddress): a browser made up for each try must buy no more.

// requestLimitShare is the address all of one place's requests are counted
// together under, at requestLimitHiddenShare times a limit, or "" for a
// request counted by its own address alone: behind a hidden address
// (requestAddressHidden), that address; past a hop that passes on whatever
// headers anyone wrote, where a proxy named someone (requestPassedBlindHop),
// that hop — the address named there may be made up anew for each try, and
// is counted with the place's others.
func requestLimitShare(request *http.Request) string {
	if requestAddressHidden(request) {
		return requestLimitAddress(requestClientAddress(request))
	}
	if hop, passed := requestPassedBlindHop(request); passed {
		return requestLimitAddress(hop.String())
	}
	return ""
}

// requestPassedBlindHop is the place a request was handed on through, on its
// way from the person a proxy named, where whatever headers anyone wrote come
// through as written: a container network's gateway — its connection's, or
// one a proxy that trusts its whole private network wrote —, as a port
// mapping passes headers on; or a computer's loopback, as a tunnel of bytes
// there does (an SSH or TCP tunnel to the server's port). A proxy on the
// same computer names its visitors truly, but nothing in a request tells it
// from such a tunnel, so the people it names count with the place's others
// too. None for a request through Leafen's own tunnels, whose address is
// final, nor for one whose headers disagree, which counts as its proxy's
// already.
func requestPassedBlindHop(request *http.Request) (netip.Addr, bool) {
	if passed, _ := request.Context().Value(tunnelDoorPassedKey{}).(bool); passed {
		return netip.Addr{}, false
	}
	peer := forwardedAddress(request.RemoteAddr)
	_, agreed, route := clientAddressRoute(peer, request.Header)
	if !agreed {
		return netip.Addr{}, false
	}
	for at, hop := range route {
		// The connection's gateway is read as requestThroughContainerGateway
		// reads it; one a proxy wrote, as any gateway Docker has
		// (addressOfNoVisitor). A loopback is one wherever it stands.
		if hop.IsLoopback() || containerGatewayAddress(hop) || at > 0 && hidingGateway(hop) {
			return hop, true
		}
	}
	return netip.Addr{}, false
}

// requestHolders is whom one request counts against: its own count, and the
// place's shared one where it has one.
type requestHolders struct {
	own, shared string
}

// requestAddressHolders is whom a request counts against by where it comes
// from, whoever is signed in: its address, or behind a hidden address its
// browser there (requestLimitClient), and its place's shared count
// (requestLimitShare).
func requestAddressHolders(event *core.RequestEvent) requestHolders {
	return requestAddressHoldersOf(event.Request)
}

// requestAddressHoldersOf is requestAddressHolders for code that holds the
// request rather than its event.
func requestAddressHoldersOf(request *http.Request) requestHolders {
	holders := requestHolders{own: requestLimitClientOf(request)}
	if share := requestLimitShare(request); share != "" {
		holders.shared = "address:" + share
	}
	return holders
}

// requestPublicCaller is whom a request to an endpoint open to anyone counts
// as — a page plugin's public endpoint, an app's on the app platform, and
// whatever a service opens to anyone, which hears it as
// account.Checks.PublicCaller, so that each counts its callers one way: by
// their holders (requestAddressHoldersOf), the place's at
// requestLimitHiddenShare times the endpoint's limit.
func requestPublicCaller(request *http.Request) account.Caller {
	holders := requestAddressHoldersOf(request)
	return account.Caller{Own: holders.own, Place: holders.shared, PlaceTimes: requestLimitHiddenShare, Hidden: requestAddressHidden(request)}
}

// countedFileReader is a request with no sign-in whose files, on their way to
// whoever asked, are counted as theirs (servedfiles.Hold), by whom any request
// open to anyone counts as.
func countedFileReader(request *http.Request) *http.Request {
	return request.WithContext(servedfiles.Counted(request.Context(), func() map[string]int { return requestPublicCaller(request).Counts() }))
}

// countFileReader is countedFileReader for a request to the documents' own
// files, where it came with no sign-in.
func countFileReader(event *core.RequestEvent) {
	if event.Auth == nil {
		event.Request = countedFileReader(event.Request)
	}
}

// requestHolderLimiter counts one kind of request by its holders: limit in
// each span for each, and requestLimitHiddenShare times that for a place's
// shared count.
type requestHolderLimiter struct {
	own, shared *requestWindowLimiter
}

func newRequestHolderLimiter(limit int, span time.Duration) *requestHolderLimiter {
	return &requestHolderLimiter{
		own:    newRequestWindowLimiter(limit, span),
		shared: newRequestWindowLimiter(limit*requestLimitHiddenShare, span),
	}
}

// admit counts a request for its holders at now, or says how long until it
// may come: both counts take it, or neither.
func (limiter *requestHolderLimiter) admit(holders requestHolders, now time.Time) (bool, time.Duration) {
	admitted, wait := limiter.own.admit(holders.own, now)
	if !admitted || holders.shared == "" {
		return admitted, wait
	}
	if admitted, wait = limiter.shared.admit(holders.shared, now); !admitted {
		limiter.own.refund(holders.own)
	}
	return admitted, wait
}

// refund gives back a request counted for holders that was refused elsewhere.
func (limiter *requestHolderLimiter) refund(holders requestHolders) {
	limiter.own.refund(holders.own)
	if holders.shared != "" {
		limiter.shared.refund(holders.shared)
	}
}
