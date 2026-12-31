package websocket

import (
	"log"
	"reflect"
	"slices"
	"time"

	"github.com/reearth/ygo/crdt"
)

// What a room took and its persistence couldn't store — a disk with no room,
// a database held for longer than its adapter waits — is in this process's
// memory alone. The room's worker keeps it and tries again, in waits that
// grow, until it is stored, whoever is still in the room; the room stays until
// then and goes on taking edits; and its peers are told (Server.UnsavedTag).
// (Leafen fork: upstream tried again only as the next update came or the
// next peer left, so what the last one out had written waited for someone
// to come back, however long the store had been well again, and a room whose
// store failed for a while held its peers' updates back once its batch was
// full.)

// storeAgainIn is how long after its failures-th failure in a row a store is
// tried again: the window's length first, twice as long each time, and never
// longer than an edit waits to be stored at all.
func storeAgainIn(window, maxWait time.Duration, failures int) time.Duration {
	wait := window
	for range failures - 1 {
		if wait >= maxWait {
			break
		}
		wait *= 2
	}
	return max(window, min(wait, maxWait))
}

// waitingWriter is whose updates joinWaiting makes one. One that names no text
// it changed stands for all of them, and is kept apart from those that do.
type waitingWriter struct {
	metadata any
	texts    bool
}

func writerOf(update PersistenceUpdate) (who waitingWriter, known bool) {
	if update.Metadata != nil && !reflect.ValueOf(update.Metadata).Comparable() {
		return who, false
	}
	return waitingWriter{update.Metadata, len(update.TextChanges) > 0}, true
}

// joinWaiting makes one update of what each writer has waiting, in the order
// of who wrote last: updates stored in any order come to the same document. A
// writer is known by the metadata; one whose doesn't compare, and updates that
// don't merge, stay as they are.
func (s *Server) joinWaiting(batch []PersistenceUpdate) []PersistenceUpdate {
	merge := s.mergeFn
	if merge == nil {
		merge = crdt.MergeUpdatesV1
	}
	own := map[waitingWriter][]PersistenceUpdate{}
	joined := make([]PersistenceUpdate, 0, len(batch))
	for index := len(batch) - 1; index >= 0; index-- {
		update := batch[index]
		who, known := writerOf(update)
		if !known || own[who] == nil {
			joined = append(joined, update)
		}
		if known {
			own[who] = append(own[who], update)
		}
	}
	slices.Reverse(joined)
	for index, update := range joined {
		who, known := writerOf(update)
		if !known || len(own[who]) < 2 {
			continue
		}
		parts := own[who]
		slices.Reverse(parts)
		updates, texts := make([][]byte, 0, len(parts)), []crdt.TextChange(nil)
		for _, part := range parts {
			updates, texts = append(updates, part.Update), append(texts, part.TextChanges...)
		}
		merged, err := merge(updates...)
		if err != nil {
			return batch
		}
		joined[index].Update, joined[index].TextChanges = merged, texts
	}
	return joined
}

// tellUnsaved tells the room's peers that what it took couldn't be stored, or
// that all of it is since. A peer that comes meanwhile is told by tellComing.
func (r *room) tellUnsaved(s *Server, unsaved bool) {
	r.unsavedMu.Lock()
	defer r.unsavedMu.Unlock()
	if r.unsaved == unsaved {
		return
	}
	r.unsaved = unsaved
	if s.UnsavedTag == 0 {
		return
	}
	r.mu.Lock()
	peers := make([]*peer, 0, len(r.peers))
	for p := range r.peers {
		peers = append(peers, p)
	}
	r.mu.Unlock()
	frame := unsavedFrame(s.UnsavedTag, unsaved)
	for _, p := range peers {
		p.write(frame)
	}
}

// tellComing tells a peer that came into a room whose edits aren't all stored.
func (r *room) tellComing(s *Server, p *peer) {
	if s.UnsavedTag == 0 {
		return
	}
	r.unsavedMu.Lock()
	defer r.unsavedMu.Unlock()
	if r.unsaved {
		p.write(unsavedFrame(s.UnsavedTag, true))
	}
}

func unsavedFrame(tag uint64, unsaved bool) []byte {
	if unsaved {
		return serverFrame(tag, "unsaved")
	}
	return serverFrame(tag, "saved")
}

// storedAgain follows the store of a room taking what had waited: its peers
// are told, and a room without any that an eager eviction left for it goes.
func (r *room) storedAgain(s *Server, name string, failures int) {
	log.Printf("ygo/websocket: what room %q took is stored, after %d tries that failed", name, failures)
	r.tellUnsaved(s, false)
	if s.RoomIdleTimeout <= 0 {
		// The eviction flushes through the worker that calls this.
		go s.deferEagerReap(name, r)
	}
}
