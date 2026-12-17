package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/internal/messenger/store"
)

// fileShares puts on a file's object where it shows, as Slack's files.info
// has it ("shares": public channels apart from the rest, each conversation
// with the moments the file was shared there and its name): the messages it
// is on and the tabs it is, of the conversations the caller may read — those
// they are in, and their organization's public channels. What a file's
// details (ⓘ) list as its references.
// It answers the conversations by kind, as Slack's file has them, and the
// first message the file is on there (its link), "" for none.
func (w *web) fileShares(ctx context.Context, me caller, file store.File, object map[string]any) (fileWhere, error) {
	where := fileWhere{channels: []string{}, groups: []string{}, ims: []string{}}
	places, err := me.data.FilePlaces(ctx, file.PK, file.ID)
	if err != nil {
		return where, err
	}
	public, private := map[string][]map[string]any{}, map[string][]map[string]any{}
	for _, place := range places {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, place.Conversation)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return where, err
		}
		open := channel.Kind == "public" && channel.Org == me.workspace.Org
		if !channel.IsMember && !open {
			continue
		}
		said := map[string]any{"channel_name": channel.Name}
		if place.TS != 0 {
			said["ts"] = store.TS(place.TS)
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
	shares := map[string]any{}
	if len(public) > 0 {
		shares["public"] = public
	}
	if len(private) > 0 {
		shares["private"] = private
	}
	if len(shares) > 0 {
		object["shares"] = shares
	}
	return where, nil
}

// fileWhere is where a file shows to one person, by the kind of
// conversation, and the link of the first message it is on there.
type fileWhere struct {
	channels, groups, ims []string
	first                 string
}
