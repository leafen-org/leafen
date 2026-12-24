package websocket

import "sync"

// awarenessHolders (Leafen fork) is which connection speaks for each
// awareness client of a room, among those kept to their own
// (ConnectionConfig.OwnAwareness). A client goes to a later connection of the
// same person's (ConnectionConfig.WriteQueueKey) that brings it anew: a
// screen whose connection broke comes back with the client it had, and the
// server may not know for a minute that the last one is gone.
type awarenessHolders struct {
	mu sync.Mutex
	of map[uint64]*peer
}

// takes says whether p may take over a client that is live and not its own:
// one held by another connection of the same person's.
func (h *awarenessHolders) takes(clientID uint64, p *peer) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	holder := h.of[clientID]
	return holder != nil && p.ownerKey != "" && holder.ownerKey == p.ownerKey
}

// hold has p speak for a client from now on.
func (h *awarenessHolders) hold(clientID uint64, p *peer) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.of == nil {
		h.of = map[uint64]*peer{}
	}
	h.of[clientID] = p
}

// release lets go of a client p speaks for; false where another took it over.
func (h *awarenessHolders) release(clientID uint64, p *peer) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.of[clientID] != p {
		return false
	}
	delete(h.of, clientID)
	return true
}
