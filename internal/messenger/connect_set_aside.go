package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/store"
)

// A server set aside for another that took its place at its address — it
// started over with a new key, or another was installed there, and someone
// here invited the new one or took an invitation of its
// (store.KnowServerInPlace) — is gone as an organization that disconnected
// would be: each conversation kept here and shared with it lets it go, its
// people leaving it and direct messages with them archived, their history
// kept (letGo), and each copy here of its own is archived and frozen, its
// line by its name (freezeCopy). What its people wrote stays as it was.

// letGoSetAside does so, apart from the request that set it aside.
func (w *web) letGoSetAside(ctx context.Context, data *store.Store, old string) {
	if old == "" {
		return
	}
	ctx = context.WithoutCancel(ctx)
	guard.Go("a server set aside", func() {
		known, err := data.RemoteServerByID(ctx, old)
		if err != nil {
			guard.Failed("a server set aside", err)
			return
		}
		kept, copies, err := data.WithServer(ctx, old)
		if err != nil {
			guard.Failed("a server set aside", err)
			return
		}
		for at, pk := range append(kept, copies...) {
			channel, err := data.ChannelByPK(ctx, 0, pk)
			if err != nil {
				guard.Failed("a server set aside", err)
				continue
			}
			me := caller{data: data, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}}
			if at < len(kept) {
				guard.Failed("a server set aside", w.letGo(ctx, me, channel, old, ""))
			} else if !channel.Frozen {
				guard.Failed("a server set aside", w.freezeCopy(ctx, me, channel, known.Name))
			}
		}
	})
}
