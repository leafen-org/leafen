package app

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync/atomic"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/outbound"
)

// Who a request comes from — the address every limit counts it by
// (request_limits.go, the setup code's tries, sign-in requests), and what
// sessions, sign-in notices and the request log write down — is decided in
// one place, early for every request (leafenTunnelClientAddress,
// server_tunnel.go), and PocketBase's RealIP() gives it after.
//
// A request whose connection comes from this computer or its network —
// loopback, a private network, link-local, a tailnet (network_reach.go) —
// may have come through a reverse proxy there (a NAS's, Caddy, Nginx, a
// cloudflared or Docker beside the server): such a proxy adds the address it
// was reached from on the right of X-Forwarded-For, so the person is the
// nearest address there that is not such a proxy again, reading from the
// right. Anything a person wrote themselves stands left of it and is never
// reached. Without X-Forwarded-For, Forwarded's for= reads the same way, and
// then X-Real-Ip alone. On a hosting platform the server knows it runs on
// (Railway), the person is instead the one header the platform's edge
// writes (platformClientHeaders). A request through Leafen's own tunnels
// comes with the address they hand on (server_tunnel_door.go), and one whose
// connection is from anywhere else is that address, whatever its headers
// say. Behind a proxy elsewhere — one on a public address — every request counts as the
// proxy's until an administrator names it in LEAFEN_TRUSTED_PROXIES
// (addresses or ranges, separated by commas): before, everyone behind such a
// proxy shared its one count, and a person could lock the rest out of
// signing in.
//
// The headers must agree: an X-Real-Ip or a Forwarded beside the chain read
// has to name the person found or a proxy right of them. One that doesn't
// was written by someone a proxy let through, so the request counts as the
// proxy's: whoever writes it shares a count with whoever else does, never
// with a person they name.
//
// The first setup's same-network rule reads the same headers more strictly
// (requestFromNetwork, setup_same_network.go): there, every address named
// must be the network's, and where none is, or one no visitor has, the
// address it was opened at.

const trustedProxiesEnv = "LEAFEN_TRUSTED_PROXIES"

// clientAddressHeader carries the decided address to RealIP(), as
// PocketBase's trusted proxy header. Each process names it afresh: a copy of
// the settings kept elsewhere — a backup, a build of before reading this data
// folder — then trusts no header anyone could send.
var clientAddressHeader = func() string {
	suffix, err := randomHex(12)
	if err != nil {
		panic("leafen: no randomness for the client address")
	}
	return outbound.InnerHeaders + "Client-" + suffix
}()

// tunnelDoorPassedKey marks a request whose address came through Leafen's
// own tunnels (handTunnelAddress): it is final.
type tunnelDoorPassedKey struct{}

func markTunnelDoorPassed(e *core.RequestEvent) {
	e.Request = e.Request.WithContext(context.WithValue(e.Request.Context(), tunnelDoorPassedKey{}, true))
}

// passedTunnelDoor says whether a request came from outside through Leafen's
// own tunnels, whatever name it asks the server by.
func passedTunnelDoor(request *http.Request) bool {
	passed, _ := request.Context().Value(tunnelDoorPassedKey{}).(bool)
	return passed
}

// registerClientAddress makes RealIP() give the address settled for each
// request; the hook that settles it is the tunnels' (server_tunnel.go).
func registerClientAddress(event *core.ServeEvent) {
	event.App.Settings().TrustedProxy.Headers = []string{clientAddressHeader}
	event.App.Settings().TrustedProxy.UseLeftmostIP = false
	if _, unread := trustedProxyRanges(); len(unread) > 0 {
		event.App.Logger().Warn("Some of "+trustedProxiesEnv+" isn't an address or a range; it is left out.", "unread", strings.Join(unread, ", "))
	}
}

// settleClientAddress decides who a request comes from and hands it on to
// RealIP().
func settleClientAddress(e *core.RequestEvent) {
	if client, _ := clientAddressOf(e.Request); client.IsValid() {
		e.Request.Header.Set(clientAddressHeader, client.String())
	} else {
		e.Request.Header.Del(clientAddressHeader)
	}
}

