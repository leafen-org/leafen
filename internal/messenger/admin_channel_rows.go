package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/store"
)

// adminChannels are channels as the admin methods list them, each with what the
// channel management counts of it.
func adminChannels(ctx context.Context, me caller, channels []store.Channel) ([]map[string]any, error) {
	keys := make([]int64, 0, len(channels))
	for _, channel := range channels {
		keys = append(keys, channel.PK)
	}
	counts, err := me.data.CountsOfChannels(ctx, keys)
	if err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for _, channel := range channels {
		objects = append(objects, adminChannel(channel, counts[channel.PK]))
	}
	return objects, nil
}

// adminChannel is a channel as these methods list it.
func adminChannel(channel store.Channel, counts store.ChannelCounts) map[string]any {
	// Beyond the Web API's own fields, what the channel management shows of
	// each: those from other servers and their servers, managers, canvases,
	// lists.
	servers := append([]string{}, counts.Servers...)
	return map[string]any{"external_user_count": counts.Outside, "external_server_names": servers, "channel_manager_count": counts.Managers,
		"canvas_count": counts.Canvases, "list_count": counts.Lists,
		"id": channel.ID, "name": channel.Name, "purpose": channel.Purpose, "topic": channel.Topic, "member_count": channel.Members, "created": channel.CreatedAt, "creator_id": channel.Creator,
		"is_private": channel.Kind == "private", "is_archived": channel.Archived, "is_general": channel.General, "is_member": channel.IsMember, "last_activity_ts": channel.Latest / 1_000_000,
		"is_ext_shared": channel.ExtShared, "is_org_shared": channel.OrgWide || len(channel.Workspaces) > 1, "internal_team_ids": channel.Workspaces, "is_org_wide": channel.OrgWide, "is_frozen": false, "is_global_shared": false, "is_pending_ext_shared": false, "is_disconnect_in_progress": false}
}
