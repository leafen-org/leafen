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

// StoreUpdateBatchContext keeps the changes that came together, each run of
// them with who made it; before one person's changes come after another's,
// the version the other was making is settled, so the history names both.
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
	whose := func(update ygowebsocket.PersistenceUpdate) int64 {
		user, _ := update.Metadata.(int64)
		return user
	}
	for start := 0; start < len(updates); {
		by, end := whose(updates[start]), start+1
		for end < len(updates) && whose(updates[end]) == by {
			end++
		}
		parts := make([][]byte, 0, end-start)
		for _, update := range updates[start:end] {
			parts = append(parts, update.Update)
		}
		start = end
		keeper.rooms.settleOthers(ctx, data, file, by)
		if err := data.Write(ctx, func(w *store.Writer) error {
			return w.AddCanvasUpdates(file.PK, parts, by, keeper.rooms.web.now())
		}); errors.Is(err, store.ErrNotFound) {
			// Deleted since it was found.
			return nil
		} else if err != nil {
			return err
		}
		keeper.rooms.noteEdit(room, by)
	}
	keeper.rooms.settleSoon(room)
	return nil
}
