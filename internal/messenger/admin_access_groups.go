package messenger

// A private channel kept to the people of some user groups, as Slack's
// admin.conversations.restrictAccess: an administrator links a group, and
// once one is linked no one but the people of a linked group may be in it —
// those in none leave as the first is linked, bots and apps too, and those of
// a group let go leave unless another keeps them — but for the last let go,
// which keeps the channel to no group (store/access_groups.go).

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

func (w *web) registerAccessGroups(api *slackapi.API) {
	api.Handle("admin.conversations.restrictAccess.addGroup", changing(w.accessGroupAdd))
	api.Handle("admin.conversations.restrictAccess.listGroups", reading(w.accessGroupsList))
	api.Handle("admin.conversations.restrictAccess.removeGroup", changing(w.accessGroupRemove))
	// A channel's properties are Slack AI's alone (whether it reads the
	// channel), and Leafen has no Slack AI: they are refused as Slack refuses
	// a feature that is off.
	for _, name := range []string{"admin.conversations.bulkSetProperties", "admin.conversations.bulkSetExcludeFromSlackAi"} {
		api.Handle(name, changing(func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
			if _, err := w.adminOf(ctx, call); err != nil {
				return nil, err
			}
			return nil, slackapi.Refuse("feature_not_enabled")
		}))
	}
}

// restrictedRefusal is the store's word that someone may not be let into a
// channel kept to groups, as Slack says it.
func restrictedRefusal(err error) error {
	if errors.Is(err, store.ErrRestricted) {
		return slackapi.Refuse("restricted_action")
	}
	// One of the organization in none of the channel's workspaces, as
	// Slack's conversations.invite says it.
	if errors.Is(err, store.ErrNotInPlaces) {
		return slackapi.Refuse("invitee_cant_see_channel")
	}
	return err
}

// accessChannel is the private channel a call names, for its administrator;
// another kind is refused as notPrivate says.
func (w *web) accessChannel(ctx context.Context, call *slackapi.Call, notPrivate string) (caller, store.Channel, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return me, store.Channel{}, err
	}
	channel, err := w.anyChannel(ctx, me, arg(call, "channel_id"))
	if err != nil {
		return me, channel, err
	}
	if channel.Kind != "private" {
		return me, channel, slackapi.Refuse(notPrivate)
	}
	return me, channel, nil
}

func (w *web) accessGroupAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.accessChannel(ctx, call, "channel_is_not_private")
	if err != nil {
		return nil, err
	}
	if channel.General {
		return nil, slackapi.Refuse("default_channel_restricted")
	}
	group, err := me.data.Usergroup(ctx, me.workspace.Org, arg(call, "group_id"))
	if err != nil {
		return nil, found(err, "group_not_found")
	}
	if len(group.Users) == 0 {
		return nil, slackapi.Refuse("group_must_not_be_empty")
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error { return writer.LinkAccessGroup(channel.PK, group.ID) })
	if errors.Is(err, store.ErrLinked) {
		return nil, slackapi.Refuse("group_already_linked_to_channel")
	}
	if err != nil {
		return nil, err
	}
	// Linked, those in none of its groups leave.
	if err := w.leaveOutside(ctx, me, channel, ""); err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.auditChannel(ctx, me, channel, "channel_access_group_added")
}

func (w *web) accessGroupsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.accessChannel(ctx, call, "invalid_channel")
	if err != nil {
		return nil, err
	}
	groups, err := me.data.AccessGroups(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"group_ids": groups}, nil
}

func (w *web) accessGroupRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, channel, err := w.accessChannel(ctx, call, "invalid_channel")
	if err != nil {
		return nil, err
	}
	group := arg(call, "group_id")
	linked, err := me.data.AccessGroups(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(linked, group) {
		return nil, slackapi.Refuse("link_not_found")
	}
	// Those of this group alone leave with it while another keeps the
	// channel; the last let go, the channel is kept to no group and no one
	// need leave.
	if len(linked) > 1 {
		if err := w.leaveOutside(ctx, me, channel, group); err != nil {
			return nil, err
		}
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.UnlinkAccessGroup(channel.PK, group) }); err != nil {
		return nil, found(err, "link_not_found")
	}
	return slackapi.Result{}, w.auditChannel(ctx, me, channel, "channel_access_group_removed")
}

// leaveOutside takes out of a channel its people in none of its groups but
// one — the one let go — as Slack's: each leaves as one taken out does.
func (w *web) leaveOutside(ctx context.Context, me caller, channel store.Channel, but string) error {
	outside, err := me.data.MembersOutsideGroups(ctx, channel.PK, but)
	if err != nil {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, outside)
	if err != nil {
		return err
	}
	for _, user := range outside {
		person, ok := people[user]
		if !ok {
			continue
		}
		if err := w.takeOut(ctx, me, channel, person); err != nil && err.Error() != "not_in_channel" {
			return err
		}
	}
	return nil
}
