package outbound

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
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
// them rather than for the name, which it might look up to another. An app that
// asks for it reads addresses of http too, at fewer places (web_plain.go).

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
		return Response{}, refuse(denied, WhyListed, "%s isn't under the app's approved relay addresses, and the web is only read (GET and HEAD)", keptAddress(target, nil))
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
	ctx, cancel := context.WithTimeout(ctx, input.lasts(call))
	defer cancel()
	ctx, under := call.held(ctx)
	defer under.over()
	overHTTP := false
	for redirects := 0; ; redirects++ {
		if call.WebHTTP && ofHTTP(target) {
			// Said in its record, as the host alone reads as one of https.
			overHTTP, record.Host = true, "http://"+record.Host
		}
		record.way = Way{To: target}
		if err := under.goes(record.way, target.Hostname()); err != nil {
			return Response{}, err
		}
		response, err := call.webOnce(ctx, webAsk{method: method, target: target, headers: headers, plain: call.WebHTTP})
		if err != nil {
			if refused := (*Refused)(nil); !errors.Is(err, denied) && !(errors.As(err, &refused) && refused.inside) {
				record.Outcome = "failed"
			}
			return Response{}, err
		}
		location := response.Header.Get("Location")
		if response.StatusCode < 300 || response.StatusCode > 399 || location == "" || input.stays() {
			defer response.Body.Close()
			answered, err := call.answer(response, target, nil, record)
			if err == nil && overHTTP {
				answered = answered.overHTTP()
			}
			return answered, err
		}
		_ = response.Body.Close()
		record.Status = response.StatusCode
		next, err := target.Parse(location)
		if err != nil || redirects >= WebRedirects || len(location) > webRedirected {
			record.Outcome = "failed"
			return Response{}, caused(CauseRedirects, refuse(call.Errors.Failed, WhyFailed, "more than %d redirects, or one to no address", WebRedirects))
		}
		target = next
		record.goes(target, nil)
		record.at = target
	}
}

// webAsk is one request to an address no entry names.
type webAsk struct {
	method  string
	target  *url.URL
	headers http.Header
	// body is what goes to an address a person gave (hook.go), nil for a read of the web.
	body []byte
	// plain lets it be an address of http (web_plain.go).
	plain bool
}

// webOnce makes one such request, to where its address leads now.
func (call Call) webOnce(ctx context.Context, asked webAsk) (*http.Response, error) {
	target, refusals := asked.target, call.Errors
	host, cause, err := webHost(target, asked.plain)
	if err != nil {
		return nil, caused(cause, refuse(refusals.Denied, WhyListed, "%s: %v", keptAddress(target, nil), err))
	}
	// What it asks for by a name and a path; where it goes is said below.
	named, port := &url.URL{Scheme: "https", Host: host, Path: target.Path, RawPath: target.RawPath, RawQuery: target.RawQuery}, "443"
	if ofHTTP(target) {
		named.Scheme, port = "http", plainPort
	}
	if strings.Contains(host, ":") {
		named.Host = "[" + host + "]"
	}
	if err := netproxy.Guard(ctx, host); err != nil {
		return nil, refuse(refusals.Denied, WhyClosed, "%v", err)
	}
	if own := ownName.Load(); own != nil && (*own)(host) {
		return nil, refuse(refusals.Denied, WhyListed, "the address reaches Leafen itself, which apps reach through its API instead")
	}
	addresses, err := webAddresses(ctx, host, port)
	if err != nil {
		if _, unread := netip.ParseAddr(host); unread == nil {
			return nil, refuse(refusals.Denied, WhyListed, "the web is what is public, and %s is %s", host, webReason(err))
		}
		if over := ctx.Err(); over != nil && errors.Is(err, over) {
			return nil, caused((&way{}).cause(err), refuse(refusals.Failed, WhyFailed, "%s didn't answer: %v", host, over))
		}
		// One sentence, whether the name is no one's or one inside the server's network.
		return nil, &Refused{Why: WhyFailed, Cause: CauseDNS, inside: errors.Is(err, ErrUnsafeDestination),
			err: fmt.Errorf("%w: this server finds nothing public at %s", refusals.Failed, host)}
	}
	if ofHTTP(target) {
		if addresses = readByHTTP(addresses); len(addresses) == 0 {
			return nil, caused(CauseHTTP, refuse(refusals.Denied, WhyListed, "%s is read by https alone: http goes to the internet's IPv4 addresses, outside this server's own network", host))
		}
	}
	went, sent := &way{}, io.Reader(nil)
	if asked.body != nil {
		sent = bytes.NewReader(asked.body)
	}
	request, err := http.NewRequestWithContext(went.watched(ctx), asked.method, named.String(), sent)
	if err != nil {
		return nil, refuse(refusals.Denied, WhyRequest, "the address can't be read")
	}
	request.Header = asked.headers.Clone()
	request.Header.Set("User-Agent", cmp.Or(call.Agent, agentName))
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
	transport := &http.Transport{ // outward: webOnce asked netproxy.Guard and netproxy.ForRequest for this very address, and dials what it looked up or the proxy it was given
		DisableKeepAlives: true, TLSHandshakeTimeout: 10 * time.Second,
		TLSClientConfig: trust, MaxResponseHeaderBytes: webHead,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			switch {
			case proxy == nil:
				return dialFirst(ctx, network, addresses, port)
			case ofHTTP(target):
				return joinedByProxy(ctx, proxy, addresses)
			}
			return dial(ctx, network, address)
		},
	}
	if proxy != nil {
		went.proxied, went.proxyTLS = true, proxy.Scheme == "https"
	}
	if proxy != nil && !ofHTTP(target) {
		transport.Proxy = http.ProxyURL(proxy) // outward: the one netproxy.ForRequest gave above
		request.Host = named.Host
		request.URL.Host = net.JoinHostPort(forProxy(addresses).String(), port)
	}
	response, err := transport.RoundTrip(request)
	switch {
	case err != nil && atProxy(err):
		return nil, noWayOutTo(target, refusals, err)
	case err != nil:
		return nil, caused(went.cause(err), refuse(refusals.Failed, WhyFailed, "%s didn't answer: %s", host, plainly(err)))
	}
	return response, nil
}