// clientAddressOf is who a request comes from, by its connection and what the
// proxies in front wrote; agreed is false where what they wrote disagrees and
// the request counts as the proxy's (clientAddressBehind).
func clientAddressOf(request *http.Request) (client netip.Addr, agreed bool) {
	peer := forwardedAddress(request.RemoteAddr)
	if passed, _ := request.Context().Value(tunnelDoorPassedKey{}).(bool); passed {
		return peer, true
	}
	return clientAddressBehind(peer, request.Header)
}

// ClientAddress is requestClientAddress for a service that holds the
// request: "" for one the server made itself, which has no connection.
func ClientAddress(request *http.Request) string { return requestClientAddress(request) }

// requestClientAddress is who a request comes from, for code that holds the
// request rather than its event: RealIP()'s answer, written as it writes it.
func requestClientAddress(request *http.Request) string {
	if settled := forwardedAddress(request.Header.Get(clientAddressHeader)); settled.IsValid() {
		return settled.StringExpanded()
	}
	if address := forwardedAddress(request.RemoteAddr); address.IsValid() {
		return address.StringExpanded()
	}
	return request.RemoteAddr
}

// clientAddressBehind is who a request comes from, given the address its
// connection comes from and the headers the proxies in front wrote; where
// those disagree it is the connection's, and agreed is false.
func clientAddressBehind(peer netip.Addr, header http.Header) (client netip.Addr, agreed bool) {
	client, agreed, _ = clientAddressRoute(peer, header)
	return client, agreed
}

// clientAddressRoute is clientAddressBehind's answer with the proxies the
// request was handed on by on its way from that person, nearest the server
// first: the connection's, and each hop read past from the right — none
// where the headers disagree, as the request is the connection's then.
func clientAddressRoute(peer netip.Addr, header http.Header) (client netip.Addr, agreed bool, passed []netip.Addr) {
	if !peer.IsValid() || !trustedProxyAddress(peer) {
		return peer, true, nil
	}
	if person, named := platformClientAddress(peer, header); named {
		return person, true, []netip.Addr{peer}
	}
	chain, beside := forwardedChain(header)
	client, at := peer, len(chain)
	for at > 0 {
		hop := chain[at-1]
		if !hop.IsValid() {
			break
		}
		passed = append(passed, client)
		client, at = hop, at-1
		if !trustedProxyAddress(hop) {
			break
		}
	}
	for _, named := range beside {
		if !named.IsValid() || !slices.Contains(chain[at:], named) {
			return peer, false, nil
		}
	}
	return client, true, passed
}

// platformClientHeaders is, for each hosting platform the server knows it
// runs on (setupHostingPlatform), the one header its edge writes the
// person's address in over whatever the caller sent. Railway documents
// X-Real-IP as the connecting address; its X-Forwarded-For may carry
// another hop of Railway's own network after the person, or Cloudflare's
// addresses in place of them when a domain is proxied there, so the chain
// read from the right found a hop of the platform's, the headers then
// disagreed, and everyone behind the platform shared the count of its inner
// proxy (100.64.0.0/10) — one person's wrong passwords locked the rest out
// of signing in.
var platformClientHeaders = map[string]string{setupPlatformRailway: "X-Real-Ip"}

// platformClientAddress is the person a known hosting platform's edge names,
// for a request that came through it: from a proxy on this computer or its
// network, where the platform's own proxies connect from and nobody on the
// internet does. A header written more than once, or not as one address,
// isn't the edge's alone, and the request is read as any other.
func platformClientAddress(peer netip.Addr, header http.Header) (netip.Addr, bool) {
	name := platformClientHeaders[setupHostingPlatform()]
	if name == "" || placeOfAddress(peer) == placeAnywhere {
		return netip.Addr{}, false
	}
	values := header.Values(name)
	if len(values) != 1 || strings.Contains(values[0], ",") {
		return netip.Addr{}, false
	}
	person := forwardedAddress(values[0])
	return person, person.IsValid()
}

