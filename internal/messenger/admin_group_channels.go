package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The channels a user group's people start in, as Slack's administrators
// keep them (admin.usergroups.listChannels, .addChannels, .removeChannels).
// A company group is connected only to a channel all of it can be in: one of
// a workspace the group must be in, or one of the whole organization — but
// its general one, where everyone is already.

// adminGroup is the user group an administrator's call names.
func (w *web) adminGroup(ctx context.Context, call *slackapi.Call) (caller, store.Usergroup, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return me, store.Usergroup{}, err
	}
	group, err := w.administeredGroup(ctx, me, arg(call, "usergroup_id"))
	return me, group, found(err, "usergroup_not_found")
}

func (w *web) adminGroupChannels(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, group, err := w.adminGroup(ctx, call)
	if err != nil {
		return nil, err
	}
	team := arg(call, "team_id")
	if _, err := w.groupTeam(ctx, me, group, team); err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for _, id := range group.Channels {
		channel, err := w.anyChannel(ctx, me, id)
		if err != nil {
			return nil, err
		}
		if team != "" && !channel.OrgWide && !slices.Contains(channel.Workspaces, team) {
			continue
		}
		object := map[string]any{"id": channel.ID, "name": channel.Name, "team_id": me.workspace.ID, "is_private": channel.Kind == "private"}
		if len(channel.Workspaces) > 0 && !slices.Contains(channel.Workspaces, me.workspace.ID) {
			object["team_id"] = channel.Workspaces[0]
		}
		if flag(call, "include_num_members") {
			object["num_members"] = channel.Members
		}
		objects = append(objects, object)
	}
	return slackapi.Result{"channels": objects}, nil
}

// groupTeam are the workspaces a company group is connected to, refused when
// the one a call names (team_id) isn't the organization's or isn't one of
// them.
func (w *web) groupTeam(ctx context.Context, me caller, group store.Usergroup, team string) ([]store.GroupWorkspace, error) {
	if team != "" {
		if _, err := w.orgWorkspace(ctx, me, team); err != nil {
			return nil, err
		}
	}
	if group.Company == "" {
		return nil, nil
	}
	links, err := me.data.GroupWorkspaces(ctx, me.workspace.Org, group.ID)
	if err != nil {
		return nil, err
	}
	links = slices.DeleteFunc(links, func(one store.GroupWorkspace) bool { return one.State == "leaving" })
	if team != "" && !slices.ContainsFunc(links, func(one store.GroupWorkspace) bool { return one.Workspace == team }) {
		return nil, slackapi.Refuse("usergroup_not_linked_to_team")
	}
	return links, nil
}

// whyNotStart says why a company group's people can't all start in a
// channel, "" when they can.
func whyNotStart(channel store.Channel, links []store.GroupWorkspace) string {
	if channel.OrgWide {
		if channel.General {
			return "channel_not_found"
		}
		return ""
	}
	why := "usergroup_not_linked_to_team"
	for _, link := range links {
		if !slices.Contains(channel.Workspaces, link.Workspace) {
			continue
		}
		if link.Required {
			return ""
		}
		why = "usergroup_team_not_provisioned"
	}
	return why
}

// namedChannels are the channels a call names (channel_ids), at most as many
// as Slack's takes at once, and those there is none of.
func (w *web) namedChannels(ctx context.Context, me caller, call *slackapi.Call) (channels []store.Channel, wrong []string, err error) {
	named := listed(call, "channel_ids")
	if len(named) == 0 {
		return nil, nil, slackapi.Refuse("invalid_arguments")
	}
	if len(named) > mostAtOnce {
		return nil, nil, slackapi.Refuse("invalid_channels_limit")
	}
	for _, id := range named {
		channel, err := w.anyChannel(ctx, me, id)
		if err != nil && err.Error() != "channel_not_found" {
			return nil, nil, err
		}
		if err != nil || channel.Kind != "public" && channel.Kind != "private" || channel.Archived {
			wrong = append(wrong, id)
			continue
		}
		channels = append(channels, channel)
	}
	return channels, wrong, nil
}

// adminGroupChannelsAdd has a group's people start in more channels: those
// that can be are, and the others are named back.
func (w *web) adminGroupChannelsAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, group, err := w.adminGroup(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.companyGroupsAdmin(ctx, me, group); err != nil {
		return nil, err
	}
	links, err := w.groupTeam(ctx, me, group, arg(call, "team_id"))
	if err != nil {
		return nil, err
	}
	named, wrong, err := w.namedChannels(ctx, me, call)
	if err != nil {
		return nil, err
	}
	refusal := "channel_not_found"
	kept := slices.Clone(group.Channels)
	for _, channel := range named {
		if group.Company != "" && !slices.Contains(kept, channel.ID) {
			if why := whyNotStart(channel, links); why != "" {
				wrong, refusal = append(wrong, channel.ID), why
				continue
			}
		}
		if !slices.Contains(kept, channel.ID) {
			kept = append(kept, channel.ID)
		}
	}
	if len(kept) > mostAtOnce {
		return nil, slackapi.Refuse("invalid_channels_limit")
	}
	if err := w.setGroupChannels(ctx, me, group, kept); err != nil {
		return nil, err
	}
	if len(wrong) > 0 {
		return slackapi.Result{"invalid_channels": wrong}, slackapi.Refuse(refusal)
	}
	return slackapi.Result{}, nil
}

// adminGroupChannelsDrop no longer has a group's newcomers start in some
// channels; whoever is in one stays.
func (w *web) adminGroupChannelsDrop(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, group, err := w.adminGroup(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.companyGroupsAdmin(ctx, me, group); err != nil {
		return nil, err
	}
	named := listed(call, "channel_ids")
	if len(named) == 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if len(named) > mostAtOnce {
		return nil, slackapi.Refuse("invalid_channels_limit")
	}
	if err := w.setGroupChannels(ctx, me, group, without(group.Channels, named)); err != nil {
		return nil, err
	}
	if wrong := without(named, group.Channels); len(wrong) > 0 {
		return slackapi.Result{"invalid_channels": wrong}, slackapi.Refuse("channel_not_found")
	}
	return slackapi.Result{}, nil
}

// companyGroupsAdmin refuses whoever isn't the organization's administrator
// the connections of a company group.
func (w *web) companyGroupsAdmin(ctx context.Context, me caller, group store.Usergroup) error {
	if group.Company == "" {
		return nil
	}
	looks, err := w.looksAfterOrg(ctx, me)
	if err == nil && !looks {
		err = slackapi.Refuse("not_an_admin")
	}
	return err
}

// setGroupChannels makes channels, by their IDs, those a group's people
// start in.
func (w *web) setGroupChannels(ctx context.Context, me caller, group store.Usergroup, ids []string) error {
	channels := []store.Channel{}
	for _, id := range ids {
		channel, err := w.anyChannel(ctx, me, id)
		if err != nil {
			return err
		}
		channels = append(channels, channel)
	}
	if group.Company != "" {
		_, err := w.setCompanyGroupChannels(ctx, me, group, channels)
		return err
	}
	_, err := w.keepUsergroup(ctx, me, group, nil, channels, "subteam_updated")
	return err
}
