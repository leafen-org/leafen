package messenger

import (
	"context"
	"crypto/ed25519"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/store"
)

// A server's address can change while its key stays — a quick tunnel gets a
// new one each time it starts: it tells the servers it shares with its new
// address once, signed with that key, and a server hearing a known key from
// a new address keeps the new one. A server with no outside access (server
// administration › outside access off) has no address another organization
// reaches, and says so where a channel would be shared.

// outsideOff says this server has no address another organization's server
// reaches it at: delivery wired and no link origin (one only this computer
// opens, or none set). A bare messenger goes by the address requests came at.
func (w *web) outsideOff() bool {
	w.service.mu.RLock()
	server := w.service.notices.server
	w.service.mu.RUnlock()
	return server != nil && server.LinkOrigin() == ""
}

// tellAddress tells the servers this one shares with its address, when it
// changed since it last did.
func (w *web) tellAddress(ctx context.Context) {
	data := w.service.Data()
	if data == nil || w.outsideOff() || w.origin() == "" || w.federation == nil {
		return
	}
	address := w.issuer()
	told, err := data.ToldAddress(ctx)
	if err != nil || told == address {
		return
	}
	if _, _, err := data.ServerIdentity(ctx); errors.Is(err, store.ErrNotFound) {
		return
	}
	servers, err := data.TrustedServers(ctx)
	if err != nil {
		return
	}
	if data.Write(ctx, func(writer *store.Writer) error { return writer.TellAddress(address) }) != nil {
		return
	}
	for _, server := range servers {
		w.outbox.put(serverTarget+server.ID, map[string]any{"op": "server.moved"})
		w.federation.send(server.ID)
	}
}

// noteAddress keeps the address a known server's signed request came from.
func (w *web) noteAddress(ctx context.Context, data *store.Store, from string, key ed25519.PublicKey) {
	if data == nil {
		return
	}
	known, err := data.RemoteServerByID(ctx, "S"+strings.ToUpper(fingerprint(key)))
	if err != nil || known.Address == from || known.Trust == "blocked" {
		return
	}
	_ = data.Write(ctx, func(writer *store.Writer) error { return writer.MoveServer(known.ID, from) })
}

// takeMoved is a server telling its new address: noteAddress has kept it.
func (w *web) takeMoved(context.Context, *store.Store, string, ed25519.PublicKey, []byte) (map[string]any, error) {
	return map[string]any{}, nil
}
