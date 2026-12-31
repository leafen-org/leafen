// Package outbound is how an app reaches outside addresses through Leafen —
// a page plugin (internal/app) and an app on the app platform
// (internal/platform) alike, so the two kinds keep one boundary: an address
// is reached only under an entry the server's administrator approved, by
// the address a name actually resolves to, never this machine, a link-local
// or a cloud's metadata address, and the private network only for an entry
// approved for it. Secrets go into headers alone, by name, and come back
// masked. What each side keeps — its approved entries, the secrets, sign-ins
// and credentials it fills, the record of each call — stays its own.
package outbound

import (
	"errors"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
)

// ErrUnsafeDestination is an address no app may reach.
var ErrUnsafeDestination = errors.New("outbound destination is not public")

// ownPort is the server's own port, which an app never reaches on this machine.
var ownPort atomic.Int32

// SetOwnPort names the port the server answers on, which apps never reach on
// this machine but through its API.
func SetOwnPort(port int) { ownPort.Store(int32(port)) }

// place is where an address leads, as far as an app may go: the one judgement
// Public, Shared, Allowed, Unreachable and Refusal answer from.
type place int

const (
	placePublic place = iota
	placePrivate
	placeShared
	placeLoopback
	placeLinkLocal
	placeMetadata
	placeNoMachine
	placeSetAside
	placeTranslated
)

var (
	sharedAddressPrefix = netip.MustParsePrefix("100.64.0.0/10")
	// metadata are where clouds tell the machines they run about themselves,
	// their keys among it: at 169.254.169.254 nearly all, and beside it four of
	// them by IPv6, one in the shared range — in a part of it a tailnet gives
	// no machine — and one at an address of the internet's that no one outside
	// its own machines reaches.
	metadata = []netip.Addr{netip.MustParseAddr("169.254.169.254"), netip.MustParseAddr("fd00:ec2::254"), netip.MustParseAddr("fd20:ce::254"),
		netip.MustParseAddr("fd00:c1::a9fe:a9fe"), netip.MustParseAddr("fd00:42::42"), netip.MustParseAddr("100.100.100.200"), netip.MustParseAddr("168.63.129.16")}
	// siteLocal is IPv6's private range from before unique local addresses.
	siteLocal = netip.MustParsePrefix("fec0::/10")
	// setAside are ranges no place on the internet has, as IANA's registries of
	// special addresses list them: "this network", what networks keep for how they
	// work between themselves — a cloud's metadata address (192.0.0.192) among it —,
	// the way into IPv6 that was given up, what is thrown away, how routes are
	// written, and what is kept for a use not made yet. Left out of it:
	// 198.18.0.0/15, for measuring networks, as a proxy app on the server's own
	// computer hands its addresses out for every name it carries, so the internet
	// itself is there; those written in examples (192.0.2.0/24, 198.51.100.0/24,
	// 203.0.113.0/24, 2001:db8::/32, 3fff::/20), where there is nothing to reach;
	// and IPv4's few that the internet does carry (AS 112's, AMT's).
	setAside = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.88.99.0/24"),
		netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("100::/63"), netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("5f00::/16")}
	// translated are IPv6 ranges a translator or a tunnel leads on from to an
	// address of its own finding, which the one written doesn't say.
	translated = []netip.Prefix{netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("2001::/32")}
	// carrying are IPv6 ranges that lead to the IPv4 address written in them,
	// from the byte named: a network with IPv6 alone reaches the internet's
	// IPv4 by the first, so what an address leads to is that one's to say.
	carrying = []struct {
		range6 netip.Prefix
		from   int
	}{
		{netip.MustParsePrefix("64:ff9b::/96"), 12}, {netip.MustParsePrefix("2002::/16"), 2},
		{netip.MustParsePrefix("::ffff:0:0:0/96"), 12}, {netip.MustParsePrefix("::/96"), 12},
	}
)

// judged is an address as it is judged: without its zone, which says by which
// of this machine's links and not where, and the IPv4 one it carries where it
// carries one. Every judgement here takes it, so none sees another spelling.
func judged(address netip.Addr) netip.Addr {
	address = address.Unmap().WithZone("")
	if !address.Is6() || address.IsUnspecified() || address.IsLoopback() {
		return address
	}
	bytes := address.As16()
	for _, each := range carrying {
		if each.range6.Contains(address) {
			return netip.AddrFrom4([4]byte(bytes[each.from : each.from+4]))
		}
	}
	return address
}

