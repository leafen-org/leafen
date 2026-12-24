package approoms

import (
	"bufio"
	"net"
	"net/http"
	"sync"
)

// socket keeps the connection a socket took over so it can be cut on its own,
// and whom it brought into which room.
type socket struct {
	http.ResponseWriter
	name, ticket string
	grant        Grant
	// gone says it is out of its room's counts, the hub's lock held.
	gone bool

	mu      sync.Mutex
	conn    net.Conn
	cut     bool
	dropped bool
}

// ended is told that the connection ended, whether its screen closed it.
func (held *socket) ended(closed bool) {
	held.mu.Lock()
	defer held.mu.Unlock()
	held.dropped = !closed
}

// lost says the connection dropped: its screen didn't close it, nor was it
// cut here.
func (held *socket) lost() bool {
	held.mu.Lock()
	defer held.mu.Unlock()
	return held.dropped && !held.cut
}

func (held *socket) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffer, err := http.NewResponseController(held.ResponseWriter).Hijack()
	if err != nil {
		return conn, buffer, err
	}
	held.mu.Lock()
	defer held.mu.Unlock()
	held.conn = conn
	if held.cut {
		_ = conn.Close()
	}
	return conn, buffer, nil
}

func (held *socket) close() {
	held.mu.Lock()
	defer held.mu.Unlock()
	held.cut = true
	if held.conn != nil {
		_ = held.conn.Close()
	}
}
