package messenger

import (
	"context"
	"crypto/ed25519"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A server its channel is shared with brings its own people into it, where
// the invitation lets it (not one limited to posting): each is let in by the
// host, which tells every copy, and then into the copy.

// joinElsewhere asks a channel's host to let people of this server in.
func (w *web) joinElsewhere(ctx context.Context, me caller, host store.RemoteServer, channel store.Channel, people []store.Person) error {
	for _, person := range people {
		who := speaker{id: person.ID, name: person.Name(), bot: person.Kind == "bot", runs: outsiderRuns(ctx, me.data, me.workspace.ID)}
		job := map[string]any{"channel": channel.ID, "user": who.told(), "by": me.user.ID}
		if _, err := w.askHost(ctx, me.data, host, "member.joined", job); err != nil {
			return err
		}
	}
	return nil
}

// takeMemberJoined lets someone of a server a channel is shared with into it.
func (w *web) takeMemberJoined(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		User struct{ ID, Name, Workflows string } `json:"user"`
		By   string                               `json:"by"`
	}
	channel, server, shared, err := w.sharedWith(ctx, data, key, body, &asked)
	if err != nil {
		return nil, err
	}
	switch {
	case !shared || channel.Kind != "public" && channel.Kind != "private":
		return nil, slackapi.Refuse("channel_not_found")
	case channel.Archived:
		return nil, slackapi.Refuse("is_archived")
	case !store.RemoteIDOK(asked.User.ID):
		return nil, slackapi.Refuse("invalid_arguments")
	}
	member := func(id string) (store.User, bool) {
		user, err := data.RemoteUserOf(ctx, server, id)
		if err != nil {
			return user, false
		}
		in, err := data.ChannelByPK(ctx, user.PK, channel.PK)
		return user, err == nil && in.IsMember
	}
	if user, in := member(asked.User.ID); in {
		heardRuns(ctx, data, user.PK, asked.User.Workflows)
		return map[string]any{}, nil
	}
	if limited, err := data.Limited(ctx, channel.PK, server); err != nil {
		return nil, err
	} else if limited {
		return nil, slackapi.Refuse("restricted_action")
	}
	var user store.User
	if err := data.Write(ctx, func(writer *store.Writer) error {
		user, err = writer.RemoteUser(channel.Org, server, asked.User.ID, asked.User.Name, "", w.now())
		return err
	}); err != nil {
		return nil, wordsRefused(err)
	}
	heardRuns(ctx, data, user.PK, asked.User.Workflows)
	me := caller{data: data, user: user, workspace: store.Workspace{ID: firstWorkspace(channel), Org: channel.Org}, remote: server}
	if by, in := member(asked.By); in {
		me.user = by
	}
	_, err = w.addPeople(ctx, me, channel, []store.Person{{PK: user.PK, ID: user.ID}})
	return map[string]any{}, err
}
