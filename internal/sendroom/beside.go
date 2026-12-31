package sendroom

import (
	"context"
	"net"
	"time"
)

// besides is what a proxy's connection to the server beside it holds of what
// came and was not handed on yet.
const besides = 64 << 10

var beside = net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second, Control: before} // outward: none, a server of this computer's own

// Dial connects a proxy of this process to a server on this same computer.
// What the server sends waits here once more, where nothing counts it, for the
// reader the proxy hands it on to; a system widens that to megabytes for one
// who once read fast. There is no line between the two to fill, so little does.
func Dial(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := beside.DialContext(ctx, network, address)
	if tcp, ok := conn.(*net.TCPConn); ok && before == nil {
		_ = tcp.SetReadBuffer(besides)
	}
	return conn, err
}
