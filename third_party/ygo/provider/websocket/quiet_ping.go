package websocket

import (
	"time"

	gws "github.com/gorilla/websocket"
)

// Leafen fork: a peer sent nothing for a while is pinged. Proxies close a
// connection nothing came over for a minute (nginx, unless told otherwise) or
// a little less, and a room whose client asks for nothing itself was closed
// and opened again every minute while it was quiet.

// defaultQuietPing is how long a peer is sent nothing before it is pinged:
// twice within the shortest limits proxies start with, 50 and 60 seconds.
const defaultQuietPing = 25 * time.Second

// quietPing is the wait of Server.QuietPing; zero for none.
func (s *Server) quietPing() time.Duration {
	if s.QuietPing == 0 {
		return defaultQuietPing
	}
	return max(s.QuietPing, 0)
}

// nextWrite waits for the peer's next frame to write, pinging the peer each
// time quiet runs out first, and starts quiet anew. False once writeCh closed
// or a ping failed. It runs on the writer's goroutine, so nothing else
// writes meanwhile but a close frame, which may.
func (p *peer) nextWrite(quiet *time.Timer) ([]byte, bool) {
	if quiet == nil {
		data, ok := <-p.writeCh
		return data, ok
	}
	for {
		quiet.Reset(p.server.quietPing())
		select {
		case data, ok := <-p.writeCh:
			return data, ok
		case <-quiet.C:
			if err := p.conn.WriteControl(gws.PingMessage, nil, time.Now().Add(writeTimeout)); err != nil {
				p.server.log().Debug("ping to quiet peer failed; closing", "room", p.roomName, "err", err)
				p.closeConn()
				return nil, false
			}
		}
	}
}