// webHost is the host a read of an address goes to, as names are looked up:
// https at its own port, or http at its own where it may be one, and no one's
// sign-in in the address; or why it is none, with the cause.
func webHost(target *url.URL, plain bool) (host, cause string, err error) {
	port := "443"
	if ofHTTP(target) {
		port = plainPort
	}
	switch {
	case !strings.EqualFold(target.Scheme, "https") && !ofHTTP(target) || target.Opaque != "" || target.Hostname() == "":
		return "", "", errors.New("the web is read at https addresses")
	case ofHTTP(target) && !plain:
		return "", CauseHTTP, errors.New("the web is read at https addresses")
	case target.User != nil:
		return "", "", errors.New("the address holds a user name")
	case target.Port() != "" && target.Port() != port:
		return "", CausePort, fmt.Errorf("the web is read at its own port, %s", port)
	}
	host = strings.TrimSuffix(target.Hostname(), ".")
	if address, err := netip.ParseAddr(host); err == nil {
		if ofHTTP(target) && !address.Is4() {
			return "", CauseHTTP, errors.New("an address of http is read by IPv4 alone")
		}
		return host, "", nil
	}
	// Written in any script, and in letters that stand for others: judged as it is looked up.
	host, err = idna.Lookup.ToASCII(host)
	if err != nil || host == "" {
		return "", "", errors.New("the address names no host")
	}
	return host, "", nil
}

// OnTheWeb says why an address isn't one the web is read at, nil where it is:
// where its name leads is seen only as it is read.
func OnTheWeb(target *url.URL) error {
	_, _, err := webHost(target, false)
	return err
}

// webAddresses are where a host leads: every one of them public, or none, which
// is told only when it would be of any name (told_later.go).
func webAddresses(ctx context.Context, host, port string) ([]netip.Addr, error) {
	if literal, err := netip.ParseAddr(host); err == nil {
		return publicAlone([]netip.Addr{literal}, port)
	}
	began := time.Now()
	addresses, err := found(ctx, host)
	if err == nil {
		addresses, err = publicAlone(addresses, port)
	}
	if err != nil {
		if over := ToldLater(ctx, began); over != nil {
			return nil, over
		}
		return nil, err
	}
	return addresses, nil
}

// publicAlone are a host's addresses where every one is public, and why they aren't.
func publicAlone(addresses []netip.Addr, port string) ([]netip.Addr, error) {
	if len(addresses) == 0 {
		return nil, errors.New("no address")
	}
	for _, address := range addresses {
		if !Allowed(address, port, false) {
			reason := Refusal(address, port, true)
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
