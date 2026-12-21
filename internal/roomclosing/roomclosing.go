// Package roomclosing closes a collaboration room for whoever needs its
// people out: an access that changed, a page locked, a canvas deleted, an app
// removed. Every room server closes its rooms here.
package roomclosing

import (
	"errors"
	"time"

	ygowebsocket "github.com/reearth/ygo/provider/websocket"
)

const (
	// waitMost is how long a room in use is waited for. What uses one — a
	// change the server brings in, a word it tells the room — takes
	// milliseconds, so past this something holds it.
	waitMost = 2 * time.Second
	// firstWait and longestWait are the waits between tries, each twice the
	// one before.
	firstWait   = 2 * time.Millisecond
	longestWait = 100 * time.Millisecond
)

// Close closes the room with everyone in it; one that isn't open is closed.
// A room the server is bringing a change into refuses (ErrRoomInUse), its
// people perhaps cut off and perhaps not, so it is closed as soon as the
// change is in, and asked no longer than waitMost. An error leaves the room
// open: the caller cuts its sockets.
func Close(server *ygowebsocket.Server, room string) error {
	until := time.Now().Add(waitMost)
	for wait := firstWait; ; wait = min(2*wait, longestWait) {
		err := server.CloseRoom(room, true)
		if errors.Is(err, ygowebsocket.ErrRoomNotFound) {
			return nil
		}
		if !errors.Is(err, ygowebsocket.ErrRoomInUse) || !time.Now().Add(wait).Before(until) {
			return err
		}
		time.Sleep(wait)
	}
}
