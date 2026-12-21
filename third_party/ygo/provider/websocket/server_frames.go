package websocket

import (
	"fmt"

	"github.com/reearth/ygo/encoding"
)

// ServerFrameTagMin is the first frame tag SendServerFrame sends: tags from it
// on are the embedding application's own, which a peer's frames never carry
// on to others (the read loop takes no frame of these tags). (Leafen fork.)
const ServerFrameTagMin = uint64(100)

// SendServerFrame sends every peer of a resident, loaded room a frame of the
// embedding application's own — its tag (ServerFrameTagMin or above) and a
// VarString payload — in turn with the room's other frames to that peer, so a
// frame sent before a document update reaches each peer before it. Unlike a
// Stateless message, which any peer may broadcast to the others, it comes
// only from the server. A room that isn't resident is ErrRoomNotFound.
// (Leafen fork.)
func (s *Server) SendServerFrame(room string, tag uint64, payload string) error {
	if tag < ServerFrameTagMin {
		return fmt.Errorf("websocket: server frame tag %d is below %d", tag, ServerFrameTagMin)
	}
	select {
	case <-s.shutdownCh:
		return ErrServerShutdown
	default:
	}
	s.rmu.RLock()
	rm, ok := s.rooms[room]
	s.rmu.RUnlock()
	if !ok {
		return ErrRoomNotFound
	}
	select {
	case <-rm.ready:
	default:
		return ErrRoomNotFound
	}
	if rm.loadErr != nil {
		return ErrRoomNotFound
	}
	rm.mu.Lock()
	targets := make([]*peer, 0, len(rm.peers))
	for p := range rm.peers {
		targets = append(targets, p)
	}
	rm.mu.Unlock()
	data := encoding.EncodeBytes(func(enc *encoding.Encoder) {
		enc.WriteVarUint(tag)
		enc.WriteVarString(payload)
	})
	for _, p := range targets {
		p.write(data)
	}
	return nil
}

// BroadcastStateless sends a server-originated Stateless (tag 5) message to
// every peer in a resident, loaded room — an embedding application's answer
// to a peer's stateless message, for instance. A room that isn't resident is
// ErrRoomNotFound. (Leafen fork.)
func (s *Server) BroadcastStateless(room, payload string) error {
	select {
	case <-s.shutdownCh:
		return ErrServerShutdown
	default:
	}
	s.rmu.RLock()
	rm, ok := s.rooms[room]
	s.rmu.RUnlock()
	if !ok {
		return ErrRoomNotFound
	}
	<-rm.ready
	if rm.loadErr != nil {
		return ErrRoomNotFound
	}
	rm.mu.Lock()
	targets := make([]*peer, 0, len(rm.peers))
	for p := range rm.peers {
		targets = append(targets, p)
	}
	rm.mu.Unlock()
	data := encoding.EncodeBytes(func(enc *encoding.Encoder) {
		enc.WriteVarUint(msgStateless)
		enc.WriteVarString(payload)
	})
	for _, p := range targets {
		p.write(data)
	}
	return nil
}
