package outbound

import (
	"net/netip"
	"net/url"
	"strings"
)

// InTheClear says whether what goes to an address, and comes back from it,
// is read and can be changed by anyone on the way: an http one, at a host
// that is neither this machine (loopback) nor an address of a tailnet's
// (100.64.0.0/10), whose own encryption carries it. A name over http is in
// the clear whatever it resolves to, localhost's alone excepted; an https
// address, or anything that isn't an address, is not.
func InTheClear(address string) bool {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || !strings.EqualFold(parsed.Scheme, "http") || parsed.Hostname() == "" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return false
	}
	at, err := netip.ParseAddr(host)
	if err != nil {
		return true
	}
	at = at.Unmap()
	return !at.IsLoopback() && !sharedAddressPrefix.Contains(at)
}
