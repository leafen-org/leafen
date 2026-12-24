package outbound

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/net/idna"

	"leafen.org/leafen/internal/netproxy"
)

// Reading the web (docs/platform-apps.md "Reading the web"): an app whose
// manifest says so reads any public address, beside the entries it lists. It
// is read and nothing more — GET and HEAD, no body, the few headers a reader
// needs, https at its own port — and it carries nothing Leafen keeps: no
// secret, no sign-in, no credential. Where an address leads is judged as an
// entry's is (reach.go), before the first request and again for each redirect,
// and what was judged is what is gone to: the addresses looked up here are
// dialed, or, where the server goes by a proxy, the proxy is asked for one of
// them rather than for the name, which it might look up to another.

const (
	// WebAddress is the longest address an app reads, in bytes; one a page
	// redirects to may be longer, as the page wrote it.
	WebAddress = 2000
	// WebRedirects is how many redirects a read follows.
	WebRedirects = 5
	// webHeader bounds each header a read sends, webRedirected an address redirected to
	// and webHead the headers it is answered with.
	webHeader     = 256
	webRedirected = 8 << 10
	webHead       = 256 << 10
)

// WebHeaders are what a read may say of itself: what it takes, and what it has already.
var WebHeaders = []string{"Accept", "Accept-Language", "If-Modified-Since", "If-None-Match", "Range"}

// ownName says whether a host is one this server itself answers at.
var ownName atomic.Pointer[func(host string) bool]

// SetOwnName gives the check of whether a host is this server's own, which a
// read of the web never goes to: apps reach Leafen through its API.
func SetOwnName(is func(host string) bool) { ownName.Store(&is) }

// readWeb is a call to an address under none of the app's entries, for an app
// that reads the web.
func readWeb(ctx context.Context, call Call, input Request, target *url.URL, record *Record) (Response, error) {
	denied, method := call.Errors.Denied, record.Method
	headers := http.Header{}
	switch {
	case method != http.MethodGet && method != http.MethodHead:
		return Response{}, refuse(denied, WhyListed, "%s isn't under the app's approved relay addresses, and the web is only read (GET and HEAD)", target.Redacted())
	case input.Body != "" || call.Large != nil && call.Large.Body != nil:
		return Response{}, refuse(denied, WhyRequest, "a read of the web has no body")
	case len(input.URL) > WebAddress:
		return Response{}, refuse(denied, WhySize, "an address read from the web is at most %d bytes", WebAddress)
	}
	for name, value := range input.Headers {
		name = http.CanonicalHeaderKey(strings.TrimSpace(name))
		if !slices.Contains(WebHeaders, name) {
			return Response{}, refuse(denied, WhyRequest, "a read of the web sends no header %s: it sends %s", name, strings.Join(WebHeaders, ", "))
		}
		if len(value) > webHeader || strings.ContainsFunc(value, func(letter rune) bool { return letter < ' ' || letter > '~' }) {
			return Response{}, refuse(denied, WhyRequest, "header %s is at most %d plain letters", name, webHeader)
		}
		headers.Set(name, value)
	}
	if call.Leaving != nil {
		if err := call.Leaving(target, input.Headers, "", nil); err != nil {
			return Response{}, err
		}
	}
	if call.Admit != nil {
		release, admitted := call.Admit()
		if !admitted {
			record.Outcome = "limited"
			return Response{}, call.Errors.Limited
		}
		defer release()
	}
	_, lasts := call.bounds()
	ctx, cancel := context.WithTimeout(ctx, lasts)
	defer cancel()
	ctx, release := call.held(ctx, target.Hostname())
	defer release()
	for redirects := 0; ; redirects++ {
		if call.Closed != nil {
			if err := call.Closed(); err != nil {
				return Response{}, err
			}
		}
		response, err := readOnce(ctx, method, target, headers, call.Errors)
		if err != nil {
			if refused := (*Refused)(nil); !errors.Is(err, denied) && !(errors.As(err, &refused) && refused.inside) {
				record.Outcome = "failed"
			}
			return Response{}, err
		}
		location := response.Header.Get("Location")
		if response.StatusCode < 300 || response.StatusCode > 399 || location == "" {
			defer response.Body.Close()
			return call.answer(response, nil, record)
		}
		_ = response.Body.Close()
		record.Status = response.StatusCode
		next, err := target.Parse(location)
		if err != nil || redirects >= WebRedirects || len(location) > webRedirected {
			record.Outcome = "failed"
			return Response{}, refuse(call.Errors.Failed, WhyFailed, "more than %d redirects, or one to no address", WebRedirects)
		}
		target = next
		record.Host, record.Path = target.Host, target.EscapedPath()
	}
}

