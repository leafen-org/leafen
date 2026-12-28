package account

import (
	"context"
	"net/netip"
	"strings"
)

// Where a request came from — the person's address, as the server decides it
// behind the proxies it trusts — goes with its context to the service it is
// for, whether or not it carries a sign-in. A request the server makes for
// another has the other's; one it makes for none, such as an app's run by the
// clock, has none. It says where someone is, so a service writes it down only
// where its administrators turned that on.

type addressKey struct{}

// WithAddress is a context whose request came from address.
func WithAddress(ctx context.Context, address string) context.Context {
	return context.WithValue(ctx, addressKey{}, address)
}

// AddressOf is where the request a context belongs to came from, "" for none.
func AddressOf(ctx context.Context) string {
	address, _ := ctx.Value(addressKey{}).(string)
	return address
}

// WrittenAddress is an address someone typed as the server writes one down,
// the text itself where it is none.
func WrittenAddress(typed string) string {
	typed = strings.TrimSpace(typed)
	if address, err := netip.ParseAddr(typed); err == nil {
		return address.WithZone("").Unmap().StringExpanded()
	}
	return typed
}
