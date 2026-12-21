package messenger

import (
	"context"
	"errors"

	ygowebsocket "github.com/reearth/ygo/provider/websocket"

	"leafen.org/leafen/internal/messenger/store"
)

// canvasKeeper keeps the rooms' documents in the messenger's file.
type canvasKeeper struct{ rooms *canvasRooms }

// LoadDoc reads a canvas's document as its room opens.
func (keeper canvasKeeper) LoadDoc(room string) ([]byte, error) {
	data := keeper.rooms.web.service.Data()
	if data == nil {
		return nil, errNotOpen
	}
	file, err := data.FileByID(context.Background(), room)
	if err != nil {
		return nil, err
	}
	return data.CanvasState(context.Background(), file.PK)
}

// StoreUpdate keeps one change.
func (keeper canvasKeeper) StoreUpdate(room string, update []byte) error {
	return keeper.StoreUpdateBatchContext(context.Background(), room, []ygowebsocket.PersistenceUpdate{{Update: update}})
}

// StoreUpdateBatchContext keeps the changes that came together, with who
// made the last of them.
func (keeper canvasKeeper) StoreUpdateBatchContext(ctx context.Context, room string, updates []ygowebsocket.PersistenceUpdate) error {
	data := keeper.rooms.web.service.Data()
	if data == nil {
		return errNotOpen
	}
	file, err := data.FileByID(ctx, room)
	if errors.Is(err, store.ErrNotFound) || (err == nil && file.Deleted) {
		// Deleted while someone wrote in it: nothing is left to keep.
		return nil
	}
	if err != nil {
		return err
	}
	by := int64(0)
	parts := make([][]byte, 0, len(updates))
	for _, update := range updates {
		parts = append(parts, update.Update)
		if user, ok := update.Metadata.(int64); ok {
			by = user
		}
	}
	if err := data.Write(ctx, func(w *store.Writer) error {
		return w.AddCanvasUpdates(file.PK, parts, by, keeper.rooms.web.now())
	}); errors.Is(err, store.ErrNotFound) {
		// Deleted since it was found.
		return nil
	} else if err != nil {
		return err
	}
	keeper.rooms.settleSoon(room)
	keeper.rooms.noteEdit(room, by)
	return nil
}
