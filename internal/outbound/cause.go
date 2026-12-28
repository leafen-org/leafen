package outbound

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http/httptrace"
	"net/netip"
	"strings"
	"sync/atomic"
	"syscall"
)

// What stood in a call's way, beside why it was refused (refused.go): an app
// that watches sites tells one whose name is gone from one that takes no
// connection, and one that asks an address of http knows to ask by https. A
// cause is said only where it is known. What a proxy the server goes by says
// of a place isn't that place's own word, so past one a call that came to
// nothing mostly has no cause, and a name that leads inside the server's
// network has the one a name of no one's has.
const (
	// CauseDNS: this server finds no address by the name, or none an app is told of.
	CauseDNS = "dns"
	// CauseRefused: the place takes no connection.
	CauseRefused = "refused"
	// CauseTimeout: the time ran out before the answer was whole.
	CauseTimeout = "timeout"
	// CauseTLS: the connection couldn't be made secure, its certificate among the reasons.
	CauseTLS = "tls"
	// CauseReset: the connection broke off.
	CauseReset = "reset"
	// CauseHTTP and CausePort: the address is one of http, or at another port, and the app may reach the place by the one it left.
	CauseHTTP = "http"
	CausePort = "port"
	// CauseRedirects: more redirects than are followed, or one to no address.
	CauseRedirects = "redirects"
)

// caused gives a refusal its cause, "" for one not known.
func caused(cause string, refusal error) error {
	if named := (*Refused)(nil); errors.As(refusal, &named) {
		named.Cause = cause
	}
	return refusal
}

// unfound is a name that leads nowhere this server finds. What the lookup said
// names the server it asked, which is no app's to learn.
type unfound struct{ err error }

func (none *unfound) Error() string { return "this server finds no address by that name" }
func (none *unfound) Unwrap() error { return none.err }

// found looks a name up. Where the time ran out meanwhile, that is all that is
// known: not that the name is no one's.
func found(ctx context.Context, host string) ([]netip.Addr, error) {
	addresses, err := lookup(ctx, "ip", host)
	switch over := ctx.Err(); {
	case err != nil && over != nil:
		return nil, over
	case err != nil:
		return nil, &unfound{err}
	}
	return addresses, nil
}

// way is how one request goes, as far as it came.
type way struct {
	// proxied says it goes by the server's proxy, and proxyTLS that the proxy itself is met by TLS.
	proxied, proxyTLS bool
	// secured counts the connections made secure, and broke says one couldn't be.
	secured atomic.Int32
	broke   atomic.Bool
}

// watched is a context a request goes by that says how it went.
func (gone *way) watched(ctx context.Context) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
		if err != nil {
			gone.broke.Store(true)
		} else {
			gone.secured.Add(1)
		}
	}})
}

// there says the connection with the place itself is made, not that with the proxy alone.
func (gone *way) there() bool {
	return !gone.proxied || gone.secured.Load() > 1 || gone.secured.Load() == 1 && !gone.proxyTLS
}

// noWayOut is what an app is told where the proxy doesn't let its call out: not
// where that is, which is the server's own.
const noWayOut = "this server goes out by a proxy, and couldn't go by it"

// atProxy says a request got no further than the server's own proxy.
func atProxy(err error) bool {
	met := (*net.OpError)(nil)
	return errors.As(err, &met) && met.Op == "proxyconnect"
}

// plainly is what a request that came to nothing says of it. A connection's own
// words name this server's address beside the place's, and that is no app's to learn.
func plainly(err error) string {
	said, met := err.Error(), (*net.OpError)(nil)
	if errors.As(err, &met) && met.Source != nil {
		own := " " + met.Source.String()
		said = strings.ReplaceAll(strings.ReplaceAll(said, own+"->", " "), own, "")
	}
	return said
}

// cause is what stood in a request's way, "" where that isn't known.
func (gone *way) cause(err error) string {
	none, wrong := (*unfound)(nil), (*tls.CertificateVerificationError)(nil)
	turnedAway := errors.As(err, &wrong) || within(err, func(err error) bool {
		met, ok := err.(*net.OpError)
		return ok && met.Op == "remote error" // what the other side says as TLS
	})
	switch {
	case atProxy(err):
		return ""
	case errors.As(err, &none):
		return CauseDNS
	case within(err, ranOut):
		return CauseTimeout
	case turnedAway:
		return CauseTLS
	case !gone.there():
		return ""
	case within(err, func(err error) bool { return isErrno(err, syscall.ECONNREFUSED, 10061) }):
		return CauseRefused
	case within(err, brokeOff):
		return CauseReset
	case gone.broke.Load():
		return CauseTLS
	}
	return ""
}

func ranOut(err error) bool {
	over, ok := err.(interface{ Timeout() bool })
	return ok && over.Timeout()
}

func brokeOff(err error) bool {
	return err == io.EOF || err == io.ErrUnexpectedEOF || isErrno(err, syscall.ECONNRESET, 10054) || isErrno(err, syscall.ECONNABORTED, 10053) || err == syscall.EPIPE
}

// isErrno says an error is a system's, by its number or by the one Windows' sockets have for it.
func isErrno(err error, unix, windows syscall.Errno) bool {
	number, ok := err.(syscall.Errno)
	return ok && (number == unix || number == windows)
}

// within says whether an error, or any it is made of, is such a one: a place
// with several addresses fails with an error for each.
func within(err error, is func(error) bool) bool {
	if err == nil {
		return false
	}
	if is(err) {
		return true
	}
	switch more := err.(type) {
	case interface{ Unwrap() error }:
		return within(more.Unwrap(), is)
	case interface{ Unwrap() []error }:
		for _, each := range more.Unwrap() {
			if within(each, is) {
				return true
			}
		}
	}
	return false
}
