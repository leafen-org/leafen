package messenger

import (
	"context"
	"net/http"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
)

// canvasSocketsMost is how many canvas connections one person holds at
// once, here and passed to other servers' rooms together, as many as their
// live connections to the messenger (realtime.SocketsMost): each canvas open
// on a screen holds one, so several devices with many open stay well inside
// it, while one person can't hold the server's connections and what serves
// each without end. Over it a new one is refused, to try again a little
// later, and those open go on.
const canvasSocketsMost = realtime.SocketsMost

// admit counts a connection against its person until the function it gives
// is called; nil, counting nothing, with the refusal answered, while they
// hold as many as they may.
func (rooms *canvasRooms) admit(response http.ResponseWriter, me caller) func() {
	key := me.user.ID
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	if rooms.held[key] >= canvasSocketsMost {
		response.Header().Set("Retry-After", "30")
		http.Error(response, "ratelimited", http.StatusTooManyRequests)
		return nil
	}
	rooms.held[key]++
	return func() {
		rooms.mu.Lock()
		defer rooms.mu.Unlock()
		if rooms.held[key]--; rooms.held[key] <= 0 {
			delete(rooms.held, key)
		}
	}
}

// watch asks from time to time whether a connection may stay, and at once
// when one of its person's sign-ins ended (realtime/asked.go).
func (rooms *canvasRooms) watch(ctx context.Context, socket *canvasSocket) {
	ticker := time.NewTicker(realtime.CheckEvery)
	defer ticker.Stop()
	asked, leave := rooms.web.live.Asked(socket.me.account.UserID)
	defer leave()
	for {
		select {
		case <-ctx.Done():
			return
		case <-asked:
			rooms.check(ctx, socket)
		case <-ticker.C:
			rooms.check(ctx, socket)
		}
	}
}
