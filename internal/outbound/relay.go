package outbound

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/netproxy"
)

// The relay's bounds (docs/apps.md "Reaching outside"): 1 MB a request, 5 MB
// an answer, 30 seconds, three redirects each checked again.
const (
	MaxRequestBytes  = 1 << 20
	MaxResponseBytes = 5 << 20
	Timeout          = 30 * time.Second
	MaxRedirects     = 3
)

var (
	secretPattern = regexp.MustCompile(`\{\{secret:([A-Z][A-Z0-9_]{0,63})\}\}`)
	oauthPattern  = regexp.MustCompile(`\{\{oauth:([a-z][a-zA-Z0-9_-]{0,47})\}\}`)
	methods       = map[string]bool{"GET": true, "HEAD": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true}
	// droppedHeaders are the headers a relay never passes, either way.
	droppedHeaders = map[string]bool{
		"host": true, "connection": true, "content-length": true, "transfer-encoding": true, "upgrade": true,
		"keep-alive": true, "te": true, "trailer": true, "forwarded": true, "proxy-authorization": true,
		"proxy-connection": true, "set-cookie": true,
	}

	// Lookups and dials, replaceable where a check needs a synthetic network.
	lookup = net.DefaultResolver.LookupNetIP
	dial   = (&net.Dialer{Timeout: 10 * time.Second}).DialContext // outward: only what DialContext let through
	// tlsConfig is the relay's TLS, replaceable where a check serves its own certificate.
	tlsConfig *tls.Config
)

// Entry is one address an app's manifest lists to reach through Leafen, and
// the administrator approved with the app: scheme, host (or "*." and a
// domain, for a service that gives each customer a site of its own), port
// and a path prefix; the secrets, sign-ins and credentials it may carry;
// and whether it may reach the private network.
type Entry struct {
	URL            string
	Secrets        []string
	OAuth          []string
	Credentials    []string
	PrivateNetwork bool
}

// Request is what an app asks the relay to send.
type Request struct {
	Method     string            `json:"method"`
	URL        string            `json:"url"`
	Headers    map[string]string `json:"headers,omitempty"`
	Body       string            `json:"body,omitempty"`
	BodyBase64 bool              `json:"bodyBase64,omitzero"`
}