// readOnce makes one request of a read, to where its address leads now.
func readOnce(ctx context.Context, method string, target *url.URL, headers http.Header, refusals Errors) (*http.Response, error) {
	host, err := webHost(target)
	if err != nil {
		return nil, refuse(refusals.Denied, WhyListed, "%s: %v", target.Redacted(), err)
	}
	// What a read asks for by a name and a path; where it goes is said below.
	named := &url.URL{Scheme: "https", Host: host, Path: target.Path, RawPath: target.RawPath, RawQuery: target.RawQuery}
	if strings.Contains(host, ":") {
		named.Host = "[" + host + "]"
	}
	if err := netproxy.Guard(ctx, host); err != nil {
		return nil, refuse(refusals.Denied, WhyClosed, "%v", err)
	}
	if own := ownName.Load(); own != nil && (*own)(host) {
		return nil, refuse(refusals.Denied, WhyListed, "the address reaches Leafen itself, which apps reach through its API instead")
	}
	addresses, err := webAddresses(ctx, host)
	if err != nil {
		if _, unread := netip.ParseAddr(host); unread == nil {
			return nil, refuse(refusals.Denied, WhyListed, "the web is what is public, and %s is %s", host, webReason(err))
		}
		// One sentence, whether the name is no one's or one inside the server's network.
		return nil, &Refused{Why: WhyFailed, inside: errors.Is(err, ErrUnsafeDestination),
			err: fmt.Errorf("%w: this server finds nothing public at %s", refusals.Failed, host)}
	}
	request, err := http.NewRequestWithContext(ctx, method, named.String(), nil)
	if err != nil {
		return nil, refuse(refusals.Denied, WhyRequest, "the address can't be read: %v", err)
	}
	request.Header = headers.Clone()
	request.Header.Set("User-Agent", "Leafen-App-Relay")
	proxy, err := netproxy.ForRequest(request)
	if err != nil {
		return nil, refuse(refusals.Failed, WhyFailed, "%v", err)
	}
	trust := &tls.Config{}
	if tlsConfig != nil {
		trust = tlsConfig.Clone()
	}
	trust.ServerName, trust.MinVersion = host, tls.VersionTLS12
	// How long an answer may take is ctx's to say: a call that carries a file has longer (Call.bounds).
	transport := &http.Transport{ // outward: readOnce asked netproxy.Guard and netproxy.ForRequest for this very address, and dials what it looked up or the proxy it was given
		DisableKeepAlives: true, TLSHandshakeTimeout: 10 * time.Second,
		TLSClientConfig: trust, MaxResponseHeaderBytes: webHead,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if proxy != nil {
				return dial(ctx, network, address)
			}
			return dialFirst(ctx, network, addresses, "443")
		},
	}
	if proxy != nil {
		transport.Proxy = http.ProxyURL(proxy) // outward: the one netproxy.ForRequest gave above
		request.Host = named.Host
		request.URL.Host = net.JoinHostPort(forProxy(addresses).String(), "443")
	}
	response, err := transport.RoundTrip(request)
	if err != nil {
		return nil, refuse(refusals.Failed, WhyFailed, "%s didn't answer: %v", host, err)
	}
	return response, nil
}

// webHost is the host a read of an address goes to, as names are looked up:
// https at its own port, and no one's sign-in in the address.
func webHost(target *url.URL) (string, error) {
	switch {
	case !strings.EqualFold(target.Scheme, "https") || target.Opaque != "" || target.Hostname() == "":
		return "", errors.New("the web is read at https addresses")
	case target.User != nil:
		return "", errors.New("the address holds a user name")
	case target.Port() != "" && target.Port() != "443":
		return "", errors.New("the web is read at its own port, 443")
	}
	host := strings.TrimSuffix(target.Hostname(), ".")
	if _, err := netip.ParseAddr(host); err == nil {
		return host, nil
	}
	// Written in any script, and in letters that stand for others: judged as it is looked up.
	host, err := idna.Lookup.ToASCII(host)
	if err != nil || host == "" {
		return "", errors.New("the address names no host")
	}
	return host, nil
}

// webAddresses are where a host leads: every one of them public, or none.
func webAddresses(ctx context.Context, host string) ([]netip.Addr, error) {
	addresses := []netip.Addr{}
	if literal, err := netip.ParseAddr(host); err == nil {
		addresses = append(addresses, literal)
	} else if addresses, err = lookup(ctx, "ip", host); err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, errors.New("no address")
	}
	for _, address := range addresses {
		if !Allowed(address, "443", false) {
			reason := Refusal(address, "443", true)
			if Unreachable(address) == "" && !Public(address) {
				reason = "a private network address"
			}
			return nil, &UnreachableError{Reason: reason}
		}
	}
	return addresses, nil
}

func webReason(err error) string {
	if refused := new(UnreachableError); errors.As(err, &refused) {
		return refused.Reason
	}
	return "a place apps may not reach"
}

// forProxy is the one of a host's addresses a proxy is asked for: an IPv4
// one where it has any, as more proxies reach those.
func forProxy(addresses []netip.Addr) netip.Addr {
	if at := slices.IndexFunc(addresses, func(each netip.Addr) bool { return each.Unmap().Is4() }); at >= 0 {
		return addresses[at].Unmap()
	}
	return addresses[0]
}
