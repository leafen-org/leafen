package messenger

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
)

// The one way out of an app's code run on the server (hosted_run.go). A
// request to the messenger's own address, or to Slack's Web API — the
// address a function file calls unless its app's variables say another —
// is answered here, by the messenger's own handler, as a request from
// outside with no sign-in but what the code sends: the code's tokens are
// this server's, so they never leave it. A request elsewhere goes out only
// to a host the app's manifest lists (outgoing_domains), by https, to
// addresses on the internet alone, looked at again at each redirect; any
// other is refused, saying why.

const (
	// hostedConnect is how long a request out waits to connect; the run's
	// own time bounds the rest.
	hostedConnect = 10 * time.Second
	// hostedRedirects is how many redirects a request follows, as a
	// browser's fetch does.
	hostedRedirects = 20
	// hostedInsideMost is how many requests one app's code, all its runs
	// together, asks of the messenger itself a minute: as many as the server
	// takes of one client from outside, whose limit these requests don't pass
	// through. Past it they are answered as the Web API answers past its own
	// limit.
	hostedInsideMost = 1800
)

// insideCounts are the requests each app's code asked of the messenger
// itself this minute.
type insideCounts struct {
	mu     sync.Mutex
	minute int64
	byApp  map[string]int
}

// take counts one more of an app's, or says how long until the next minute
// lets it.
func (counts *insideCounts) take(app string, now time.Time) (wait time.Duration, taken bool) {
	counts.mu.Lock()
	defer counts.mu.Unlock()
	if minute := now.Unix() / 60; minute != counts.minute || counts.byApp == nil {
		counts.minute, counts.byApp = minute, map[string]int{}
	}
	if counts.byApp[app] >= hostedInsideMost {
		return time.Unix((counts.minute+1)*60, 0).Sub(now), false
	}
	counts.byApp[app]++
	return 0, true
}

// slackAPIHost is Slack's Web API's address, which the messenger answers itself.
const slackAPIHost, slackAPIPath = "slack.com", "/api/"

// hopHeaders are what the code sends that the connection, the server or its
// proxies say themselves, never the code.
var hopHeaders = []string{"Connection", "Keep-Alive", "Proxy-Authorization", "Proxy-Connection", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
	"Host", "Content-Length", "Expect", "Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-Ip"}

// outgoingKey carries the hosts a request out may go to, for its redirects.
type outgoingKey struct{}

// newHostedClient is the client an app's code reaches its outgoing_domains
// with: to addresses mayReach says, each redirect to a host the request may
// go to, by https, with what the code signs in with left behind as it goes
// to another host.
func newHostedClient(mayReach func(netip.Addr) bool) *http.Client {
	return &http.Client{Transport: reachingTransport(mayReach, hostedConnect), CheckRedirect: func(request *http.Request, via []*http.Request) error {
		if len(via) >= hostedRedirects {
			return errors.New("too many redirects")
		}
		allowed, _ := request.Context().Value(outgoingKey{}).(map[string]bool)
		if err := outgoingRefusal(request.URL, allowed); err != nil {
			return err
		}
		if !strings.EqualFold(request.URL.Host, via[len(via)-1].URL.Host) {
			for _, name := range []string{"Authorization", "Cookie", "Proxy-Authorization"} {
				request.Header.Del(name)
			}
		}
		return nil
	}}
}

// outgoingRefusal says why an address isn't one the code may reach, nil for
// one it may.
func outgoingRefusal(address *url.URL, allowed map[string]bool) error {
	host := strings.TrimSuffix(strings.ToLower(address.Hostname()), ".")
	if !allowed[host] {
		return fmt.Errorf("Requires net access to %q: the app's manifest doesn't list it in outgoing_domains", host)
	}
	if address.Scheme != "https" {
		return fmt.Errorf("Requires net access to %q by https: the app's code reaches its outgoing_domains by https only", host)
	}
	return nil
}