// forwardedChain is the addresses the proxies in front named, left to
// right, from the one header read — X-Forwarded-For, else Forwarded, else
// X-Real-Ip — and the last address of each other one present, which must
// agree with it.
func forwardedChain(header http.Header) (chain, beside []netip.Addr) {
	forwardedFor := []netip.Addr{}
	for _, value := range header.Values("X-Forwarded-For") {
		for _, written := range strings.Split(value, ",") {
			if written = strings.TrimSpace(written); written != "" {
				forwardedFor = append(forwardedFor, forwardedAddress(written))
			}
		}
	}
	forwarded := []netip.Addr{}
	for _, written := range forwardedForElements(header) {
		forwarded = append(forwarded, forwardedAddress(written))
	}
	realIP, hasRealIP := netip.Addr{}, false
	if values := header.Values("X-Real-Ip"); len(values) > 0 {
		realIP, hasRealIP = forwardedAddress(values[len(values)-1]), true
	}
	switch {
	case len(forwardedFor) > 0:
		chain = forwardedFor
		if len(forwarded) > 0 {
			beside = append(beside, forwarded[len(forwarded)-1])
		}
	case len(forwarded) > 0:
		chain = forwarded
	case hasRealIP:
		return []netip.Addr{realIP}, nil
	}
	if hasRealIP {
		beside = append(beside, realIP)
	}
	return chain, beside
}

// forwardedOriginalAddresses lists every address the proxies in front named
// as a request's origin, as written, in every header that names one.
func forwardedOriginalAddresses(header http.Header) []string {
	addresses := forwardedForElements(header)
	for _, name := range []string{"X-Forwarded-For", "X-Real-Ip"} {
		for _, value := range header.Values(name) {
			for _, address := range strings.Split(value, ",") {
				if address = strings.TrimSpace(address); address != "" {
					addresses = append(addresses, address)
				}
			}
		}
	}
	return addresses
}

// forwardedForElements are Forwarded's for= addresses, as written.
func forwardedForElements(header http.Header) []string { return forwardedElements(header, "for") }

// forwardedElements are the values of one of Forwarded's parameters, as written.
func forwardedElements(header http.Header, parameter string) []string {
	values := []string{}
	for _, value := range header.Values("Forwarded") {
		for _, element := range strings.Split(value, ",") {
			for _, pair := range strings.Split(element, ";") {
				name, given, found := strings.Cut(strings.TrimSpace(pair), "=")
				if found && strings.EqualFold(strings.TrimSpace(name), parameter) {
					values = append(values, strings.Trim(strings.TrimSpace(given), `"`))
				}
			}
		}
	}
	return values
}

// parseForwardedAddress reads an address as a connection or a proxy writes
// it: bare, in brackets, or with its port. An obfuscated or "unknown" one
// reads as nil.
func parseForwardedAddress(written string) net.IP {
	written = strings.TrimSpace(written)
	if host, _, err := net.SplitHostPort(written); err == nil {
		written = host
	}
	written = strings.Trim(written, "[]")
	if zone := strings.IndexByte(written, '%'); zone >= 0 {
		written = written[:zone]
	}
	return net.ParseIP(written)
}

// forwardedAddress is parseForwardedAddress's address as one value to
// compare and count by; an unreadable one is the zero address.
func forwardedAddress(written string) netip.Addr {
	address, ok := netip.AddrFromSlice(parseForwardedAddress(written))
	if !ok {
		return netip.Addr{}
	}
	return address.Unmap()
}

// trustedProxyAddress says whether a request may have been handed on by a
// proxy at this address: one on this computer or its network, or one an
// administrator named.
func trustedProxyAddress(address netip.Addr) bool {
	if placeOfAddress(address) != placeAnywhere {
		return true
	}
	ranges, _ := trustedProxyRanges()
	for _, prefix := range ranges {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

type trustedProxyList struct {
	written string
	ranges  []netip.Prefix
	unread  []string
}

var trustedProxiesRead atomic.Pointer[trustedProxyList]

// trustedProxyRanges reads LEAFEN_TRUSTED_PROXIES, and what of it isn't an
// address or a range.
func trustedProxyRanges() ([]netip.Prefix, []string) {
	written := os.Getenv(trustedProxiesEnv)
	if read := trustedProxiesRead.Load(); read != nil && read.written == written {
		return read.ranges, read.unread
	}
	list := &trustedProxyList{written: written}
	for _, entry := range strings.FieldsFunc(written, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' }) {
		if prefix, err := netip.ParsePrefix(entry); err == nil {
			list.ranges = append(list.ranges, prefix.Masked())
		} else if address := forwardedAddress(entry); address.IsValid() {
			list.ranges = append(list.ranges, netip.PrefixFrom(address, address.BitLen()))
		} else {
			list.unread = append(list.unread, entry)
		}
	}
	trustedProxiesRead.Store(list)
	return list.ranges, list.unread
}
