package liveline

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// inside is the server reached from within its own process: a WebSocket
// opened to it is one like any other to whatever takes it, only its
// connection is in memory. It comes from where the request it is opened for
// came from, with that request's headers, so whatever decides by who asks —
// the sign-in, the page's origin, the limits, the address the server is
// reached at — decides as it would of a WebSocket that came by itself.
type inside struct {
	server *http.Server
	comes  chan net.Conn
	ended  chan struct{}
	once   sync.Once
}

// arrival is the request a line is opened for, as far as the line's own
// opening is one like it.
type arrival struct {
	header        http.Header
	host          string
	from, through net.Addr
	tls           *tls.ConnectionState
}

type arrivalKey struct{}

// Within says whether a request is a line's own opening, from within the server.
func Within(request *http.Request) bool {
	_, within := request.Context().Value(arrivalKey{}).(arrival)
	return within
}

// handshakeWait is how long the server may take to open a WebSocket: longer
// than a screen waits for one (web/src/lib/pageRoomLiveness.ts).
const handshakeWait = 60 * time.Second

// notCarried are the headers of a request that are its own connection's or
// its body's, not of what it opens.
var notCarried = []string{"Connection", "Upgrade", "Keep-Alive", "Te", "Trailer", "Transfer-Encoding", "Content-Type", "Content-Length",
	"Content-Encoding", "Accept-Encoding", "Expect", "Range", "Sec-Websocket-Key", "Sec-Websocket-Version", "Sec-Websocket-Protocol",
	"Sec-Websocket-Extensions", "Sec-Fetch-Mode", "Sec-Fetch-Dest"}

func arrivalOf(request *http.Request) arrival {
	header := request.Header.Clone()
	for _, name := range notCarried {
		header.Del(name)
	}
	through, _ := request.Context().Value(http.LocalAddrContextKey).(net.Addr)
	return arrival{header: header, host: request.Host, from: address(request.RemoteAddr), through: through, tls: request.TLS}
}

// address is a connection's end as its request names it.
type address string

func (address) Network() string    { return "tcp" }
func (end address) String() string { return string(end) }

// arrivedConn is the server's end of a connection in memory, whose ends are
// the ones of the request it is opened for.
type arrivedConn struct {
	net.Conn
	arrival arrival
}

func (conn *arrivedConn) RemoteAddr() net.Addr { return conn.arrival.from }

func (conn *arrivedConn) LocalAddr() net.Addr {
	if conn.arrival.through != nil {
		return conn.arrival.through
	}
	return conn.Conn.LocalAddr()
}

func newInside(handler http.Handler) *inside {
	within := &inside{comes: make(chan net.Conn), ended: make(chan struct{})}
	within.server = &http.Server{
		Handler: http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			came, _ := request.Context().Value(arrivalKey{}).(arrival)
			request.TLS = came.tls
			handler.ServeHTTP(response, request)
		}),
		ConnContext: func(ctx context.Context, conn net.Conn) context.Context {
			if arrived, ok := conn.(*arrivedConn); ok {
				return context.WithValue(ctx, arrivalKey{}, arrived.arrival)
			}
			return ctx
		},
		ReadHeaderTimeout: handshakeWait,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	go func() { _ = within.server.Serve(within) }()
	return within
}

// Accept, Close and Addr make it the listener its server serves.
func (within *inside) Accept() (net.Conn, error) {
	select {
	case conn := <-within.comes:
		return conn, nil
	case <-within.ended:
		return nil, net.ErrClosed
	}
}

func (within *inside) Close() error {
	within.once.Do(func() { close(within.ended) })
	return nil
}

func (within *inside) Addr() net.Addr { return address("inside") }

// open opens a WebSocket to path from where came did, offering protocols; its
// status is the server's answer when it doesn't open.
func (within *inside) open(ctx context.Context, came arrival, path string, protocols []string) (*websocket.Conn, int, error) {
	target, err := url.ParseRequestURI(path)
	if err != nil || target.Host != "" || target.Scheme != "" {
		return nil, http.StatusBadRequest, errors.New("not a path of this server's")
	}
	target.Scheme, target.Host = "ws", "inside"
	header := came.header.Clone()
	header.Set("Host", came.host)
	dialer := websocket.Dialer{
		HandshakeTimeout: handshakeWait,
		Subprotocols:     protocols,
		NetDialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			screens, servers := net.Pipe()
			select {
			case within.comes <- &arrivedConn{Conn: servers, arrival: came}:
				return screens, nil
			case <-within.ended:
			case <-ctx.Done():
			}
			_ = screens.Close()
			_ = servers.Close()
			return nil, net.ErrClosed
		},
	}
	conn, answered, err := dialer.DialContext(ctx, target.String(), header)
	if err != nil {
		status := http.StatusBadGateway
		if answered != nil {
			_ = answered.Body.Close()
			status = answered.StatusCode
		}
		return nil, status, err
	}
	return conn, http.StatusSwitchingProtocols, nil
}
