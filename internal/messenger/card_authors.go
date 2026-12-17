package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/store"
)

// Whom a card from another server names as the author of what it forwards
// is taken only as one of that server's own people, by the ID they go by
// here — an ID there may be someone else's here, and the people of a shared
// channel know one another's. Anyone else it names, someone of this server
// or someone never met, is not taken at its word: the card keeps only the
// name it was written with, never drawn as a person here.

// theirAuthor is the ID here of a server's person a card names by their ID
// there; "" for anyone else.
func theirAuthor(ctx context.Context, data *store.Store, server string) func(id string) string {
	return func(id string) string {
		if id == "" || server == "" {
			return ""
		}
		user, err := data.RemoteUserOf(ctx, server, id)
		if err != nil {
			return ""
		}
		return user.ID
	}
}

// cardAuthor is theirAuthor of a channel's host: never one of the IDs it
// says are of people here.
func (said hostSays) cardAuthor(ctx context.Context) func(id string) string {
	theirs := theirAuthor(ctx, said.data, said.server.ID)
	return func(id string) string {
		if slices.Contains(said.yours, id) {
			return ""
		}
		return theirs(id)
	}
}
