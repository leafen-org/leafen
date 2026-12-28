package outbound

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/netproxy"
)

// One request of a call through the relay (relay.go): its headers with what
// fills them, the connection it goes by, and what comes back, masked and bounded.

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
			if !oneOf(keyOf(key), entry.OAuth) {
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
				missing = refuse(denied, WhyNotSet, "secret %s isn't set for this address", name)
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
func send(ctx context.Context, entry Entry, method string, target *url.URL, headers http.Header, body []byte, agent string, refusals Errors) (*http.Response, error) {
	// outward: an entry approved for the private network goes there directly once netproxy.Guard lets the host; the rest go by PublicProxy, which goes by netproxy.ForRequest.
	byTLS := "" // the proxy to meet by TLS first (Trust.apart)
	went := &way{}
	transport := &http.Transport{ // outward: as the line above says
		Proxy: func(request *http.Request) (*url.URL, error) {
			if entry.PrivateNetwork {
				return nil, netproxy.Guard(request.Context(), request.URL.Hostname())
			}
			proxy, err := PublicProxy(request)
			proxy, byTLS = entry.Trust.apart(proxy)
			went.proxied, went.proxyTLS = proxy != nil, proxy != nil && proxy.Scheme == "https"
			return proxy, err
		},
		DisableKeepAlives: true,
		// How long an answer may take is ctx's to say: a call that carries a file has longer (Call.bounds).
		TLSHandshakeTimeout: 10 * time.Second,
		TLSClientConfig:     entry.Trust.by(tlsConfig),
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			// The proxy in force, which PublicProxy gave once it had looked at
			// the destination: a destination that is the proxy itself it refused.
			if !entry.PrivateNetwork && netproxy.IsProxy(address) {
				conn, err := dial(ctx, network, address)
				return met(ctx, conn, err, byTLS)
			}
			return DialContext(ctx, network, address, entry.PrivateNetwork)
		},
	}
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(went.watched(ctx), method, target.String(), bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", refusals.Denied, err)
	}
	request.Header = headers.Clone()
	request.Header.Set("User-Agent", cmp.Or(agent, agentName))
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(err, ErrUnsafeDestination) {
			if entry.listed() {
				return nil, refuse(refusals.Denied, WhyClosed, "%s", entry.unsafe(err))
			}
			return nil, fmt.Errorf("%w: %s", refusals.Denied, entry.unsafe(err))
		}
		if atProxy(err) {
			return nil, refuse(refusals.Failed, WhyFailed, "%s", noWayOut)
		}
		if no := entry.Trust.certificateNo(err, target.Hostname(), entry.Setting != ""); no != "" {
			return nil, caused(CauseTLS, refuse(refusals.Failed, WhyCertificate, "%s", no))
		}
		return nil, caused(went.cause(err), refuse(refusals.Failed, WhyFailed, "%s", plainly(errors.Unwrap(err))))
	}
	return response, nil
}

// answer reads at most the answer's bound and masks any of the call's
// secrets it holds.
func answer(response *http.Response, masked map[string]string, record *Record, failed error) (Response, error) {
	record.Status = response.StatusCode
	body, err := io.ReadAll(io.LimitReader(response.Body, MaxResponseBytes+1))
	if err != nil {
		record.Outcome = "failed"
		return Response{}, caused((&way{}).cause(err), refuse(failed, WhyFailed, "the answer broke off"))
	}
	record.ResponseBytes = len(body)
	if len(body) > MaxResponseBytes {
		record.Outcome = "failed"
		return Response{}, refuse(failed, WhySize, "the answer is larger than %d bytes", MaxResponseBytes)
	}
	body = Masker(masked)(body)
	out := Response{Status: response.StatusCode, Headers: maskedHeaders(response.Header, masked)}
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
