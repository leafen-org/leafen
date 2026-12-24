package websocket

import (
	"github.com/reearth/ygo/awareness"
	"github.com/reearth/ygo/encoding"
)

// AwarenessView (Leafen fork) is how some of a room's peers are shown its
// awareness: those whose connection was let in with it
// (ConnectionConfig.AwarenessView) are sent each state as State answers it,
// while the room keeps the state as it is and sends it so to everyone else —
// people the others in the room are named to, and strangers they aren't.
//
// It covers every way a state goes out: to a peer that comes in, in answer to
// one that asks, as a state changes, and to a slow peer caught up again.
// Peers of the same AwarenessView, by its pointer, are sent one frame of a
// change, made once, so give all of them the same.
type AwarenessView struct {
	// State is given the room's name and a state, and answers the one to send
	// in its place: nil shows the client as removed, and an answer that is
	// empty but not nil leaves it out. A client that is removed is told
	// without asking. It must be safe to call at once from several rooms.
	State func(room string, state []byte) []byte
}

// noState is the clock of no client: a view is given every state.
func noState(uint64) (awareness.ClientMeta, bool) { return awareness.ClientMeta{}, false }

// frame is a frame of the room's as the view shows it. One that is no
// awareness goes as it is, and one that doesn't decode goes with no state in
// it: what the view would have hidden isn't sent for being malformed.
func (view *AwarenessView) frame(room string, data []byte) []byte {
	if view == nil {
		return data
	}
	dec := encoding.NewDecoder(data)
	if kind, err := dec.ReadVarUint(); err != nil || kind != msgAwareness {
		return data
	}
	update, err := dec.ReadVarBytes()
	if err != nil {
		return readOnlyAwarenessResponse[:]
	}
	shown, err := rewriteAwarenessStates(update, func(state []byte) []byte { return view.State(room, state) }, noState)
	if err != nil || shown == nil {
		return readOnlyAwarenessResponse[:]
	}
	return awarenessFrame(shown)
}

// viewedFrame is a frame on its way to several peers, with what each view
// among them makes of it, made once.
type viewedFrame struct {
	data  []byte
	views map[*AwarenessView][]byte
}

// to is the frame as it goes to a peer.
func (sent *viewedFrame) to(p *peer) []byte {
	if p.awarenessView == nil {
		return sent.data
	}
	shown, made := sent.views[p.awarenessView]
	if !made {
		if sent.views == nil {
			sent.views = map[*AwarenessView][]byte{}
		}
		shown = p.awarenessView.frame(p.roomName, sent.data)
		sent.views[p.awarenessView] = shown
	}
	return shown
}
