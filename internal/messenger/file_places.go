package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/internal/messenger/store"
)

// fileShares is where a file shows, as Slack's files.info
// has it ("shares": public channels apart from the rest, each conversation
// with the moments the file was shared there and its name): the messages it
// is on and the tabs it is, of the conversations the caller reads. What a
// file's details (ⓘ) list as its references.
// It answers the conversations by kind, as the Web API's file has them, and the
// first message the file is on there (its link), "" for none.
func (w *web) fileShares(ctx context.Context, me caller, file store.File) (fileWhere, error) {
	where := fileWhere{channels: []string{}, groups: []string{}, ims: []string{}}
	places, err := me.data.FilePlaces(ctx, file.PK, file.ID)
	if err != nil {
		return where, err
	}
	conversations := []int64{}
	for _, place := range places {
		conversations = append(conversations, place.Conversation)
	}
	reads, err := me.data.ReadableIDs(ctx, me.user.PK, conversations)
	if err != nil {
		return where, err
	}
	public, private := map[string][]fileShareWire{}, map[string][]fileShareWire{}
	for _, place := range places {
		if reads[place.Conversation] == "" {
			continue
		}
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, place.Conversation)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return where, err
		}
		said := fileShareWire{ChannelName: channel.Name}
		if place.TS != 0 {
			said.TS = store.TS(place.TS)
			if where.first == "" {
				where.first = messageLink(channel.ID, place.TS)
			}
		}
		into, kind := private, &where.groups
		switch channel.Kind {
		case "public":
			into, kind = public, &where.channels
		case "im":
			kind = &where.ims
		}
		if !slices.Contains(*kind, channel.ID) {
			*kind = append(*kind, channel.ID)
		}
		into[channel.ID] = append(into[channel.ID], said)
	}
	if len(public)+len(private) > 0 {
		where.shares = &fileSharesWire{Public: public, Private: private}
	}
	return where, nil
}

// fileWhere is where a file shows to one person: its shares, nil for none,
// the conversations by their kind, and the link of the first message it is on there.
type fileWhere struct {
	shares                *fileSharesWire
	channels, groups, ims []string
	first                 string
}
