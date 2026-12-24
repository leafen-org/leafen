package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// conversationsRename gives a channel a new name, under the rule a new
// channel's name follows; the workspace's general channel is renamed by its
// admins alone.
func (w *web) conversationsRename(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, name, err := w.renamed(ctx, call)
	if err != nil {
		return nil, err
	}
	if channel.Kind == "mpim" {
		return w.nameGroup(ctx, me, call, channel)
	}
	return w.renameChannel(ctx, me, channel, name)
}

// renamed is which channel a conversations.rename gives which name — a group
// conversation's its own method looks at (nameGroup) —; a refusal where it
// can't.
func (w *web) renamed(ctx context.Context, call *slackapi.Call) (me caller, channel store.Channel, name string, err error) {
	if me, err = w.people.member(ctx, call); err != nil {
		return me, channel, "", err
	}
	if group, err := w.conversation(ctx, me, call); err == nil && group.Kind == "mpim" {
		return me, group, "", nil
	}
	if channel, err = w.keptChannelOf(ctx, me, call); err != nil {
		return me, channel, "", err
	}
	name, err = channelName(call)
	if _, notCode := me.data.AgentChannelOf(ctx, channel.PK); notCode == nil {
		name, err = arg(call, "name"), codeNameAllowed(arg(call, "name"))
	}
	if err != nil {
		return me, channel, name, err
	}
	if channel.General {
		self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
		if err != nil {
			return me, channel, name, err
		}
		if !isAdmin(self.Role) {
			return me, channel, name, slackapi.Refuse("not_authorized")
		}
	}
	return me, channel, name, w.nameFree(ctx, me, channel, name)
}

// nameFree refuses a channel a name another has where it is; a code channel
// may share its name with others (agent_channel_name.go).
func (w *web) nameFree(ctx context.Context, me caller, channel store.Channel, name string) error {
	if name == channel.Name {
		return nil
	}
	if _, notCode := me.data.AgentChannelOf(ctx, channel.PK); notCode == nil {
		return nil
	}
	taken, err := me.data.NameTakenIn(ctx, me.workspace.Org, name, w.channelPlaces(ctx, me, channel), channel.PK)
	if err == nil && taken {
		err = slackapi.Refuse("name_taken")
	}
	return err
}

// renameChannel gives a channel another name and tells whoever sees it.
func (w *web) renameChannel(ctx context.Context, me caller, channel store.Channel, name string) (slackapi.Result, error) {
	if name == channel.Name {
		return slackapi.Answer(conversationsChannelAnswer{Channel: conversationObject(me, channel, nil)}), nil
	}
	if err := w.nameFree(ctx, me, channel, name); err != nil {
		return nil, err
	}
	if channel.Archived {
		return w.renameArchived(ctx, me, channel, name)
	}
	said, err := w.saySet(ctx, me, channel, func(writer *store.Writer) error { return writer.Rename(channel.PK, name) },
		"channel_name", "renamed the channel from \""+channel.Name+"\" to \""+name+"\"",
		map[string]string{"old_name": channel.Name, "name": name})
	if err != nil {
		return nil, err
	}
	w.tellRenamed(ctx, me, channel, name)
	return slackapi.Answer(conversationsChannelAnswer{Channel: conversationObject(me, said, nil)}), nil
}

// tellRenamed tells whoever sees a channel its new name.
func (w *web) tellRenamed(ctx context.Context, me caller, channel store.Channel, name string) {
	kind := "group_rename"
	if channel.Kind == "public" {
		kind = "channel_rename"
	}
	w.tellChannel(ctx, me, channel, realtime.Event{"type": kind, "channel": map[string]any{"id": channel.ID, "name": name, "created": channel.CreatedAt}})
}
