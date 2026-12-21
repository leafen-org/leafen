package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A message another server's person says in a channel kept here may come
// again under the ID it came under before (client_msg_id): its answer was
// lost on the way, or a scheduled one is tried again. What stands under
// that ID is that message, not another, as a person's own screen sending
// again is answered here.

// sentOnceID says an ID a message came under is one to take it once by.
func sentOnceID(id string) bool { return id != "" && len(id) <= 100 }

// takenAlready is the answer to a message taken before under an ID — nil
// where none was — and refuses one deleted since rather than say it again.
func (w *web) takenAlready(ctx context.Context, data *store.Store, me caller, channel store.Channel, client string) (map[string]any, error) {
	ts, gone, err := data.SentAs(ctx, channel.PK, me.user.PK, client)
	switch {
	case err != nil:
		return nil, err
	case gone:
		return nil, slackapi.Refuse("message_deleted")
	case ts == 0:
		return nil, nil
	}
	stands, err := data.Message(ctx, channel.PK, ts)
	if err != nil {
		return nil, err
	}
	return map[string]any{"ts": store.TS(ts), "hidden": stands.Metadata == hiddenSaid}, nil
}
