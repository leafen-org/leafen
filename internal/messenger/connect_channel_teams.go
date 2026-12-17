package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/store"
)

// channelDetails is what conversations.info tells of a conversation beyond
// what every listing does: its newest message; of a channel, whether a
// private one is open to its reader, its channel managers, which Slack's own
// screens show in its details and its Web API leaves to the admin roles
// methods, and, of one shared with other servers' organizations, those
// connected in it (Slack's connected_team_ids) and, of a copy, its host's
// (conversation_host_id) — whose alone it is to remove one.
func (w *web) channelDetails(ctx context.Context, me caller, channel store.Channel, object *conversationWire) error {
	if err := w.latestOn(ctx, me, []store.Channel{channel}, []*conversationWire{object}); err != nil {
		return err
	}
	if channel.Kind != "public" && channel.Kind != "private" {
		return nil
	}
	// A private channel says it is open to whoever reads it in it, as Slack's.
	if open := channel.IsMember; channel.Kind == "private" {
		object.IsOpen = &open
	}
	var err error
	if object.ChannelManagers, err = me.data.Managers(ctx, channel.PK); err != nil {
		return err
	}
	if !channel.ExtShared || channel.Frozen {
		return nil
	}
	servers := []string{}
	if channel.Copy {
		host, err := me.data.HostOf(ctx, channel.PK)
		if err != nil {
			return err
		}
		servers = append(servers, host)
	} else {
		shared, err := me.data.SharedServers(ctx, channel.PK)
		if err != nil {
			return err
		}
		for _, one := range shared {
			servers = append(servers, one.ID)
		}
	}
	teams, err := me.data.ExternalTeams(ctx)
	if err != nil {
		return err
	}
	connected := []string{}
	for _, team := range teams {
		if team.Ended == 0 && !team.Waits && slices.Contains(servers, team.Server) {
			connected = append(connected, team.ID)
			if channel.Copy {
				object.ConversationHostID = team.ID
			}
		}
	}
	object.ConnectedTeamIDs = connected
	return nil
}
