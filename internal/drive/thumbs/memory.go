package thumbs

import (
	"runtime"
	"sync/atomic"

	"golang.org/x/sync/semaphore"
)

// mostMemory is what the pictures being drawn may hold at once on a server
// with the memory for it; one that plans for less gives them a third of its
// plan (Plan), as the documents' previews take. A picture that would take
// more than all of it isn't drawn.
const mostMemory = 192 << 20

// drawingRoom is the memory the pictures being drawn hold, and the least each
// one takes of it: so no more are drawn at once than half the processors,
// four at most, and a folder of photos opened leaves the server its others.
type drawingRoom struct {
	memory, share int64
	held          *semaphore.Weighted
}

func newDrawingRoom(memory int64) *drawingRoom {
	return &drawingRoom{memory: memory, share: memory / int64(min(4, max(1, runtime.NumCPU()/2))),
		held: semaphore.NewWeighted(memory)}
}

var drawing atomic.Pointer[drawingRoom]

func init() { drawing.Store(newDrawingRoom(mostMemory)) }

// Plan sizes the room for a server that plans for planned bytes of memory:
// a third of it, at most mostMemory. Pictures being drawn keep the room
// they started in.
func Plan(planned int64) {
	if planned <= 0 {
		return
	}
	if memory := min(planned/3, mostMemory); memory != drawing.Load().memory {
		drawing.Store(newDrawingRoom(memory))
	}
}
