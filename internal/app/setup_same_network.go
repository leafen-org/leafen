package app

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The first setup asks no code of a person on the server's own network (a
// person who had
// just installed Leafen on a NAS was stopped by a code they couldn't know
// where to find): a request from this computer (loopback), a private network
// (RFC 1918, IPv6 unique local), a link-local address, or Tailscale
// (100.64.0.0/10) makes the first administrator from a name alone. Behind a
// reverse proxy — a NAS's (Synology's adds X-Real-IP and X-Forwarded-For),
// Caddy, Nginx — the connection comes from the proxy, so where that
// connection is the network's own, every original address the proxy passed
// on (Forwarded, X-Forwarded-For, X-Real-Ip) must be the network's too. A
// header is read only behind such a peer: one sent from outside straight to
// the server proves nothing, and one a person outside sends through the
// proxy stands left of the address the proxy adds, which is theirs. Nothing
// to set up for anyone. A request from the outside internet still takes the
// code (setup_code.go), and its screen names where the setup link is. The
// headers are read where every request's address is (client_address.go);
// this rule is the stricter reading of them.
//
// A proxy or a tunnel that names no address — Nginx's bare proxy_pass, a
// tunnel of bytes, a router's forwarded port through a container's mapping —
// makes the whole internet look like the proxy's own computer. So where no
// address is named, the request must say it was opened where the network opens
// the server: at localhost, a private address, a local or a tailnet name
// (openedAtNetworkAddress). One opened at a public name or address takes the
// code, as bots that go by a server's public address do. What a request says
// of itself can be made up, and through such a proxy nothing tells it from the
// truth: the docs say to have the proxy pass the address on, and to set a
// server up before it is opened to the internet. A proxy that passes on an
// address no visitor has — its container network's gateway, a tunnel's
// container, its own computer's loopback — names nobody either, and goes by
// the same rule (container_network_address.go).
//
// A server in a container behind a port mapping sees every visitor — the
// office's and, through a forwarded port, the internet's — come from its
// container network's gateway (container_gateway_address.go), and the
// mapping passes on whatever headers the visitor wrote. Such a visitor
// counts as the network's only in the first twelve hours after the server
// first started, which a NAS's first setup falls in; after them, a server
// still not set up takes the setup link, and its screen says why and where
// the link is (setupAddressUnproven).

// setupContainerGatewaySpan is how long after the server first starts a
// visitor through its container network's gateway sets it up with a name
// alone.
const setupContainerGatewaySpan = 12 * time.Hour

// tunnelClientUnknownKey marks a request that came through Leafen's own
// tunnel door with no person's address (server_tunnel_door.go): it came from
// outside all the same.
type tunnelClientUnknownKey struct{}

// tailnetNameSuffix ends a computer's name on its tailnet (Tailscale). The
// tailnet alone opens one, but through Funnel, which names each visitor.
const tailnetNameSuffix = ".ts.net"

// requestFromNetwork says whether a request comes from this computer or its
// network: every address it came from, through every proxy it passed, is the
// network's — and where no proxy named the visitor, it was opened at an
// address of the network's.
func requestFromNetwork(request *http.Request) bool {
	if !requestAddressesInNetwork(request) {
		return false
	}
	if passed, _ := request.Context().Value(tunnelDoorPassedKey{}).(bool); passed {
		return true
	}
	return visitorNamed(request.Header) || openedAtNetworkAddress(request)
}

// visitorNamed says whether the proxies in front named who a request comes
// from: an address, and none that no visitor has (addressOfNoVisitor). What
// stands beside such a one may be the visitor's own writing, as the proxy
// that added it couldn't tell one visitor from another.
func visitorNamed(header http.Header) bool {
	named := forwardedOriginalAddresses(header)
	return len(named) > 0 && !slices.ContainsFunc(named, func(written string) bool { return addressOfNoVisitor(forwardedAddress(written)) })
}

// openedAtNetworkAddress says whether every host a request names the server
// by — the one it asks, the ones proxies say it was opened at, and the page
// in a browser it comes from — is this computer's or its network's. A request
// in HTTP/1.0, which no browser or agent sends but Nginx does to what it
// stands in front of, with its own name for the server in place of the
// visitor's, goes by the page's alone.
func openedAtNetworkAddress(request *http.Request) bool {
	opened := []string{}
	for _, name := range []string{"Origin", "Referer"} {
		if page, err := url.Parse(request.Header.Get(name)); err == nil && page.Host != "" {
			opened = append(opened, page.Host)
		}
	}
	if !request.ProtoAtLeast(1, 1) && len(opened) == 0 {
		return false
	}
	opened = append(opened, request.Host)
	opened = append(opened, forwardedElements(request.Header, "host")...)
	for _, value := range request.Header.Values("X-Forwarded-Host") {
		opened = append(opened, strings.Split(value, ",")...)
	}
	for _, written := range opened {
		if host, named := hostNamedInNetwork(written); !named && !strings.HasSuffix(host, tailnetNameSuffix) {
			return false
		}
	}
	return true
}

// requestAddressesInNetwork says whether every address a request came from —
// its connection's, and each a proxy named — is this computer's or its
// network's.
func requestAddressesInNetwork(request *http.Request) bool {
	if unknown, _ := request.Context().Value(tunnelClientUnknownKey{}).(bool); unknown {
		return false
	}
	if !addressInNetwork(parseForwardedAddress(request.RemoteAddr)) {
		return false
	}
	for _, original := range forwardedOriginalAddresses(request.Header) {
		if !addressInNetwork(parseForwardedAddress(original)) {
			return false
		}
	}
	return true
}

// setupAddressUnproven says whether a request came through the container
// network's gateway after the span in which such a visitor still sets the
// server up with a name alone: whoever a proxy says they are, the mapping
// proves none of it, so one at the next desk takes the setup link as one from
// the internet does.
func setupAddressUnproven(app core.App, request *http.Request) bool {
	return requestThroughContainerGateway(request) && time.Since(serverFirstStarted(app)) >= setupContainerGatewaySpan
}

// markTunnelClientUnknown keeps on a request that it came through the door
// without a person's address.
func markTunnelClientUnknown(e *core.RequestEvent) {
	e.Request = e.Request.WithContext(context.WithValue(e.Request.Context(), tunnelClientUnknownKey{}, true))
}

// setupHomeAddress is an address in the server's own network the server
// knows opens it, for the outside's setup screen to name: the one written
// (LEAFEN_PUBLIC_URL) when it is in the network, else the network's address
// this request's connection came in on that a person there opens
// (addressToOpenInNetwork) — not in a container, whose addresses are its own
// little network's rather than the home's, nor on a connection that came in
// over TLS, whose certificate names the server, not an address: an address
// would open with a certificate warning. "" when it knows none.
func setupHomeAddress(request *http.Request) string {
	if written := configuredServerAddress(); written != "" {
		if parsed, err := url.Parse(written); err == nil && !hostOutsideNetwork(parsed.Host) && !mcpLoopbackHost(parsed.Host) {
			return written
		}
	}
	if runningInContainer() || request.TLS != nil {
		return ""
	}
	local, ok := request.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok || local == nil {
		return ""
	}
	address, err := netip.ParseAddrPort(local.String())
	if err != nil || !addressToOpenInNetwork(address.Addr()) {
		return ""
	}
	return "http://" + netip.AddrPortFrom(address.Addr().WithZone("").Unmap(), address.Port()).String()
}