// Response is what the relay answers the app, its secrets masked.
type Response struct {
	Status     int               `json:"status"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
	BodyBase64 bool              `json:"bodyBase64"`
}

// Record is what a call leaves in its app's record: where it went, how it
// ended ("ok", "denied", "failed", "limited", "dlp") and the bytes each way.
type Record struct {
	Method, Host, Path, Outcome, RequestType string
	Status, RequestBytes, ResponseBytes      int
	Took                                     time.Duration
}

// Errors are the refusals a caller answers its apps with, by kind: a call
// the entries or the bounds don't allow, one that failed on its way, and one
// past the minute's or the app's calls at once.
type Errors struct{ Denied, Failed, Limited error }

// Call is one call through the relay and what fills it.
type Call struct {
	// Entries are the app's approved addresses.
	Entries []Entry
	Errors  Errors
	// Secrets are the app's secrets by name, as its administrator set them:
	// each fills {{secret:NAME}} for an entry that names it, and every one is
	// masked where it comes back.
	Secrets map[string]string
	// SignIn is an outside sign-in's token, renewed first when it ran out.
	SignIn func(ctx context.Context, key string) (string, error)
	// Credential fills a header that names {{credential:…}} with what the
	// person gave, for an entry that names those credentials; Credentials
	// are all the values it may fill, which are masked in the answer.
	Credential  func(value string, allowed []string) (string, error)
	Credentials func() []string
	// Mentions says a header value names a credential (Credential fills it).
	Mentions func(value string) bool
	// Leaving checks what leaves before it does (an organization's data
	// rules): the address, the headers as the app wrote them, its content
	// type and the body. Its refusal is the call's, the record's outcome
	// "denied" for the caller to name otherwise.
	Leaving func(target *url.URL, headers map[string]string, contentType string, body []byte) error
	// Admit counts the call against its limits; the returned release ends it.
	Admit func() (func(), bool)
	// RequestType keeps the request's content type in the record.
	RequestType bool
}

// Do sends one request for an app and answers it, masked, with the record
// of the call — which the caller keeps whatever came of it.
func Do(ctx context.Context, call Call, input Request) (Response, Record, error) {
	started := time.Now()
	record := Record{Method: strings.ToUpper(input.Method), Outcome: "denied"}
	answer, err := do(ctx, call, input, &record)
	record.Took = time.Since(started)
	return answer, record, err
}

func do(ctx context.Context, call Call, input Request, record *Record) (Response, error) {
	denied, failed := call.Errors.Denied, call.Errors.Failed
	target, err := url.Parse(input.URL)
	if err != nil || !methods[record.Method] {
		return Response{}, fmt.Errorf("%w: a method and an address", denied)
	}
	record.Host, record.Path = target.Host, target.EscapedPath()
	body := []byte(input.Body)
	if input.BodyBase64 {
		if body, err = base64.StdEncoding.DecodeString(input.Body); err != nil {
			return Response{}, fmt.Errorf("%w: the body isn't base64", denied)
		}
	}
	record.RequestBytes = len(body)
	if len(body) > MaxRequestBytes {
		return Response{}, fmt.Errorf("%w: the body is larger than %d bytes", denied, MaxRequestBytes)
	}
	if strings.Contains(input.URL, "{{") || bytes.Contains(body, []byte("{{secret:")) || bytes.Contains(body, []byte("{{oauth:")) ||
		bytes.Contains(body, []byte("{{credential:")) {
		return Response{}, fmt.Errorf("%w: secrets go only into headers", denied)
	}
	entry, ok := EntryFor(call.Entries, target)
	if !ok {
		return Response{}, fmt.Errorf("%w: %s isn't under the app's approved relay addresses", denied, target.Redacted())
	}
	masked := maps.Clone(call.Secrets)
	if masked == nil {
		masked = map[string]string{}
	}
	// Sign-in tokens the request carries are masked in the answer as secrets are.
	signIn := func(key string) (string, error) {
		if call.SignIn == nil {
			return "", fmt.Errorf("%w: the app takes no outside logins", denied)
		}
		token, err := call.SignIn(ctx, key)
		if err == nil {
			masked["oauth:"+key] = token
		}
		return token, err
	}
	secret := func(name string) (string, bool) {
		value, set := call.Secrets[name]
		return value, set
	}
	// A person's credentials go only to an address that names them; what is
	// filled is masked in the answer as secrets are.
	raw := input.Headers
	filledCredential := map[string]bool{}
	for name, value := range input.Headers {
		if call.Mentions == nil || !call.Mentions(value) {
			continue
		}
		if len(filledCredential) == 0 {
			raw = maps.Clone(input.Headers)
		}
		filled, err := call.Credential(value, entry.Credentials)
		if err != nil {
			return Response{}, fmt.Errorf("%w: %v", denied, err)
		}
		raw[name] = filled
		filledCredential[http.CanonicalHeaderKey(strings.ToLower(strings.TrimSpace(name)))] = true
	}
	if call.Credentials != nil {
		for index, value := range call.Credentials() {
			masked[fmt.Sprintf("credential:%d", index)] = value
		}
	}
	headers, carrying, err := Headers(raw, entry, secret, signIn, denied)
	if err != nil {
		return Response{}, err
	}
	for name := range filledCredential {
		carrying[name] = true
	}
	if call.RequestType {
		record.RequestType = strings.ToLower(strings.TrimSpace(strings.Split(headers.Get("Content-Type"), ";")[0]))
	}
	if call.Leaving != nil {
		if err := call.Leaving(target, input.Headers, headers.Get("Content-Type"), body); err != nil {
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
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	method := record.Method
	for redirects := 0; ; redirects++ {
		response, err := send(ctx, entry, method, target, headers, body, call.Errors)
		if err != nil {
			record.Outcome = "failed"
			if errors.Is(err, denied) {
				record.Outcome = "denied"
			}
			return Response{}, err
		}
		location := response.Header.Get("Location")
		if response.StatusCode < 300 || response.StatusCode > 399 || location == "" {
			defer response.Body.Close()
			return answer(response, masked, record, failed)
		}
		_ = response.Body.Close()
		if redirects >= MaxRedirects {
			record.Outcome, record.Status = "failed", response.StatusCode
			return Response{}, fmt.Errorf("%w: more than %d redirects", failed, MaxRedirects)
		}
		next, err := target.Parse(location)
		if err != nil {
			record.Outcome = "failed"
			return Response{}, fmt.Errorf("%w: a redirect without an address", failed)
		}
		nextEntry, ok := EntryFor(call.Entries, next)
		if !ok {
			return Response{}, fmt.Errorf("%w: a redirect to %s, outside the approved addresses", denied, next.Redacted())
		}
		// Filled secrets stay with the address they were meant for.
		if next.Scheme != target.Scheme || next.Host != target.Host {
			for name := range carrying {
				headers.Del(name)
			}
		}
		if response.StatusCode == http.StatusSeeOther || method == "POST" &&
			(response.StatusCode == http.StatusMovedPermanently || response.StatusCode == http.StatusFound) {
			method, body = "GET", nil
		}
		target, entry = next, nextEntry
		record.Host, record.Path = target.Host, target.EscapedPath()
	}
}

// EntryFor finds the approved entry an address falls under: same scheme,
// host and port, and a path under the entry's, with no user, fragment or
// path that walks back up.
func EntryFor(entries []Entry, target *url.URL) (Entry, bool) {
	if target.User != nil || target.Fragment != "" || target.Host == "" || target.Opaque != "" {
		return Entry{}, false
	}
	clean := target.EscapedPath()
	if clean == "" {
		clean = "/"
	}
	if decoded, err := url.PathUnescape(clean); err != nil || path.Clean(decoded) != strings.TrimSuffix(decoded, "/") && path.Clean(decoded) != decoded {
		return Entry{}, false
	}
	for _, entry := range entries {
		approved, err := url.Parse(entry.URL)
		if err != nil || !strings.EqualFold(approved.Scheme, target.Scheme) ||
			!HostMatches(approved.Hostname(), target.Hostname()) || Port(approved) != Port(target) {
			continue
		}
		prefix := strings.TrimSuffix(approved.EscapedPath(), "/")
		if prefix == "" || clean == prefix || strings.HasPrefix(clean, prefix+"/") {
			return entry, true
		}
	}
	return Entry{}, false
}

// HostMatches reports whether a host is the approved one, or — for an
// approved "*.example.com" — one name more under it: "acme.example.com", not
// "example.com" or "a.b.example.com".
func HostMatches(approved, host string) bool {
	approved, host = strings.ToLower(approved), strings.ToLower(host)
	if domain, wildcard := strings.CutPrefix(approved, "*."); wildcard {
		name, under := strings.CutSuffix(host, "."+domain)
		return under && name != "" && !strings.Contains(name, ".")
	}
	return approved == host
}

// Port is an address's port, its scheme's when it names none.
func Port(address *url.URL) string {
	if port := address.Port(); port != "" {
		return port
	}
	if strings.EqualFold(address.Scheme, "http") {
		return "80"
	}
	return "443"
}

// Headers keeps the app's headers but those a relay mustn't pass, filling
// each {{secret:NAME}} and {{oauth:KEY}} the entry declares; carrying names
// the headers a secret went into.
func Headers(raw map[string]string, entry Entry, secret func(string) (string, bool), signIn func(string) (string, error),
	denied error) (http.Header, map[string]bool, error) {
	headers, carrying := http.Header{}, map[string]bool{}
	if len(raw) > 50 {
		return nil, nil, fmt.Errorf("%w: at most 50 headers", denied)
	}
	for name, value := range raw {
		lower := strings.ToLower(strings.TrimSpace(name))
		if lower == "" || droppedHeaders[lower] || strings.HasPrefix(lower, "proxy-") || strings.HasPrefix(lower, "x-forwarded-") {
			continue
		}
		if len(value) > 8192 || strings.ContainsAny(value, "\r\n") {
			return nil, nil, fmt.Errorf("%w: header %s is too long or has line breaks", denied, name)
		}
		var missing error
		value = oauthPattern.ReplaceAllStringFunc(value, func(match string) string {
			key := oauthPattern.FindStringSubmatch(match)[1]
			if !oneOf(key, entry.OAuth) {
				missing = fmt.Errorf("%w: this address doesn't take the %s login", denied, key)
				return ""
			}
			token, err := signIn(key)
			if err != nil {
				missing = err
				return ""
			}
			carrying[http.CanonicalHeaderKey(lower)] = true
			return token
		})
		if missing != nil {
			return nil, nil, missing
		}
		filled := secretPattern.ReplaceAllStringFunc(value, func(match string) string {
			name := secretPattern.FindStringSubmatch(match)[1]
			value, set := "", false
			if oneOf(name, entry.Secrets) {
				value, set = secret(name)
			}
			if !set {
				missing = fmt.Errorf("%w: secret %s isn't set for this address", denied, name)
				return ""
			}
			carrying[http.CanonicalHeaderKey(lower)] = true
			return value
		})
		if missing != nil {
			return nil, nil, missing
		}
		if strings.Contains(filled, "{{secret:") || strings.Contains(filled, "{{oauth:") {
			return nil, nil, fmt.Errorf("%w: header %s names a secret or login in the wrong form", denied, name)
		}
		headers.Set(name, filled)
	}
	return headers, carrying, nil
}

// send makes one request, on a connection that reaches only what the entry
// allows: an entry approved for the private network goes there directly, the
// rest by the proxy in force, the destination checked first.
func send(ctx context.Context, entry Entry, method string, target *url.URL, headers http.Header, body []byte, refusals Errors) (*http.Response, error) {
	// outward: an entry approved for the private network goes there directly once netproxy.Guard lets the host; the rest go by PublicProxy, which goes by netproxy.ForRequest.
	transport := &http.Transport{ // outward: as the line above says
		Proxy: func(request *http.Request) (*url.URL, error) {
			if entry.PrivateNetwork {
				return nil, netproxy.Guard(request.Context(), request.URL.Hostname())
			}
			return PublicProxy(request)
		},
		DisableKeepAlives:     true,
		ResponseHeaderTimeout: Timeout,
		TLSHandshakeTimeout:   10 * time.Second,
		TLSClientConfig:       tlsConfig,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return DialContext(ctx, network, address, entry.PrivateNetwork)
		},
	}
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(ctx, method, target.String(), bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", refusals.Denied, err)
	}
	request.Header = headers.Clone()
	request.Header.Set("User-Agent", "Leafen-App-Relay")
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(err, ErrUnsafeDestination) {
			reason := "a place apps may not reach"
			if refused := new(UnreachableError); errors.As(err, &refused) {
				reason = refused.Reason
			}
			return nil, fmt.Errorf("%w: the address reaches %s", refusals.Denied, reason)
		}
		return nil, fmt.Errorf("%w: %v", refusals.Failed, errors.Unwrap(err))
	}
	return response, nil
}

// PublicProxy is the proxy in force for a destination that resolves here to
// public addresses, or doesn't resolve here at all — a company network may
// leave names out to its proxy alone. A name that resolves here to another
// address is refused, and so is the proxy itself as a destination.
func PublicProxy(request *http.Request) (*url.URL, error) {
	proxy, err := netproxy.ForRequest(request)
	host := request.URL.Hostname()
	if err != nil || proxy == nil {
		port := request.URL.Port()
		if port == "" {
			port = map[string]string{"http": "80", "https": "443"}[request.URL.Scheme]
		}
		if netproxy.IsProxy(net.JoinHostPort(host, port)) {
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
func DialContext(ctx context.Context, network, address string, private bool) (net.Conn, error) {
	// The proxy in force, the destination checked first (PublicProxy).
	if !private && netproxy.IsProxy(address) {
		return dial(ctx, network, address)
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, ErrUnsafeDestination
	}
	if err := netproxy.Guard(ctx, host); err != nil {
		return nil, err
	}
	addresses := []netip.Addr{}
	if literal, parseErr := netip.ParseAddr(host); parseErr == nil {
		addresses = append(addresses, literal)
	} else if addresses, err = lookup(ctx, "ip", host); err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, ErrUnsafeDestination
	}
	for _, candidate := range addresses {
		if !Allowed(candidate, port, private) {
			return nil, &UnreachableError{Reason: Refusal(candidate, port, private)}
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

// answer reads at most the answer's bound and masks any of the call's
// secrets it holds.
func answer(response *http.Response, masked map[string]string, record *Record, failed error) (Response, error) {
	record.Status = response.StatusCode
	body, err := io.ReadAll(io.LimitReader(response.Body, MaxResponseBytes+1))
	if err != nil {
		record.Outcome = "failed"
		return Response{}, fmt.Errorf("%w: the answer broke off", failed)
	}
	record.ResponseBytes = len(body)
	if len(body) > MaxResponseBytes {
		record.Outcome = "failed"
		return Response{}, fmt.Errorf("%w: the answer is larger than %d bytes", failed, MaxResponseBytes)
	}
	mask := Masker(masked)
	headers := map[string]string{}
	for name, values := range response.Header {
		lower := strings.ToLower(name)
		if droppedHeaders[lower] {
			continue
		}
		headers[lower] = string(mask([]byte(strings.Join(values, ", "))))
	}
	body = mask(body)
	out := Response{Status: response.StatusCode, Headers: headers}
	if utf8.Valid(body) {
		out.Body = string(body)
	} else {
		out.Body, out.BodyBase64 = base64.StdEncoding.EncodeToString(body), true
	}
	record.Outcome = "ok"
	return out, nil
}

// Masker hides each of the values given — four characters or more — where
// they come back.
func Masker(values map[string]string) func([]byte) []byte {
	return func(text []byte) []byte {
		for _, value := range values {
			if len(value) >= 4 {
				text = bytes.ReplaceAll(text, []byte(value), []byte("[secret]"))
			}
		}
		return text
	}
}

func oneOf(value string, list []string) bool {
	for _, each := range list {
		if each == value {
			return true
		}
	}
	return false
}
