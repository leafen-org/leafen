package messenger

import (
	"context"
	"sync"

	"github.com/reearth/ygo/crdt"
	ygowebsocket "github.com/reearth/ygo/provider/websocket"

	"leafen.org/leafen/internal/messenger/canvasdoc"
)

// What the screens send of a canvas comes as it is — the shared document's
// own bytes, which anyone who may write in it can write by hand —, so how
// deep its blocks stand in one another is looked at here, before an edit is
// taken: no canvas is kept that those who read it couldn't go through.

const (
	// mostWaitingParts is how many parts of edits that came before what they
	// build on a room holds.
	mostWaitingParts = 100
	// closedRefused is the close code of a connection whose edit wasn't
	// taken.
	closedRefused = 4400
)

// canvasSize is how large an open canvas is at most, where it is known: no
// less than it is, as each edit counts for all the blocks it makes.
type canvasSize struct {
	// edit lets one edit of the canvas be looked at and taken at a time.
	edit sync.Mutex
	// The two below are the rooms' to lock (canvasRooms.mu).
	most  canvasdoc.Size
	known bool
}

func (rooms *canvasRooms) sizeOf(id string) *canvasSize {
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	size := rooms.sizes[id]
	if size == nil {
		size = &canvasSize{}
		rooms.sizes[id] = size
	}
	return size
}

func (rooms *canvasRooms) keepSize(size *canvasSize, most canvasdoc.Size, known bool) {
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	size.most, size.known = most, known
}

// opened measures a canvas as its room opens; one kept too deep before it
// was looked at opens for nobody. What of it waits for something to stand on
// counts as if all of it stood under the deepest, as it may come to.
func (rooms *canvasRooms) opened(_ context.Context, id string, doc *crdt.Doc) error {
	size := canvasdoc.Measure(doc)
	if size.Deep > canvasdoc.Deepest {
		return canvasdoc.ErrTooDeep
	}
	waiting := doc.PendingStats().Items
	rooms.keepSize(rooms.sizeOf(id), canvasdoc.Size{Deep: size.Deep + waiting, Parts: size.Parts + waiting}, true)
	return nil
}

func (rooms *canvasRooms) shut(_ context.Context, id string) {
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	delete(rooms.sizes, id)
}

// takeEdit takes a screen's edit into its canvas unless that would make it
// deeper or larger than a canvas may be. Most edits can't, as few blocks as
// they make — words typed make none —: only one that might, after those
// before it, is tried on a copy first, as is one whose bytes don't read.
func (rooms *canvasRooms) takeEdit(edit ygowebsocket.PeerUpdateInfo, apply func() error) error {
	size := rooms.sizeOf(edit.Room)
	size.edit.Lock()
	defer size.edit.Unlock()
	added, err := canvasdoc.Added(edit.Update)
	rooms.mu.Lock()
	most, known := size.most.Grown(added), size.known && err == nil
	rooms.mu.Unlock()
	if !known || !most.Fits() {
		rooms.trying.Lock()
		tried, err := canvasdoc.MeasureWith(crdt.EncodeStateAsUpdateV1Shared(edit.Doc), edit.Update)
		rooms.trying.Unlock()
		if err != nil {
			return &ygowebsocket.PeerClose{Code: closedRefused, Reason: "edit_unreadable"}
		}
		// What waits from before may come to stand under it.
		waiting := edit.Doc.PendingStats().Items
		most = canvasdoc.Size{Deep: tried.Deep + waiting, Parts: tried.Parts + waiting}
		if most.Deep > canvasdoc.Deepest {
			return &ygowebsocket.PeerClose{Code: closedRefused, Reason: "canvas_too_deep"}
		} else if !most.Fits() {
			return &ygowebsocket.PeerClose{Code: closedRefused, Reason: "canvas_too_large"}
		}
	}
	// Kept before it is taken: what isn't taken after all only counts as more.
	rooms.keepSize(size, most, true)
	// One the room can't take is said to be lost, not left out unsaid: the
	// screen that sent it comes in anew with what the canvas is.
	if err := apply(); err != nil {
		return &ygowebsocket.PeerClose{Code: closedRefused, Reason: "edit_unreadable"}
	}
	return nil
}
