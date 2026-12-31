package app

import (
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"

	"leafen.org/leafen/internal/mediadoor"
	"leafen.org/leafen/internal/sendroom"
)

// The server's own port takes HTTPS too while the administrator's address
// is served on it: a container publishes that one port (compose.yaml), so an
// address whose certificate Leafen serves itself — one it got by itself
// above all (server_address_acme.go) — is reached there with nothing added
// to the container, the router sending outside port 443 to the port the
// host publishes. Each connection's first byte tells which it is: a TLS
// handshake goes to the address's HTTPS, anything else to the server as
// before. While no address is served on the port, connections pass straight
// through, unread.

// sharedPortFirstByteWait is how long a connection on the shared port may
// wait before saying anything, while HTTPS is served there.
const sharedPortFirstByteWait = 30 * time.Second

// tlsHandshakeRecord is the first byte of a TLS connection.
const tlsHandshakeRecord = 0x16

// sharedServerPort is the server's own listener as it hands connections on.
type sharedServerPort struct {
	mu    sync.Mutex
	taker *sharedPortConns
}

var serverSharedPort = &sharedServerPort{}

// takeTLS hands the port's TLS connections to the listener it returns,
// until that is closed; refused while another holds them.
func (port *sharedServerPort) takeTLS(address net.Addr) (*sharedPortConns, error) {
	port.mu.Lock()
	defer port.mu.Unlock()
	if port.taker != nil && !port.taker.isClosed() {
		return nil, errors.New("HTTPS on the server's own port is served already")
	}
	port.taker = &sharedPortConns{conns: make(chan net.Conn), done: make(chan struct{}), address: address}
	return port.taker, nil
}

func (port *sharedServerPort) current() *sharedPortConns {
	port.mu.Lock()
	defer port.mu.Unlock()
	if port.taker == nil || port.taker.isClosed() {
		return nil
	}
	return port.taker
}

// sharedPortConns is the address's HTTPS listener on the shared port: the
// connections that began a TLS handshake, still to be read.
type sharedPortConns struct {
	conns   chan net.Conn
	done    chan struct{}
	once    sync.Once
	address net.Addr
}

func (conns *sharedPortConns) Accept() (net.Conn, error) {
	select {
	case conn := <-conns.conns:
		return conn, nil
	case <-conns.done:
		return nil, net.ErrClosed
	}
}

func (conns *sharedPortConns) Close() error {
	conns.once.Do(func() { close(conns.done) })
	return nil
}

func (conns *sharedPortConns) Addr() net.Addr { return conns.address }

func (conns *sharedPortConns) isClosed() bool {
	select {
	case <-conns.done:
		return true
	default:
		return false
	}
}

// give hands a connection on, false once the listener closed.
func (conns *sharedPortConns) give(conn net.Conn) bool {
	select {
	case conns.conns <- conn:
		return true
	case <-conns.done:
		return false
	}
}

// sharedPortListener is the server's listener, sorting each connection by
// its first byte while HTTPS is served on the port.
type sharedPortListener struct {
	inner    net.Listener
	port     *sharedServerPort
	accepted chan net.Conn
	closed   chan struct{}
	once     sync.Once
	// failed is closed when the inner listener stopped for good, with why.
	failed chan struct{}
	err    error
}

func newSharedPortListener(inner net.Listener, port *sharedServerPort) *sharedPortListener {
	listener := &sharedPortListener{inner: inner, port: port, accepted: make(chan net.Conn),
		closed: make(chan struct{}), failed: make(chan struct{})}
	go listener.acceptAll()
	return listener
}

// acceptAll takes the inner listener's connections; a failure that passes
// (too many files open) is waited out as the server's Serve waits it out,
// from 5 ms doubling to a second.
func (listener *sharedPortListener) acceptAll() {
	wait := time.Duration(0)
	for {
		conn, err := listener.inner.Accept()
		if err != nil {
			if temporary, ok := err.(interface{ Temporary() bool }); ok && temporary.Temporary() && !errors.Is(err, net.ErrClosed) {
				wait = min(max(wait*2, 5*time.Millisecond), time.Second)
				select {
				case <-listener.closed:
					return
				case <-time.After(wait):
				}
				continue
			}
			listener.err = err
			close(listener.failed)
			return
		}
		wait = 0
		if listener.port.current() == nil {
			listener.deliver(conn)
			continue
		}
		// A defect in sorting one connection closes it alone (panic_guard.go).
		go func() {
			if guardedError(nil, "shared port", func() error { listener.sort(conn); return nil }) != nil {
				_ = conn.Close()
			}
		}()
	}
}

// sort reads a connection's first byte and hands it on by it.
func (listener *sharedPortListener) sort(conn net.Conn) {
	first := make([]byte, 1)
	_ = conn.SetReadDeadline(time.Now().Add(sharedPortFirstByteWait))
	if _, err := io.ReadFull(conn, first); err != nil {
		_ = conn.Close()
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	peeked := &peekedConn{Conn: conn, first: first}
	if first[0] == tlsHandshakeRecord {
		if taker := listener.port.current(); taker != nil && taker.give(peeked) {
			return
		}
	}
	listener.deliver(peeked)
}

func (listener *sharedPortListener) deliver(conn net.Conn) {
	select {
	case listener.accepted <- conn:
	case <-listener.closed:
		_ = conn.Close()
	}
}

func (listener *sharedPortListener) Accept() (net.Conn, error) {
	select {
	case conn := <-listener.accepted:
		return conn, nil
	case <-listener.closed:
		return nil, net.ErrClosed
	case <-listener.failed:
		return nil, listener.err
	}
}

func (listener *sharedPortListener) Close() error {
	listener.once.Do(func() { close(listener.closed) })
	return listener.inner.Close()
}

func (listener *sharedPortListener) Addr() net.Addr { return listener.inner.Addr() }

// peekedConn gives back the byte read first before the rest.
type peekedConn struct {
	net.Conn
	first []byte
}

func (conn *peekedConn) Read(buffer []byte) (int, error) {
	if len(conn.first) > 0 {
		n := copy(buffer, conn.first)
		conn.first = conn.first[n:]
		return n, nil
	}
	return conn.Conn.Read(buffer)
}

// registerSharedServerPort wraps the server's listener as the last part of
// its start, after whatever handed it one (the desktop app's, a migration's
// answer, schema_migration_answer.go).
func registerSharedServerPort(app core.App) {
	app.OnServe().Bind(&hook.Handler[*core.ServeEvent]{
		Id:       "leafenSharedServerPort",
		Priority: 1 << 21,
		Func: func(event *core.ServeEvent) error {
			if event.Listener == nil {
				address := ":http"
				if event.Server != nil && event.Server.Addr != "" {
					address = event.Server.Addr
				}
				listener, err := net.Listen("tcp", address)
				if err != nil {
					return err
				}
				event.Listener = listener
			}
			sendroom.Allow(sendRoomPlanned())
			event.Listener = mediadoor.Split(newSharedPortListener(sendroom.Keep(event.Listener), serverSharedPort))
			return event.Next()
		},
	})
}
