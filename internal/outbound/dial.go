package outbound

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"

	"leafen.org/leafen/internal/netproxy"
)

// PublicProxy is the proxy in force for a destination that resolves here to
// public addresses, or doesn't resolve here at all — a company network may
// leave names out to its proxy alone. A name that resolves here to another
// address is refused, and so is the proxy itself as a destination.
func PublicProxy(request *http.Request) (*url.URL, error) {
	proxy, err := netproxy.ForRequest(request)
	host := request.URL.Hostname()
	if err != nil || proxy == nil {
		if netproxy.IsProxy(net.JoinHostPort(host, Port(request.URL))) {
			return nil, fmt.Errorf("%w: the proxy", ErrUnsafeDestination)
		}
		return nil, err
	}
	if literal, parseErr := netip.ParseAddr(host); parseErr == nil {
		if !Public(literal.Unmap()) {
			return nil, fmt.Errorf("%w: rejected address", ErrUnsafeDestination)
		}
		return proxy, nil
	}
	if addresses, lookupErr := lookup(request.Context(), "ip", host); lookupErr == nil {
		for _, address := range addresses {
			if !Public(address.Unmap()) {
				return nil, fmt.Errorf("%w: rejected address", ErrUnsafeDestination)
			}
		}
	}
	return proxy, nil
}

// DialContext connects only to addresses an entry may reach, checked after
// the name resolves, and only while the server may go out (netproxy.Guard).
// The proxy in force is an address like any other to it: whoever goes by the
// proxy dials it itself, the destination looked at first.
func DialContext(ctx context.Context, network, address string, private bool) (net.Conn, error) {
	addresses, port, err := leadsTo(ctx, address, private)
	if err != nil {
		return nil, err
	}
	return dialFirst(ctx, network, addresses, port)
}

// leadsTo is where a host leads now, every address of it one an entry may reach.
func leadsTo(ctx context.Context, address string, private bool) ([]netip.Addr, string, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, "", ErrUnsafeDestination
	}
	if err := netproxy.Guard(ctx, host); err != nil {
		return nil, "", err
	}
	addresses := []netip.Addr{}
	if literal, parseErr := netip.ParseAddr(host); parseErr == nil {
		addresses = append(addresses, literal)
	} else if addresses, err = lookup(ctx, "ip", host); err != nil {
		return nil, "", err
	}
	if len(addresses) == 0 {
		return nil, "", ErrUnsafeDestination
	}
	for _, candidate := range addresses {
		if !Allowed(candidate, port, private) {
			return nil, "", &UnreachableError{Reason: Refusal(candidate, port, private)}
		}
	}
	return addresses, port, nil
}

// dialFirst connects to the first of a host's addresses that answers, each
// judged by the caller.
func dialFirst(ctx context.Context, network string, addresses []netip.Addr, port string) (net.Conn, error) {
	var failures []error
	for _, candidate := range addresses {
		connection, dialErr := dial(ctx, network, net.JoinHostPort(candidate.Unmap().String(), port))
		if dialErr == nil {
			return connection, nil
		}
		failures = append(failures, dialErr)
	}
	return nil, errors.Join(failures...)
}
