package approoms

import (
	"context"
	"errors"

	"github.com/reearth/ygo/crdt"
	ygowebsocket "github.com/reearth/ygo/provider/websocket"
)

// visit is the app's worker at a room's document, as many times at once as count.
type visit struct {
	grant Grant
	count int
}

// Document has work done on the document of a room only a pass opens, by the
// app's worker rather than someone in the room: a change work makes reaches
// everyone there as one of theirs does. A room no one is in is read for it
// (Keeper) and let go of after, what was changed written first. grant says
// whose room it is and which document, as a person's does.
func (hub *Hub) Document(ctx context.Context, grant Grant, work func(doc *crdt.Doc, change func(func(*crdt.Transaction)))) error {
	name := Name(grant.App, grant.Space, grant.Room)
	hub.mu.Lock()
	if hub.visits == nil {
		hub.visits = map[string]*visit{}
	}
	if hub.visits[name] == nil {
		hub.visits[name] = &visit{}
	}
	hub.visits[name].grant = grant
	hub.visits[name].count++
	hub.mu.Unlock()
	defer func() {
		hub.mu.Lock()
		defer hub.mu.Unlock()
		if hub.visits[name].count--; hub.visits[name].count == 0 {
			delete(hub.visits, name)
		}
	}()
	err := hub.passed.Apply(ctx, name, work)
	// One with someone in it, or another visit, refuses this and stays.
	_ = hub.passed.CloseRoom(name, false)
	if errors.Is(err, ygowebsocket.ErrNoChanges) {
		return nil
	}
	return err
}

// ownerLocked is the grant a room's document is read by: of who opened the
// room, or of the app's worker where no one is in it.
func (hub *Hub) ownerLocked(name string) Grant {
	if grant, open := hub.owners[name]; open {
		return grant
	}
	if visit := hub.visits[name]; visit != nil {
		return visit.grant
	}
	return Grant{}
}