// hostedFetch is the way out of an app's code.
func (w *web) hostedFetch(one heardBy) func(context.Context, HostedRequest) (HostedResponse, error) {
	allowed := map[string]bool{}
	for _, domain := range one.manifest.Outgoing {
		// A domain may be written with its scheme, as a manifest may have it.
		if _, rest, cut := strings.Cut(domain, "://"); cut {
			domain = rest
		}
		domain, _, _ = strings.Cut(domain, "/")
		if host := strings.TrimSuffix(strings.ToLower(domain), "."); host != "" {
			allowed[host] = true
		}
	}
	return func(ctx context.Context, asked HostedRequest) (HostedResponse, error) {
		address, err := url.Parse(asked.URL)
		if err != nil || address.Host == "" || address.Scheme != "https" && address.Scheme != "http" {
			return HostedResponse{}, errors.New("only http and https addresses are fetched")
		}
		if target, inside := w.ownAddress(address); inside {
			if wait, taken := w.insideCounts.take(one.app.ID, w.now()); !taken {
				return limited(wait), nil
			}
			return w.hostedInside(ctx, asked, target)
		}
		if err := outgoingRefusal(address, allowed); err != nil {
			return HostedResponse{}, err
		}
		request, err := http.NewRequestWithContext(context.WithValue(ctx, outgoingKey{}, allowed), asked.Method, address.String(), bytes.NewReader(asked.Body))
		if err != nil {
			return HostedResponse{}, err
		}
		copyHeaders(request.Header, asked.Header)
		response, err := w.hostedClient.Do(request)
		if err != nil {
			var refused *url.Error
			if errors.As(err, &refused) {
				err = refused.Err
			}
			if errors.Is(err, errNotPublic) {
				err = fmt.Errorf("Requires net access to %q: it isn't an address on the internet", address.Hostname())
			}
			return HostedResponse{}, err
		}
		came := ""
		if response.Request != nil && response.Request.URL.String() != address.String() {
			came = response.Request.URL.String()
		}
		return HostedResponse{Status: response.StatusCode, Header: response.Header, Body: response.Body, URL: came}, nil
	}
}

// ownAddress is an address as the messenger's own, at the server's address,
// when it is: there, or at Slack's Web API.
func (w *web) ownAddress(address *url.URL) (*url.URL, bool) {
	origin, err := url.Parse(w.origin())
	if err != nil || origin.Host == "" {
		origin = nil
	}
	host := strings.TrimSuffix(strings.ToLower(address.Host), ".")
	if host == slackAPIHost || host == slackAPIHost+":443" {
		rest, api := strings.CutPrefix(address.EscapedPath(), slackAPIPath)
		if !api || address.Scheme != "https" || origin == nil {
			return nil, false
		}
		inside := *origin
		inside.RawPath, inside.Path, inside.RawQuery = Prefix+"api/"+rest, Prefix+"api/"+rest, address.RawQuery
		if unescaped, err := url.PathUnescape(rest); err == nil {
			inside.Path = Prefix + "api/" + unescaped
		}
		return &inside, true
	}
	if origin == nil || !strings.EqualFold(origin.Scheme, address.Scheme) || !sameHost(origin, address) {
		return nil, false
	}
	inside := *address
	inside.Scheme, inside.Host = origin.Scheme, origin.Host
	return &inside, true
}

// sameHost says whether two addresses name one host and port, a port left
// out being its scheme's.
func sameHost(one, other *url.URL) bool {
	port := func(address *url.URL) string {
		if given := address.Port(); given != "" {
			return given
		}
		return map[string]string{"http": "80", "https": "443"}[strings.ToLower(address.Scheme)]
	}
	return strings.EqualFold(strings.TrimSuffix(one.Hostname(), "."), strings.TrimSuffix(other.Hostname(), ".")) && port(one) == port(other)
}

