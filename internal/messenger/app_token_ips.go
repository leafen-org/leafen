package messenger

import (
	"context"
	"net/http"
	"net/netip"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// An app's OAuth tokens kept to the addresses its makers list: a call of the
// Web API with one of its bot's or people's tokens from an address outside them
// is refused as a token that doesn't work (invalid_auth). The address is the
// one the server decided the request came from, its proxies read as the server
// trusts them; a call the server makes itself — of an app's code it runs —
// comes from none and is let through. Addresses of this computer, its network
// and IPv6 are taken too: a Leafen server is reached from them, and an app
// beside it is kept to them as any other.

// mostTokenIPs is how many addresses and ranges an app may list.
const mostTokenIPs = 20

// UseClientAddress hands the messenger the server's way of telling who a
// request comes from.
func (service *Service) UseClientAddress(address func(*http.Request) string) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.address = address
}

// clientAddress is who a request comes from, "" until the server says how.
func (service *Service) clientAddress(request *http.Request) string {
	service.mu.RLock()
	address := service.address
	service.mu.RUnlock()
	if address == nil {
		return ""
	}
	return address(request)
}

// tokenRanges reads the addresses and ranges an app's tokens may be used
// from, as written: each an address or a range in CIDR notation.
func tokenRanges(written string) ([]string, error) {
	ranges := []string{}
	for _, one := range strings.FieldsFunc(written, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
		if _, ok := tokenRange(one); !ok {
			return nil, slackapi.Refuse("invalid_ip_range")
		}
		ranges = append(ranges, one)
	}
	if len(ranges) > mostTokenIPs {
		return nil, slackapi.Refuse("too_many_ip_ranges")
	}
	return ranges, nil
}

// tokenRange is the range an address or a range written stands for.
func tokenRange(written string) (netip.Prefix, bool) {
	if prefix, err := netip.ParsePrefix(written); err == nil {
		return prefix.Masked(), true
	}
	if address, err := netip.ParseAddr(written); err == nil && address.Zone() == "" {
		address = address.Unmap()
		return netip.PrefixFrom(address, address.BitLen()), true
	}
	return netip.Prefix{}, false
}

// tokenFrom refuses a call made with one of an app's OAuth tokens from an
// address its makers didn't list.
func (w *web) tokenFrom(ctx context.Context, data *store.Store, app string) error {
	address := slackapi.AddressOf(ctx)
	if address == "" {
		return nil
	}
	ranges, err := data.TokenIPs(ctx, app)
	if err != nil || len(ranges) == 0 {
		return err
	}
	from, err := netip.ParseAddr(address)
	if err != nil {
		return slackapi.Refuse("invalid_auth")
	}
	from = from.Unmap()
	for _, one := range ranges {
		if prefix, ok := tokenRange(one); ok && prefix.Contains(from) {
			return nil
		}
	}
	return slackapi.Refuse("invalid_auth")
}
