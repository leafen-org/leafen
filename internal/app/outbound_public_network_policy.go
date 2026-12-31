package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/netproxy"
	"leafen.org/leafen/internal/outbound"
)

var (
	errOutboundInvalidURL = errors.New("outbound URL is invalid")
	// errOutboundUnsafeDestination is the shared boundary's, so a refusal
	// reads the same whichever side made it.
	errOutboundUnsafeDestination = outbound.ErrUnsafeDestination
)

func normalizeOutboundPublicURL(raw string, maxRunes int, stripFragment bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", refuse(errOutboundInvalidURL, "the URL is empty")
	}
	if maxRunes > 0 && utf8.RuneCountInString(trimmed) > maxRunes {
		return "", refuse(errOutboundInvalidURL, "the URL is over %d characters", maxRunes)
	}
	parsed, err := url.Parse(trimmed)
	switch {
	case err != nil || parsed.Opaque != "" || parsed.Host == "" || parsed.Hostname() == "":
		return "", refuse(errOutboundInvalidURL, "the URL isn't a web address with a host, such as https://example.com/")
	case parsed.User != nil:
		return "", refuse(errOutboundInvalidURL, "the URL holds a user name or password before its host")
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", refuse(errOutboundInvalidURL, "the URL starts with https:// or http://, not %s:", parsed.Scheme)
	}
	if parsed.Fragment != "" && !stripFragment {
		return "", refuse(errOutboundInvalidURL, "the URL holds a #fragment")
	}
	parsed.Fragment = ""
	hostname := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if address, parseErr := netip.ParseAddr(hostname); parseErr == nil {
		if !outbound.Public(address) {
			return "", refuse(errOutboundUnsafeDestination, "its host %s is this machine or a private network's address", hostname)
		}
	} else if place := placeOfHost(hostname); place == placeThisComputer {
		return "", refuse(errOutboundUnsafeDestination, "its host is this machine")
	} else if place == placeNetwork {
		// A name the internet gives no one (network_reach.go), said as it is
		// given rather than when a call to it finds the network's address.
		return "", refuse(errOutboundUnsafeDestination, "its host %s is a name of a private network", hostname)
	}
	port := parsed.Port()
	if port != "" {
		number, parseErr := strconv.Atoi(port)
		if parseErr != nil || number < 1 || number > 65535 {
			return "", refuse(errOutboundInvalidURL, "the URL's port is from 1 to 65535, not %s", port)
		}
		if parsed.Scheme == "http" && number == 80 || parsed.Scheme == "https" && number == 443 {
			port = ""
		}
	}
	if port != "" {
		parsed.Host = net.JoinHostPort(hostname, port)
	} else if strings.Contains(hostname, ":") {
		parsed.Host = "[" + hostname + "]"
	} else {
		parsed.Host = hostname
	}
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	return parsed.String(), nil
}

// outboundPublicDialContext connects only to plainly public addresses
// (outbound.Public — the one rule apps' calls go by too), checked after the
// name resolves, or to allowedLoopbackHost on this machine. It is a safety
// rule against reaching the server's own network from a link someone gave
// it, not the network reach table's question of who opens an address
// (network_reach.go): anything not plainly public stays refused whatever
// that table holds.
func outboundPublicDialContext(
	ctx context.Context,
	network, address, allowedLoopbackHost string,
	lookup func(context.Context, string, string) ([]netip.Addr, error),
	dial func(context.Context, string, string) (net.Conn, error),
) (net.Conn, error) {
	// The proxy in force is the administrator's, the environment's or the
	// system's, and is dialed as it is: outboundPublicProxy checked the
	// destination first.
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
	} else {
		addresses, err = lookup(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("%w: no resolved address", errOutboundUnsafeDestination)
	}
	allowLoopback := address == allowedLoopbackHost
	for _, candidate := range addresses {
		candidate = candidate.Unmap()
		if !(outbound.Public(candidate) || allowLoopback && candidate.IsLoopback()) {
			return nil, fmt.Errorf("%w: rejected address", errOutboundUnsafeDestination)
		}
	}
	var dialErrors []error
	for _, candidate := range addresses {
		connection, dialErr := dial(ctx, network, net.JoinHostPort(candidate.Unmap().String(), port))
		if dialErr == nil {
			return connection, nil
		}
		dialErrors = append(dialErrors, dialErr)
	}
	return nil, errors.Join(dialErrors...)
}

// outboundPublicProxy is the proxy (netproxy) of a public-only client, asked
// at each of its requests: one made on an app's call is refused here, as an
// app sends nothing outside this way (app_token_outside.go). The destination
// is checked as apps' relay checks it (outbound.PublicProxy).
func outboundPublicProxy(request *http.Request) (*url.URL, error) {
	if err := appTokenOutsideRefusal(request.Context()); err != nil {
		return nil, err
	}
	return outbound.PublicProxy(request)
}
