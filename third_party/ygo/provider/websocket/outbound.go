package websocket

import (
	"sync"
	"unsafe"
	"weak"

	"github.com/reearth/ygo/crdt"
	"github.com/reearth/ygo/encoding"
	ygsync "github.com/reearth/ygo/sync"
)

// rewriteOutbound passes the document update a frame carries to this peer —
// a Sync or SyncReply frame's step-2 or update — through the connection's
// OutboundUpdate, and answers the frame with the update it gave back. Every
// other frame, and one whose framing doesn't decode, goes as it is. The
// frame is shared with the room's other peers, so a changed one is a new
// frame. (Leafen fork.)
func (p *peer) rewriteOutbound(data []byte) []byte {
	dec := encoding.NewDecoder(data)
	outer, err := dec.ReadVarUint()
	if err != nil || outer != msgSync && outer != msgSyncReply {
		return data
	}
	subType, update, err := ygsync.ReadSyncMessage(dec.RemainingBytes())
	if err != nil || subType != ygsync.MsgSyncStep2 && subType != ygsync.MsgUpdate {
		return data
	}
	next := p.outboundUpdate(p.room.doc, update)
	if len(next) == len(update) && (len(next) == 0 || &next[0] == &update[0]) {
		return data
	}
	return encoding.EncodeBytes(func(enc *encoding.Encoder) {
		enc.WriteVarUint(outer)
		enc.WriteVarUint(uint64(subType))
		enc.WriteVarBytes(next)
	})
}

// answerSyncStep1 answers the state vector a peer's step-1 carries with the
// frame of the update it lacks. An empty one asks for the whole document,
// which every peer asking at one state is answered with one frame of
// (wholeStateFrame). (Leafen fork.)
func (p *peer) answerSyncStep1(stateVector, message []byte) ([]byte, error) {
	if len(stateVector) == 1 && stateVector[0] == 0 {
		return p.room.wholeStateFrame(), nil
	}
	reply, err := ygsync.ApplySyncMessage(p.room.doc, message, p)
	if err != nil {
		return nil, err
	}
	return syncFrame(reply), nil
}

// wholeAnswer is the frame of the whole document at one state, kept only
// while a peer's queue or writer holds it: every peer that asks for the whole
// document at that state is sent the same frame, as a broadcast is, so
// connections asking for it again and again don't each pin a copy. Neither
// pointer keeps what it points at. (Leafen fork.)
type wholeAnswer struct {
	mu    sync.Mutex
	state weak.Pointer[byte] // the shared state encoding framed, its first byte
	frame weak.Pointer[byte] // the frame, its first byte
	size  int
}

// wholeStateFrame is the frame answering a step-1 for the whole document as
// it is now.
func (r *room) wholeStateFrame() []byte {
	state := crdt.EncodeStateAsUpdateV1Shared(r.doc)
	if len(state) == 0 {
		return syncFrame(encodeSyncStep2Msg(state))
	}
	answer := &r.whole
	answer.mu.Lock()
	defer answer.mu.Unlock()
	of := weak.Make(&state[0])
	if answer.state == of {
		if first := answer.frame.Value(); first != nil {
			return unsafe.Slice(first, answer.size)
		}
	}
	frame := syncFrame(encodeSyncStep2Msg(state))
	answer.state, answer.frame, answer.size = of, weak.Make(&frame[0]), len(frame)
	return frame
}
