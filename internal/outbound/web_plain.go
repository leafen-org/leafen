package outbound

import (
	"context"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"

	"leafen.org/leafen/internal/netproxy"
)

// Reading addresses of http (docs/platform-apps.md "Addresses of http"): an
// app that reads the web (web.go) reads these too where its manifest asks for
// it and the administrator let it. What answers at one is whoever is there: no
// certificate turns the app away from a printer or a router of the server's
// own network that happens to have a public address, as one does by https. So
// they are read at fewer places. IPv4 alone, at port 80, as networks mostly
// give their machines private addresses of it, where they give each a public
// one of IPv6. None of a network this machine is itself on by a public
// address, nor the one this server is seen by from outside, where its router
// answers. And none of the range a proxy app on this computer hands out for
// every name it carries, as only that app knows where such a one leads.

var (
	// measuring is the range for measuring networks, which such proxy apps give their names from (reach.go).
	measuring = netip.MustParsePrefix("198.18.0.0/15")
	// byNAT64 is how a server with IPv6 alone reaches the internet's IPv4: each leads to the one written in it.
	byNAT64 = netip.MustParsePrefix("64:ff9b::/96")
	// ownAddress says whether an address is where this server is seen from outside.
	ownAddress atomic.Pointer[func(address netip.Addr) bool]
	// links are the addresses of this machine on the networks it is on.
	links = net.InterfaceAddrs
)

const plainPort = "80"

// noPlainWay is what an app is told where the proxy joins nothing at http's
// port, as many a company's joins https's alone.
const noPlainWay = "this server goes out by a proxy, which lets nothing through to addresses of http"

// SetOwnAddress gives the check of whether an address is where this server is
// seen from outside, as far as it was measured: read by http, what answers
// there is its own network's router.
func SetOwnAddress(is func(address netip.Addr) bool) { ownAddress.Store(&is) }

// ofHTTP says an address is one of http.
func ofHTTP(target *url.URL) bool { return strings.EqualFold(target.Scheme, "http") }

// readByHTTP are those of a host's addresses that are read by http too.
func readByHTTP(addresses []netip.Addr) []netip.Addr {
	return slices.DeleteFunc(slices.Clone(addresses), func(address netip.Addr) bool {
		leads := judged(address)
		if !address.Unmap().Is4() && !byNAT64.Contains(address) || measuring.Contains(leads) {
			return true
		}
		own := ownAddress.Load()
		return own != nil && (*own)(leads) || besideThisMachine(leads)
	})
}

// besideThisMachine says an address is of a network one of this machine's
// links is on, or that its links can't be read.
func besideThisMachine(address netip.Addr) bool {
	addresses, err := links()
	return err != nil || slices.ContainsFunc(addresses, func(local net.Addr) bool {
		network, err := netip.ParsePrefix(local.String())
		return err == nil && network.Masked().Contains(address)
	})
}

// joinedByProxy is a connection to an address that the server's proxy joins
// and reads nothing of (CONNECT). Asked for an address of http as such, a
// proxy puts the address it is asked for in place of the name of the site
// (Host), and another site answers than the one meant; asked for the name, it
// would look that up itself, and come to where no one here judged.
func joinedByProxy(ctx context.Context, proxy *url.URL, addresses []netip.Addr) (net.Conn, error) {
	connection, err := netproxy.Tunnel(ctx, net.JoinHostPort(forProxy(addresses).String(), plainPort), proxy)
	if err != nil && ctx.Err() == nil {
		return nil, &net.OpError{Op: "proxyconnect", Net: "tcp", Err: err}
	}
	return connection, err
}

// noWayOutTo is what an app is told where the server's proxy didn't take a
// request further, with its cause.
func noWayOutTo(target *url.URL, refusals Errors, err error) error {
	if ofHTTP(target) && netproxy.TurnedAway(err) {
		return caused(CauseHTTP, refuse(refusals.Failed, WhyFailed, "%s", noPlainWay))
	}
	return refuse(refusals.Failed, WhyFailed, "%s", noWayOut)
}

// overHTTP marks an answer that came, or was sent on, by http.
func (answered Response) overHTTP() Response {
	secure := false
	answered.Secure = &secure
	return answered
}
