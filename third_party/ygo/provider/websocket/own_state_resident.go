package websocket

// SetOwnState sets a room's own awareness state — change is given the state
// the room holds now, nil when it holds none, and returns the next — and
// sends it to the room's peers, in a room resident and loaded at the call. It
// never creates the room, loads it or waits for its load: a room that isn't
// resident, or is still loading, is left alone and false is returned. While
// the state goes out the room is in use as by Inject, so it is not evicted
// meanwhile. (Leafen fork.)
//
// Inject, which the application announced such states through, creates and
// loads a room that isn't resident. The application announces after a write
// commits, while it still holds the room's own write order (its persistence
// serialises a room's writes and its load), so a room evicted between the
// application's look and the inject — its last peer gone with a page reloaded
// as the page's last write committed — was loaded again under that order:
// the load waited for the order its own caller held, and the room's writes
// and the room waited for good.
func (s *Server) SetOwnState(room string, change func(map[string]any) map[string]any) bool {
	if s.shuttingDown() || !isValidRoomName(room) {
		return false
	}
	rm := s.enterResident(room)
	if rm == nil {
		return false
	}
	defer s.releaseInflightAsync(room, rm)
	select {
	case <-rm.ready:
	default:
		return false
	}
	if rm.loadErr != nil {
		return false
	}
	rm.clearIdle()
	defer s.markIdleIfEmpty(rm)
	aw := rm.awareness
	aw.SetLocalState(change(aw.GetLocalState()))
	s.broadcastAwarenessToPeers(rm, aw.EncodeUpdate([]uint64{aw.ClientID()}))
	return true
}