// hostedInside answers a request of the code's to the messenger itself:
// only its own addresses, nothing of a live connection, and nobody signed in
// but by what the request carries.
func (w *web) hostedInside(ctx context.Context, asked HostedRequest, target *url.URL) (HostedResponse, error) {
	if !strings.HasPrefix(target.Path, Prefix) || w.inside == nil {
		return HostedResponse{}, fmt.Errorf("Requires net access to %q: of this server, an app's code reaches only the messenger", target.Host)
	}
	// Nothing of whoever the run is for comes with it — a person who pressed
	// what the function drew is signed in on the request the run began in
	// — nor any cookie: only the tokens the code sends.
	request, err := http.NewRequestWithContext(bare{ctx}, asked.Method, target.String(), bytes.NewReader(asked.Body))
	if err != nil {
		return HostedResponse{}, err
	}
	copyHeaders(request.Header, asked.Header)
	request.Header.Del("Cookie")
	if target.Scheme == "https" {
		// Asked at the server's own address, by the way it is reached.
		request.TLS = &tls.ConnectionState{}
	}
	// The answer goes to the code as it is written, as one from outside
	// would: the engine reads it as it has room, and no more than it takes.
	read, written := io.Pipe()
	answer := &insideAnswer{header: http.Header{}, body: written, head: make(chan struct{})}
	guard.Go("hosted request", func() {
		if !guard.Run("hosted request "+target.Path, func() { w.inside.ServeHTTP(answer, request) }) {
			answer.WriteHeader(http.StatusInternalServerError)
			_ = written.CloseWithError(errors.New("the messenger failed to answer"))
			return
		}
		answer.WriteHeader(http.StatusOK)
		_ = written.Close()
	})
	select {
	case <-answer.head:
	case <-ctx.Done():
		_ = read.CloseWithError(ctx.Err())
		return HostedResponse{}, ctx.Err()
	}
	return HostedResponse{Status: answer.status, Header: answer.sent, Body: read}, nil
}

// limited is the answer of a request past the code's limit, as the Web API's.
func limited(wait time.Duration) HostedResponse {
	header := http.Header{"Content-Type": {"application/json; charset=utf-8"}, "Retry-After": {strconv.Itoa(max(int(wait.Seconds()), 1))}}
	return HostedResponse{Status: http.StatusTooManyRequests, Header: header, Body: io.NopCloser(strings.NewReader(`{"ok":false,"error":"ratelimited"}`))}
}

// copyHeaders copies what the code sends but what only the connection says.
func copyHeaders(to, from http.Header) {
	for name, values := range from {
		to[http.CanonicalHeaderKey(name)] = append([]string(nil), values...)
	}
	for _, name := range hopHeaders {
		to.Del(name)
	}
}

// insideAnswer is what the messenger answers a request of the code's: its
// head once written, then its body as it is.
type insideAnswer struct {
	header http.Header
	body   *io.PipeWriter
	// head is closed once the head is written, with what it was.
	head   chan struct{}
	once   sync.Once
	status int
	sent   http.Header
}

func (answer *insideAnswer) Header() http.Header { return answer.header }

func (answer *insideAnswer) WriteHeader(status int) {
	answer.once.Do(func() {
		answer.status, answer.sent = status, answer.header.Clone()
		close(answer.head)
	})
}

func (answer *insideAnswer) Write(bytes []byte) (int, error) {
	answer.WriteHeader(http.StatusOK)
	return answer.body.Write(bytes)
}

// bare is a context that ends as its parent does and carries none of its
// values — who a request is, above all — but that it is the code's.
type bare struct{ context.Context }

// insideKey marks a request an app's code asks of the messenger itself.
type insideKey struct{}

func (bare) Value(key any) any {
	if key == (insideKey{}) {
		return true
	}
	return nil
}

// fromHostedCode says whether a request is one an app's code asked of the
// messenger itself, which says nothing of the address the server is reached at.
func fromHostedCode(request *http.Request) bool { return request.Context().Value(insideKey{}) != nil }
