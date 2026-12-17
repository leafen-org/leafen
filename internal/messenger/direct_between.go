package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// directBetween is the direct messages of a caller with someone, made when
// there are none yet, who hears it was.
func (w *web) directBetween(ctx context.Context, from caller, to int64) (store.Channel, error) {
	conversation, err := from.data.DirectMessage(ctx, from.workspace.Org, from.user.PK, to)
	if errors.Is(err, store.ErrNotFound) {
		var made store.Made
		if err = from.data.Write(ctx, func(writer *store.Writer) error {
			made, err = writer.Conversation(store.Conversation{Kind: "im", Org: from.workspace.Org, CreatedBy: from.user.PK, At: w.now(), Members: []int64{from.user.PK, to}})
			return err
		}); err == nil && !made.There {
			if accounts, err := from.data.AccountsOf(ctx, []int64{to}); err == nil {
				w.live.Send([]string{accounts[to]}, realtime.Event{"type": "im_created", "user": from.user.ID, "channel": map[string]any{"id": made.ID}})
			}
		}
		conversation = made.ID
	}
	if err != nil {
		return store.Channel{}, err
	}
	return from.data.ConversationByID(ctx, to, from.workspace, conversation)
}