func placeOf(address netip.Addr) place {
	address = judged(address)
	within := func(ranges []netip.Prefix) bool {
		return slices.ContainsFunc(ranges, func(each netip.Prefix) bool { return each.Contains(address) })
	}
	switch {
	case !address.IsValid() || address.IsUnspecified() || address.IsMulticast():
		return placeNoMachine
	case address.IsLoopback():
		return placeLoopback
	case slices.Contains(metadata, address):
		return placeMetadata
	case address.IsLinkLocalUnicast():
		return placeLinkLocal
	case within(translated):
		return placeTranslated
	case within(setAside):
		return placeSetAside
	case address.IsPrivate() || siteLocal.Contains(address):
		return placePrivate
	case sharedAddressPrefix.Contains(address):
		return placeShared
	}
	return placePublic
}

// Public says whether an address is plainly public: one machine's on the
// internet, outside the private and shared (100.64.0.0/10) ranges.
func Public(address netip.Addr) bool { return placeOf(address) == placePublic }

// Shared says whether an address is in the shared range (100.64.0.0/10) a
// carrier's NAT and a tailnet hand out: never public, and reached only where
// a caller allows that network by name.
func Shared(address netip.Addr) bool { return placeOf(address) == placeShared }

// Translated says whether an address leads on, by a translator on the
// network, to one it doesn't name: never public, and never an app's to reach,
// but a place the server's administrators themselves gave may be at one.
func Translated(address netip.Addr) bool { return placeOf(address) == placeTranslated }

// Unreachable names what an address is when apps may never reach it, even
// on the private network, or "" — said the same way when a package is
// checked and when a call is refused.
func Unreachable(address netip.Addr) string {
	switch placeOf(address) {
	case placeNoMachine:
		return "an address no single machine answers"
	case placeLoopback:
		return unreachableSelf
	case placeMetadata:
		return "a cloud's metadata address"
	case placeLinkLocal:
		return "a link-local address"
	case placeSetAside:
		return "an address set aside for special use"
	case placeTranslated:
		return "an address standing for another it doesn't name"
	}
	return ""
}

// UnreachableHost is Unreachable for a host as a manifest writes it: an IP
// address, or a name only this machine answers to.
func UnreachableHost(host string) string {
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if address, err := netip.ParseAddr(host); err == nil {
		return Unreachable(address)
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || host == "localhost.localdomain" {
		return unreachableSelf
	}
	return ""
}

// unreachableSelf is what an address is that only this machine answers to.
const unreachableSelf = "this server's own machine (loopback)"

// UnreachableError is a refused destination with what it is.
type UnreachableError struct{ Reason string }

func (failure *UnreachableError) Error() string { return "outbound destination: " + failure.Reason }

// Is makes a refused destination an unsafe one.
func (failure *UnreachableError) Is(target error) bool { return target == ErrUnsafeDestination }

// Allowed says whether an entry may reach an address: a public one, and a
// private one (RFC 1918, unique local, the shared 100.64.0.0/10) only when
// the administrator let it — never a link-local one, a cloud's metadata
// address among them, nor the server's own port on this machine.
func Allowed(address netip.Addr, port string, private bool) bool {
	switch placeOf(address) {
	case placePublic:
	case placePrivate, placeShared:
		if !private {
			return false
		}
	default:
		return false
	}
	return !isOwnPort(address, port)
}

// Refusal says why an entry may not reach an address.
func Refusal(address netip.Addr, port string, private bool) string {
	if reason := Unreachable(address); reason != "" {
		return reason + ", which apps may never reach"
	}
	if isOwnPort(address, port) {
		return "Leafen itself, which apps reach through its API instead"
	}
	if !private {
		return `a private network address, which the entry reaches only with "privateNetwork": true`
	}
	return "a place apps may not reach"
}

// isOwnPort reports an address of this machine at Leafen's own port.
func isOwnPort(address netip.Addr, port string) bool {
	own := ownPort.Load()
	if own == 0 || port != strconv.Itoa(int(own)) {
		return false
	}
	here, err := onThisMachine(address)
	return here || err != nil
}

// onThisMachine reports an address of this machine's own on a network.
func onThisMachine(address netip.Addr) (bool, error) {
	interfaces, err := net.InterfaceAddrs()
	if err != nil {
		return false, err
	}
	written, leads := address.Unmap().WithZone(""), judged(address)
	for _, local := range interfaces {
		if prefix, err := netip.ParsePrefix(local.String()); err == nil {
			if at := prefix.Addr().Unmap(); at == written || at == leads {
				return true, nil
			}
		}
	}
	return false, nil
}
