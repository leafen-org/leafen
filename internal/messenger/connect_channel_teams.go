package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/store"
)

// channelDetails is what conversations.info tells of a conversation beyond
// what every listing does: its newest message; of a channel, whether a
// private one is open to its reader and its channel managers, which Slack's
// own screens show in its details and its Web API leaves to the admin roles
// methods. Of one shared with other servers' organizations it tells, as a
// list of channels does, those connected in it and, of a copy, its host's —
// whose alone it is to remove one.
func (w *web) channelDetails(ctx context.Context, me caller, channel store.Channel, object *conversationWire) error {
	if err := w.latestOn(ctx, me, channel, object); err != nil {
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
	return w.connectedOn(ctx, me, []store.Channel{channel}, []*conversationWire{object})
}

// connectedOn puts on the objects of channels shared with other servers'
// organizations those connected in each (Slack's connected_team_ids) and, of
// a copy, its host's (conversation_host_id): read together for them all, so
// a list of channels says it as each one's details do.
func (w *web) connectedOn(ctx context.Context, me caller, channels []store.Channel, objects []*conversationWire) error {
	shared := []int64{}
	for _, channel := range channels {
		if channel.ExtShared && !channel.Frozen && (channel.Kind == "public" || channel.Kind == "private") {
			shared = append(shared, channel.PK)
		}
	}
	if len(shared) == 0 {
		return nil
	}
	servers, err := me.data.ServersOf(ctx, shared)
	if err != nil {
		return err
	}
	teams, err := me.data.ExternalTeams(ctx)
	if err != nil {
		return err
	}
	for at, channel := range channels {
		if !slices.Contains(shared, channel.PK) {
			continue
		}
		connected := []string{}
		for _, team := range teams {
			if team.Ended == 0 && !team.Waits && slices.Contains(servers[channel.PK], team.Server) {
				connected = append(connected, team.ID)
				if channel.Copy {
					objects[at].ConversationHostID = team.ID
				}
			}
		}
		objects[at].ConnectedTeamIDs = connected
	}
	return nil
}
