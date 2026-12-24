package messenger

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"syscall"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/netproxy"
	"leafen.org/leafen/internal/outbound"
)

// Requests to an app's own addresses, as an app written for the Events API
// expects them: signed with the app's signing secret, answered within three
// seconds, never following a redirect — and only to addresses plainly on the
// internet, so an app's maker can't have the server ask things of its own
// network. A bot inside that network is told over a connection it opens (Socket
// Mode).

// appWait is how long an app has to answer, which apps are written to.
const appWait = 3 * time.Second

var errNotPublic = errors.New("messenger: the address isn't on the internet")

// newAppClient makes the client apps are asked with; mayReach says which
// addresses it connects to.
func newAppClient(mayReach func(netip.Addr) bool) *http.Client {
	return &http.Client{
		Transport:     reachingTransport(mayReach, appWait),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// reachingTransport connects only to the addresses mayReach says, by the
// address it connects to and not only by the name, waiting wait for each
// connection.
func reachingTransport(mayReach func(netip.Addr) bool, wait time.Duration) *http.Transport {
	dialer := &net.Dialer{Timeout: wait, Control: func(_, address string, _ syscall.RawConn) error {
		at, err := netip.ParseAddrPort(address)
		if err != nil || !mayReach(at.Addr()) {
			return errNotPublic
		}
		return nil
	}}
	// Through a proxy the messenger doesn't connect itself: what a name is
	// here is looked at first.
	proxied := func(request *http.Request) (*url.URL, error) {
		proxy, err := netproxy.ForRequest(request)
		if err != nil || proxy == nil {
			// The proxy itself is no app's address: what is dialed as it is
			// below is the proxy, its destination looked at here.
			if err == nil && netproxy.IsProxy(net.JoinHostPort(request.URL.Hostname(), outbound.Port(request.URL))) {
				err = errNotPublic
			}
			return nil, err
		}
		addresses, err := net.DefaultResolver.LookupNetIP(request.Context(), "ip", request.URL.Hostname())
		for _, address := range addresses {
			if err == nil && !mayReach(address) {
				return nil, errNotPublic
			}
		}
		return proxy, nil
	}
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		if netproxy.IsProxy(address) {
			return (&net.Dialer{Timeout: wait}).DialContext(ctx, network, address) // outward: the proxy in force, which proxied gave by netproxy.ForRequest
		}
		return dialer.DialContext(ctx, network, address)
	}
	// outward: proxied goes by netproxy.ForRequest, after looking at what the name is.
	return &http.Transport{Proxy: proxied, DialContext: dial, TLSHandshakeTimeout: wait, MaxIdleConnsPerHost: 2, IdleConnTimeout: time.Minute, ForceAttemptHTTP2: true}
}

// mostAnswer is the most an app's answer carries.
const mostAnswer = 1 << 20

// asked is what an app answered.
type asked struct {
	status int
	body   []byte
	header http.Header
}

// request posts a body to one of an app's addresses, signed as the Events API
// signs its requests.
func (w *web) request(ctx context.Context, app store.App, address, contentType string, body []byte, more http.Header) (asked, error) {
	secret, err := w.opened(app.SigningSecret)
	if err != nil {
		return asked{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, appWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return asked{}, err
	}
	for name, values := range more {
		request.Header[name] = values
	}
	stamp := strconv.FormatInt(w.now().Unix(), 10)
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("User-Agent", "Leafenbot 1.0 (+https://leafen.org)")
	request.Header.Set("X-Slack-Request-Timestamp", stamp)
	request.Header.Set("X-Slack-Signature", sign(secret, stamp, body))
	response, err := w.appClient.Do(request)
	if err != nil {
		return asked{}, err
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(response.Body, mostAnswer))
	return asked{status: response.StatusCode, body: answer, header: response.Header}, err
}

// sign is the signature an app checks a request of the messenger's by.
func sign(secret, stamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v0:" + stamp + ":"))
	mac.Write(body)
	return "v0=" + hex.EncodeToString(mac.Sum(nil))
}

// appRefusal is why an app gave nothing back, as whoever asked it is told.
func appRefusal(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errNoSocket), errors.Is(err, errNotPublic):
		return slackapi.Refuse("app_not_listening")
	case errors.Is(err, store.ErrSealed):
		return err
	}
	return slackapi.Refuse("app_did_not_answer")
}
