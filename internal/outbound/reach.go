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
	"strconv"
	"strings"
	"sync/atomic"
)

var (
	// ErrUnsafeDestination is an address no app may reach.
	ErrUnsafeDestination = errors.New("outbound destination is not public")

	sharedAddressPrefix = netip.MustParsePrefix("100.64.0.0/10")
	metadataV6          = netip.MustParseAddr("fd00:ec2::254")
	metadataV4          = netip.MustParseAddr("169.254.169.254")

	// ownPort is the server's own port, which an app never reaches on this machine.
	ownPort atomic.Int32
)

// SetOwnPort names the port the server answers on, which apps never reach on
// this machine but through its API.
func SetOwnPort(port int) { ownPort.Store(int32(port)) }

// Public says whether an address is plainly public: a global unicast one
// outside the private and shared (100.64.0.0/10) ranges.
func Public(address netip.Addr) bool {
	address = address.Unmap()
	return address.IsValid() && address.IsGlobalUnicast() && !address.IsPrivate() && !sharedAddressPrefix.Contains(address)
}

// Shared says whether an address is in the shared range (100.64.0.0/10) a
// carrier's NAT and a tailnet hand out: never public, and reached only where
// a caller allows that network by name.
func Shared(address netip.Addr) bool { return sharedAddressPrefix.Contains(address.Unmap()) }

// Unreachable names what an address is when apps may never reach it, even
// on the private network, or "" — said the same way when a package is
// checked and when a call is refused.
func Unreachable(address netip.Addr) string {
	address = address.Unmap()
	switch {
	case !address.IsValid() || address.IsUnspecified() || address.IsMulticast() || address.IsInterfaceLocalMulticast() || address.IsLinkLocalMulticast():
		return "an address no single machine answers"
	case address.IsLoopback():
		return "this server's own machine (loopback)"
	case address == metadataV6 || address == metadataV4:
		return "a cloud's metadata address"
	case address.IsLinkLocalUnicast():
		return "a link-local address"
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
		return "this server's own machine (loopback)"
	}
	return ""
}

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
	address = address.Unmap()
	if Public(address) {
		return !isOwnPort(address, port)
	}
	if !private || !address.IsValid() || address.IsLoopback() || address.IsLinkLocalUnicast() || address.IsLinkLocalMulticast() ||
		address.IsUnspecified() || address.IsMulticast() || address.IsInterfaceLocalMulticast() || address == metadataV6 {
		return false
	}
	return (address.IsPrivate() || sharedAddressPrefix.Contains(address)) && !isOwnPort(address, port)
}

// Refusal says why an entry may not reach an address.
func Refusal(address netip.Addr, port string, private bool) string {
	if reason := Unreachable(address); reason != "" {
		return reason + ", which apps may never reach"
	}
	if isOwnPort(address.Unmap(), port) {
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
	interfaces, err := net.InterfaceAddrs()
	if err != nil {
		return true
	}
	for _, local := range interfaces {
		if prefix, err := netip.ParsePrefix(local.String()); err == nil && prefix.Addr().Unmap() == address {
			return true
		}
	}
	return false
}
