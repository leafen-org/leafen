package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/netproxy"
	"leafen.org/leafen/internal/outbound"
)

// Where the server goes for a sign-in provider — its settings, the code it
// trades, its keys and what it says of a person — is bounded by who gave its
// issuer. The server's administrators hold the server and its network, so a
// provider they gave is reached wherever it is: on the internet, on this
// computer or on the network it is in, as a company's own identity provider
// beside the server is. A provider an SSO connection's administrators gave
// is reached on the internet alone, as a link anyone gives the server is
// (outbound.Public, judged by every address a name resolves to when it is
// dialed): its settings name no place inside the server's network for the
// server to knock on and tell its administrators what answered, nor that the
// name is one inside (given_addresses.go). No provider
// is reached at a link-local address, a cloud's metadata address among them.
// Each request goes alone: no redirect is followed.

// authProviderWait is how long one request to a provider is waited for.
const authProviderWait = 10 * time.Second

var authProviderClients = sync.OnceValue(func() [2]*http.Client {
	return [2]*http.Client{newAuthProviderClient(false), newAuthProviderClient(true)}
})

// authProviderClient is the client of a provider reached on the internet
// alone, or also on the server's own computer and network (onNetwork).
func authProviderClient(onNetwork bool) *http.Client {
	if onNetwork {
		return authProviderClients()[1]
	}
	return authProviderClients()[0]
}

func newAuthProviderClient(onNetwork bool) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	dialer := &net.Dialer{Timeout: authProviderWait, KeepAlive: transport.IdleConnTimeout}
	var reach http.RoundTripper = transport
	if onNetwork {
		transport.Proxy = netproxy.ForRequest
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			return authProviderNetworkDial(ctx, network, address, net.DefaultResolver.LookupNetIP, dialer.DialContext)
		}
	} else {
		transport.Proxy = outboundPublicProxy
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			return outboundPublicDialContext(ctx, network, address, "", net.DefaultResolver.LookupNetIP, dialer.DialContext)
		}
		reach = givenAddresses(transport)
	}
	return &http.Client{
		Timeout:   authProviderWait,
		Transport: reach,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// authProviderNetworkDial connects to a provider the server's administrators
// gave: anywhere but a link-local address, judged by every address its name
// resolves to. The proxy in force is dialed as it is, its request having
// passed the outside connections switch (netproxy.ForRequest).
func authProviderNetworkDial(
	ctx context.Context,
	network, address string,
	lookup func(context.Context, string, string) ([]netip.Addr, error),
	dial func(context.Context, string, string) (net.Conn, error),
) (net.Conn, error) {
	if netproxy.IsProxy(address) {
		return dial(ctx, network, address)
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid address", errOutboundUnsafeDestination)
	}
	addresses := []netip.Addr{}
	if literal, parseErr := netip.ParseAddr(host); parseErr == nil {
		addresses = append(addresses, literal)
	} else if addresses, err = lookup(ctx, "ip", host); err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("%w: no resolved address", errOutboundUnsafeDestination)
	}
	for _, candidate := range addresses {
		if reason := outbound.Unreachable(candidate); reason != "" && !candidate.Unmap().IsLoopback() && !outbound.Translated(candidate) {
			return nil, &outbound.UnreachableError{Reason: reason}
		}
	}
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

// oidcAddressInside says whether an address names, as it is written, this
// computer or a place that isn't plainly on the internet (outbound.Public):
// one a connection's administrators may not give. A name is judged when it
// is dialed.
func oidcAddressInside(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return true
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || host == "localhost.localdomain" {
		return true
	}
	if address, err := netip.ParseAddr(host); err == nil {
		return !outbound.Public(address)
	}
	return false
}

// oidcProviderReaches says whether the server may go to an address of a
// provider: one a sign-in can use (validOIDCEndpoint) and, for a provider
// reached on the internet alone, not written as a place inside.
func oidcProviderReaches(raw string, onNetwork bool) bool {
	return validOIDCEndpoint(raw) && (onNetwork || !oidcAddressInside(raw))
}

// oidcServerNetworkToSave says whether a connection's login, saved with an
// issuer, is reached on the server's network too: an issuer a server
// administrator gives is, one a connection's administrators give is not,
// and a save that keeps the issuer keeps what it was, whoever saves it.
func oidcServerNetworkToSave(current storedOIDCProvider, issuer string, administrator bool) bool {
	if current.ID != "" && strings.TrimRight(current.Issuer, "/") == strings.TrimRight(strings.TrimSpace(issuer), "/") {
		return current.ServerNetwork == 1
	}
	return administrator
}
