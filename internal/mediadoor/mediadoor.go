// Package mediadoor lets a call's sound and pictures come in where the
// server's pages do: at its one public address, with no port, address or
// certificate more to set up. A browser that can't reach the server's media
// straight asks a TURN server for a way there; the server is one itself,
// behind the same door as its pages. A connection that begins as TURN's do
// is handed to whoever keeps calls (Open); every other goes on as before.
//
// Whoever listens where people reach the server wraps its listener in Split,
// after the TLS when the address has it: the server's own listener, and its
// public address's. While nobody keeps calls, as in a server without the
// messenger or with no huddle going on, Split isn't there: each connection
// and each error is the listener's own. It asks for each connection, so
// calls come and go without the server listening anew.
//
// While calls are kept, a connection costs no wait, no reader and no memory
// more: how it begins is seen as its server first reads it, in that server's
// own time. One whose TLS agreed on what is spoken (ALPN), as browsers' for
// pages do, goes on just as it came, so HTTP/2 does too; TURN's agree on
// nothing. Where a proxy that reads only HTTP stands before the server no
// such connection comes through, and calls go by another way.
package mediadoor

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// keeper is who takes the connections that are a call's.
var keeper atomic.Pointer[func(net.Conn)]

// Open has a call's connections handed to take from now on, and nobody's
// once what it answers is called.
func Open(take func(net.Conn)) (closed func()) {
	keeper.Store(&take)
	return func() { keeper.CompareAndSwap(&take, nil) }
}

// Kept says whether calls are kept in this server now.
func Kept() bool { return keeper.Load() != nil }

// agreeing is how long a connection has for its TLS.
const agreeing = 10 * time.Second

// Split is a listener without the connections that are a call's, which go
// to their keeper.
func Split(listener net.Listener) net.Listener {
	return &split{Listener: listener, pages: make(chan net.Conn), failed: make(chan error), closed: make(chan struct{}), ended: make(chan struct{})}
}

type split struct {
	net.Listener
	// apart is whether the listener is read apart from Accept, as it is
	// from the first connection with TLS while calls are kept: one slow to
	// agree on its TLS holds up no other.
	apart   atomic.Bool
	reading sync.Once
	closing sync.Once
	pages   chan net.Conn
	failed  chan error
	// closed is closed by Close, ended once the listener is at its end for
	// good, with why.
	closed, ended chan struct{}
	why           error
}

func (door *split) Accept() (net.Conn, error) {
	if !door.apart.Load() {
		conn, err := door.Listener.Accept()
		if err != nil || !Kept() {
			return conn, err
		}
		secured, ok := conn.(*tls.Conn)
		if !ok {
			return begin(conn), nil
		}
		go door.agree(secured)
		door.reading.Do(func() {
			door.apart.Store(true)
			go door.read()
		})
	}
	select {
	case conn := <-door.pages:
		return conn, nil
	case err := <-door.failed:
		return nil, err
	case <-door.ended:
		return nil, door.why
	}
}

// Close ends the listener.
func (door *split) Close() error {
	door.closing.Do(func() { close(door.closed) })
	return door.Listener.Close()
}

// read takes the listener's connections as Accept's caller would: an error
// is the caller's to weigh — one that passes, as too many files open, is
// waited out by the server, which then asks again —, and nothing more is
// taken before the caller has it.
func (door *split) read() {
	for {
		conn, err := door.Listener.Accept()
		switch {
		case err == nil && Kept():
			if secured, ok := conn.(*tls.Conn); ok {
				go door.agree(secured)
			} else {
				door.page(begin(conn))
			}
		case err == nil:
			door.page(conn)
		case errors.Is(err, net.ErrClosed):
			door.why = err
			close(door.ended)
			return
		default:
			select {
			case door.failed <- err:
			case <-door.closed:
				door.why = net.ErrClosed
				close(door.ended)
				return
			}
		}
	}
}

// agree waits for a connection's TLS, which says whether it is a page's.
func (door *split) agree(secured *tls.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), agreeing)
	err := secured.HandshakeContext(ctx)
	cancel()
	if err != nil {
		_ = secured.Close()
		return
	}
	if said := secured.ConnectionState().NegotiatedProtocol; said != "" && said != TURN {
		door.page(secured)
		return
	}
	door.page(begin(secured))
}

func (door *split) page(conn net.Conn) {
	select {
	case door.pages <- conn:
	case <-door.closed:
		_ = conn.Close()
	case <-door.ended:
		_ = conn.Close()
	}
}

// TURN is what a TURN client may say it speaks as TLS begins (RFC 7443): a
// TLS server in front of Split names it after what its pages speak.
const TURN = "stun.turn"

// headed is how much of a connection tells TURN's.
const headed = 8

// isTURN says whether a connection begins as a STUN message does: two zero
// bits, and the words every one of them carries.
func isTURN(head []byte) bool {
	return len(head) >= headed && head[0]&0xC0 == 0 && head[4] == 0x21 && head[5] == 0x12 && head[6] == 0xA4 && head[7] == 0x42
}

// mayBeTURN says whether one that begins with a byte may be TURN's; no page's
// request begins so.
func mayBeTURN(first byte) bool { return first < 0x04 }

type stateKey struct{}

// Secured has a server of pages, whose listener Split wraps after the TLS,
// know each request's TLS (http.Request.TLS) as it would without Split, for
// a program that says nothing of what it speaks too.
func Secured(server *http.Server) {
	connContext, handler := server.ConnContext, server.Handler
	server.ConnContext = func(ctx context.Context, conn net.Conn) context.Context {
		if connContext != nil {
			ctx = connContext(ctx, conn)
		}
		if _, begun := conn.(*conversation); begun {
			if secured, ok := Came(conn).(*tls.Conn); ok {
				state := secured.ConnectionState()
				ctx = context.WithValue(ctx, stateKey{}, &state)
			}
		}
		return ctx
	}
	server.Handler = http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.TLS == nil {
			request.TLS, _ = request.Context().Value(stateKey{}).(*tls.ConnectionState)
		}
		handler.ServeHTTP(response, request)
	})
}
