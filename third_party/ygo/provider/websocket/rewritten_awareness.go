package websocket

import (
	"github.com/reearth/ygo/awareness"
	"github.com/reearth/ygo/encoding"
)

// handleRewrittenAwareness takes an awareness frame of a peer whose states
// the application rewrites (ConnectionConfig.AwarenessState; Leafen fork):
// the room and the other peers are given the rewritten states, and the peer
// itself the empty answer a read-only one gets, which keeps its provider
// connected. The room's other peers are sent their own states back as they
// sent them; this one would be sent states it didn't send. One rewritten to
// nothing reaches its client as another peer removing it, which the client
// answers with its state at the next clock, rewritten to nothing again: an
// exchange without end.
func (p *peer) handleRewrittenAwareness(frame []byte) {
	rewritten, err := rewriteAwarenessStates(frame, p.awarenessState, p.room.awareness.Meta)
	if err != nil {
		p.server.log().Debug("discarded malformed awareness frame",
			"room", p.roomName, "err", err)
		return
	}
	if rewritten != nil { // nil: nothing in it was news to the room
		res, err := p.applyAwareness(rewritten)
		if err != nil {
			p.server.log().Debug("discarded unappliable awareness update",
				"room", p.roomName, "err", err)
			return
		}
		if res.Refused {
			p.server.log().Debug("refused awareness entries past a cap",
				"room", p.roomName)
		}
		if out := awarenessFanout(p.room.awareness, rewritten, res); out != nil {
			p.broadcast(awarenessFrame(out), true)
		}
	}
	p.write(readOnlyAwarenessResponse[:])
}

// rewriteAwarenessStates (Leafen fork) answers an awareness update with each
// client's state as rewrite answers it; a nil answer is that client removed,
// and an empty one the entry left out.
// An entry no newer than the room's clock for its client (known) is left out
// first, and nil answers an update left with none: a y-websocket client sends
// on every awareness change it hears, others' and the room's own, and such an
// entry is no news, which the room drops by its clock — but rewritten, a
// state without what rewrite keeps (the room's own announcements) came as
// that client removed at its clock, which the room takes as news: for its own
// client it moved its clock on and sent its state again, which every such
// peer sent back, without end (2026-12-06: three readers on one page sent
// some 520 awareness messages each within a second and were disconnected).
func rewriteAwarenessStates(payload []byte, rewrite func([]byte) []byte,
	known func(clientID uint64) (awareness.ClientMeta, bool)) ([]byte, error) {
	dec := encoding.NewDecoder(payload)
	n, err := dec.ReadVarUint()
	if err != nil {
		return nil, err
	}
	enc := encoding.NewEncoder()
	kept := uint64(0)
	for i := uint64(0); i < n; i++ {
		clientID, err := dec.ReadVarUint()
		if err != nil {
			return nil, err
		}
		clock, err := dec.ReadVarUint()
		if err != nil {
			return nil, err
		}
		state, err := dec.ReadVarBytes()
		if err != nil {
			return nil, err
		}
		if meta, ok := known(clientID); ok && clock <= meta.Clock {
			continue
		}
		if string(state) != "null" {
			switch state = rewrite(state); {
			case state == nil:
				state = []byte("null")
			case len(state) == 0:
				continue
			}
		}
		kept++
		enc.WriteVarUint(clientID)
		enc.WriteVarUint(clock)
		enc.WriteVarBytes(state)
	}
	if kept == 0 {
		return nil, nil
	}
	out := encoding.NewEncoder()
	out.WriteVarUint(kept)
	return append(out.Bytes(), enc.Bytes()...), nil
}
