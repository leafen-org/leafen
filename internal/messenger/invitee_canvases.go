package messenger

import (
	"context"
	"errors"

	"github.com/reearth/ygo/crdt"
	ygowebsocket "github.com/reearth/ygo/provider/websocket"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/store"
)

// inviteesInCanvases puts whoever came by an invitation in the invited one's
// place in the canvases that called on them: a canvas's words are its shared
// document's, changed in its room so whoever has it open sees them at once,
// and read again for what it says of itself (its mentions, its words). What
// else named them became theirs as they came (store.ClaimInvitee).
func (w *web) inviteesInCanvases(ctx context.Context, claimed []store.Claimed) {
	for _, one := range claimed {
		for _, canvas := range one.Canvases {
			guard.Failed("an invited one's canvas", w.canvases.rename(ctx, canvas, one.From, one.To))
		}
	}
}

// rename puts one person in another's place where a canvas names them, as
// the server, kept once this answers.
func (rooms *canvasRooms) rename(ctx context.Context, id, from, to string) error {
	renamed := false
	err := rooms.server.Apply(ctx, id, func(doc *crdt.Doc, transact func(func(*crdt.Transaction))) {
		fragment := doc.GetXmlFragment(canvasdoc.Fragment)
		transact(func(txn *crdt.Transaction) { renamed = canvasdoc.Rename(fragment, txn, from, to) })
	})
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, ygowebsocket.ErrNoChanges) || err == nil && !renamed {
		return nil
	} else if err != nil {
		return err
	}
	if !rooms.server.FlushRoom(ctx, id) {
		return errors.New("messenger: a canvas's change wasn't kept")
	}
	rooms.settle(id)
	return nil
}
