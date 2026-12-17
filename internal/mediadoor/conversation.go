package mediadoor

import (
	"io"
	"net"
	"sync/atomic"
	"time"
)

// conversation is a connection nobody read yet: as its server first does,
// it is the server's, or, beginning as TURN's do, the calls' keeper's. Its
// server then hears it ended, and nothing the server does reaches it more.
type conversation struct {
	net.Conn
	// known is whether how it begins was seen, left what was read of it
	// that its server hasn't taken yet: its server reads it alone.
	known bool
	left  []byte
	// gone is whether it went to the keeper.
	gone atomic.Bool
}

// streamed is a conversation whose connection sends a file itself.
type streamed struct {
	*conversation
	files io.ReaderFrom
}

// ReadFrom sends what a reader has as the connection itself would: the
// system sends a file without the server reading it.
func (one *streamed) ReadFrom(from io.Reader) (int64, error) {
	if one.gone.Load() {
		return 0, net.ErrClosed
	}
	return one.files.ReadFrom(from)
}

func begin(conn net.Conn) net.Conn {
	one := &conversation{Conn: conn}
	if files, ok := conn.(io.ReaderFrom); ok {
		return &streamed{one, files}
	}
	return one
}

// Came is a connection as the listener inside Split accepted it, for
// whoever asks where it came from.
func Came(conn net.Conn) net.Conn {
	switch one := conn.(type) {
	case *conversation:
		return one.Conn
	case *streamed:
		return one.Conn
	}
	return conn
}

func (one *conversation) Read(into []byte) (int, error) {
	if len(one.left) > 0 {
		n := copy(into, one.left)
		one.left = one.left[n:]
		return n, nil
	}
	if one.gone.Load() {
		return 0, io.EOF
	}
	if one.known || len(into) == 0 {
		return one.Conn.Read(into)
	}
	n, err := one.Conn.Read(into)
	if n == 0 {
		return n, err
	}
	one.known = true
	take := keeper.Load()
	if take == nil || !mayBeTURN(into[0]) {
		return n, err
	}
	head := append(make([]byte, 0, max(n, headed)), into[:n]...)
	if err == nil && n < headed {
		var more int
		more, err = io.ReadFull(one.Conn, head[n:headed])
		head = head[:n+more]
	}
	if err != nil || !isTURN(head) {
		copied := copy(into, head)
		one.left = head[copied:]
		return copied, nil
	}
	one.gone.Store(true)
	// The server's own patience with a request is nothing to a call.
	_ = one.Conn.SetDeadline(time.Time{})
	go (*take)(&taken{Conn: one.Conn, left: head})
	return 0, io.EOF
}

func (one *conversation) Write(words []byte) (int, error) {
	if one.gone.Load() {
		return 0, net.ErrClosed
	}
	return one.Conn.Write(words)
}

func (one *conversation) Close() error {
	if one.gone.Load() {
		return nil
	}
	return one.Conn.Close()
}

func (one *conversation) SetDeadline(at time.Time) error {
	if one.gone.Load() {
		return nil
	}
	return one.Conn.SetDeadline(at)
}

func (one *conversation) SetReadDeadline(at time.Time) error {
	if one.gone.Load() {
		return nil
	}
	return one.Conn.SetReadDeadline(at)
}

func (one *conversation) SetWriteDeadline(at time.Time) error {
	if one.gone.Load() {
		return nil
	}
	return one.Conn.SetWriteDeadline(at)
}

// taken is a connection as the keeper has it, from its first byte.
type taken struct {
	net.Conn
	left []byte
}

func (one *taken) Read(into []byte) (int, error) {
	if len(one.left) > 0 {
		n := copy(into, one.left)
		one.left = one.left[n:]
		return n, nil
	}
	return one.Conn.Read(into)
}
