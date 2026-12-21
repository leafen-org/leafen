package websocket

import (
	"context"
	"fmt"

	"github.com/reearth/ygo/crdt"
)

// storedOrigin marks a change ApplyStored brings into a room, with the update
// the application already stored. (Leafen fork.)
type storedOrigin struct{ update []byte }

// onlyStored reports whether a commit, the update the persistence observer was
// handed with its origin, holds nothing but what ApplyStored brought in, which
// the application stored. The commit can hold more: a peer's update the room
// had parked, waiting for what the stored one supplied, integrates in it and
// is in no store yet, so such a commit is stored like any other.
func (r *room) onlyStored(update []byte, origin any) bool {
	stored, ok := origin.(*storedOrigin)
	if !ok {
		return false
	}
	committed, err := crdt.ContentIDsFromUpdateV1(update)
	if err != nil {
		return false
	}
	brought, err := crdt.ContentIDsFromUpdateV1(stored.update)
	if err != nil {
		return false
	}
	return idSetWithin(committed.Inserts, brought.Inserts) && idSetWithin(committed.Deletes, brought.Deletes)
}

// enterResident counts the caller into the named room if it is resident,
// loaded or not, without creating it, and reports nil otherwise. The count
// keeps the room as an Apply's does, until releaseInflightAsync.
func (s *Server) enterResident(name string) *room {
	s.rmu.RLock()
	defer s.rmu.RUnlock()
	rm, ok := s.rooms[name]
	if !ok {
		return nil
	}
	rm.mu.Lock()
	rm.enter(false)
	rm.mu.Unlock()
	return rm
}

// ApplyStored brings an update the application has already stored into a
// resident room and fans it out to the room's peers. A room that is not
// resident is left alone: it reads the stored update when it loads. One still
// loading may have read the store before the update was there, so it takes the
// update once it has loaded, after ApplyStored returned. The room's
// persistence does not store the update again. While the update goes in, the
// room is in use as by Apply: it is not evicted, and CloseRoom refuses it.
// (Leafen fork.)
func (s *Server) ApplyStored(ctx context.Context, room string, update []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.shuttingDown() {
		return ErrServerShutdown
	}
	if !isValidRoomName(room) {
		return ErrInvalidRoomName
	}
	if len(update) > s.effectiveMaxUpdateBytes() {
		return ErrUpdateTooLarge
	}
	rm := s.enterResident(room)
	if rm == nil {
		return nil
	}
	select {
	case <-rm.ready:
		defer s.releaseInflightAsync(room, rm)
		return s.applyStoredTo(ctx, rm, room, update)
	default:
	}
	// Not waited for: the caller may be what the load itself waits on.
	s.serving.enter()
	go func() {
		defer s.serving.leave()
		defer s.releaseInflightAsync(room, rm)
		<-rm.ready
		if err := s.applyStoredTo(context.WithoutCancel(ctx), rm, room, update); err != nil {
			s.log().Warn("a stored update did not reach a room that was loading", "room", room, "err", err)
		}
	}()
	return nil
}

// applyStoredTo applies the stored update to a room that has loaded. Once the
// room holds the update its peers are sent it whether or not ctx ended since.
func (s *Server) applyStoredTo(ctx context.Context, rm *room, name string, update []byte) error {
	if rm.loadErr != nil {
		return nil
	}
	if err := crdt.ApplyUpdateV1(rm.doc, update, &storedOrigin{update: update}); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidUpdate, err)
	}
	return s.broadcastUpdate(context.WithoutCancel(ctx), name, update, false)
}
