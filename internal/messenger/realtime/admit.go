package realtime

import "net/http"

// SocketsMost is how many live connections one person holds at once on
// this server, as many as their live page connections: each of their
// screens with the messenger open holds one and a bot one or a few, so
// several devices stay well inside it, while one account can't hold the
// server's connections and what serves each — a reader and a writer, a queue
// of events — without end. Over it a new one is refused, to try again a
// little later, and those open go on.
const SocketsMost = 100

// admit counts a connection against its person until the function it gives
// is called; nil, counting nothing, with the refusal answered, while they
// hold as many as they may.
func (hub *Hub) admit(response http.ResponseWriter, accountID string) func() {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if hub.held[accountID] >= SocketsMost {
		response.Header().Set("Retry-After", "30")
		http.Error(response, "ratelimited", http.StatusTooManyRequests)
		return nil
	}
	hub.held[accountID]++
	return func() {
		hub.mu.Lock()
		defer hub.mu.Unlock()
		if hub.held[accountID]--; hub.held[accountID] <= 0 {
			delete(hub.held, accountID)
		}
	}
}
