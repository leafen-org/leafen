package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// contextTeam is the workspace a conversation is shown as of: a channel's
// first (where it was made), else the caller's.
func contextTeam(me caller, channel store.Channel) string {
	if len(channel.Workspaces) > 0 {
		return channel.Workspaces[0]
	}
	return me.workspace.ID
}

// conversationObject is a conversation as conversations.list and .info
// show it to one person, in its contract's shape
// (contracts/messenger-conversations-wire.json) — its newest message, or
// when it came, put on it by the answers that carry it (latestOn,
// conversationsPage).
func conversationObject(me caller, channel store.Channel, people map[int64]store.Person) conversationWire {
	object := conversationWire{
		ID:            channel.ID,
		Created:       channel.CreatedAt,
		Creator:       channel.Creator,
		IsArchived:    channel.Archived,
		IsGeneral:     channel.General,
		IsMember:      channel.IsMember,
		IsChannel:     channel.Kind == "public",
		IsGroup:       channel.Kind == "private",
		IsPrivate:     channel.Kind == "private" || channel.Kind == "im" || channel.Kind == "mpim",
		IsIM:          channel.Kind == "im",
		IsMPIM:        channel.Kind == "mpim",
		ContextTeamID: contextTeam(me, channel),
		IsOrgShared:   channel.OrgWide || len(channel.Workspaces) > 1,
		NumMembers:    &channel.Members,
		IsStarred:     channel.Starred,
		LastRead:      store.TS(channel.LastRead),
	}
	if len(channel.Workspaces) > 1 {
		object.InternalTeamIDs = channel.Workspaces
	}
	// One shared with another organization says so; a copy of one cut off from it is frozen instead.
	if frozen, shared := channel.Frozen, !channel.Frozen; channel.ExtShared {
		object.IsExtShared, object.IsShared, object.IsFrozen = &shared, &shared, &frozen
	}
	if channel.Kind == "public" || channel.Kind == "private" {
		channelSettings(me, channel, &object)
	}
	// A code channel says so, how the work in it stands, and whether it is on
	// the list of whoever is in it.
	if channel.Agent {
		object.RecordChannel = &conversationRecordChannelWire{RecordType: "agent_channel"}
		object.Properties.CodeChannel = &conversationCodeChannelWire{PRStatus: channel.Work.PRStatus}
		object.Properties.AgentSession = &conversationAgentSessionWire{Status: channel.Work.Session, ProcessingUntil: channel.Work.Until}
		if open := !channel.Closed; channel.IsMember {
			object.IsOpen = &open
		}
	}
	if channel.Kind == "public" || channel.Kind == "private" {
		object.Name, object.NameNormalized = channel.Name, channel.Name
		object.Topic = &conversationTopicWire{Value: channel.Topic, Creator: channel.TopicBy, LastSet: channel.TopicAt}
		object.Purpose = &conversationTopicWire{Value: channel.Purpose, Creator: channel.PurposeBy, LastSet: channel.PurposeAt}
	}
	if channel.Kind == "im" {
		// Its other person, whether they were deactivated, and its place
		// among the reader's (the Web API's priority — none ranked here).
		object.User = me.user.ID
		gone, first := false, 0.0
		if len(channel.Others) > 0 {
			if person, ok := people[channel.Others[0]]; ok {
				object.User, gone = person.ID, person.Deactivated
			}
		}
		object.IsUserDeleted, object.Priority = &gone, &first
	}
	if open := !channel.Closed; channel.Kind == "im" || channel.Kind == "mpim" {
		object.IsOpen = &open
	}
	// A group direct message carries its people, as the Web API's group objects
	// did (mpim.list), so a client names it without asking for each.
	if channel.Kind == "mpim" {
		object.Members = []string{me.user.ID}
		for _, pk := range channel.Others {
			if person, ok := people[pk]; ok {
				object.Members = append(object.Members, person.ID)
			}
		}
		object.Topic = &conversationTopicWire{Value: channel.Topic, Creator: channel.TopicBy, LastSet: channel.TopicAt}
		if channel.GroupName != "" {
			object.Name, object.NameNormalized = channel.GroupName, channel.GroupName
		}
	}
	if channel.TemporaryUntil > 0 {
		object.TemporaryUntil = channel.TemporaryUntil
	}
	return object
}

// opened is conversations.open's answer: the direct message it opened, and
// whether it was there already.
func opened(id string, already bool) slackapi.Result {
	return slackapi.Answer(conversationsOpenAnswer{Channel: &conversationOpenedWire{ID: id}, AlreadyOpen: already})
}

// saidAbout is a channel's topic or purpose as another server's answer said
// it, over what this server knew of it (here) — set by the caller where it
// was set then; nil where it said none.
func saidAbout(me caller, said any, here *conversationTopicWire) *conversationTopicWire {
	about, ok := said.(map[string]any)
	if !ok {
		return nil
	}
	shown := conversationTopicWire{}
	if here != nil {
		shown = *here
	}
	shown.Value, _ = about["value"].(string)
	if set, ok := about["last_set"].(float64); ok && int64(set) != shown.LastSet {
		shown.Creator, shown.LastSet = me.user.ID, int64(set)
	}
	return &shown
}

// channelSettings puts on a channel's object what the Web API's channels say of
// themselves beside their name and words, as store.ChannelSettings keeps it.
func channelSettings(me caller, channel store.Channel, object *conversationWire) {
	shared, pending, none, unlinked := channel.ExtShared && !channel.Frozen, len(channel.PendingTeams) > 0, (*string)(nil), int64(0)
	object.IsExtShared, object.IsShared, object.IsPendingExtShared = &shared, &shared, &pending
	object.PendingShared, object.PendingConnectedTeamIDs = channel.PendingTeams, channel.PendingTeams
	object.SharedTeamIDs = channel.Workspaces
	if len(object.SharedTeamIDs) == 0 {
		object.SharedTeamIDs = []string{contextTeam(me, channel)}
	}
	object.Unlinked, object.ParentConversation, object.Updated = &unlinked, &none, channel.UpdatedMs
	if channel.Kind == "public" {
		object.PreviousNames = channel.PreviousNames
	}
	object.Properties = &conversationPropertiesWire{HasSlackConnectInviteCreated: channel.Invited}
	for _, rule := range []struct {
		who *store.Who
		to  **conversationRestrictedWire
	}{{channel.PostRule, &object.Properties.PostingRestrictedTo}, {channel.ThreadRule, &object.Properties.ThreadsRestrictedTo}} {
		if rule.who != nil {
			*rule.to = &conversationRestrictedWire{Type: rule.who.Type, User: rule.who.User, Subteam: rule.who.Subteam}
		}
	}
}

// joinedAnswer is conversations.join's answer: the channel as joined, with
// its newest message, and whether the caller was in it already.
func (w *web) joinedAnswer(ctx context.Context, me caller, channel store.Channel, already bool) (slackapi.Result, error) {
	object := conversationObject(me, channel, nil)
	if err := w.latestOn(ctx, me, channel, &object); err != nil {
		return nil, err
	}
	return slackapi.Answer(conversationsJoinAnswer{Channel: object, AlreadyInChannel: already}), nil
}

// latestOn puts on a conversation object its newest message and when it
// came, as conversations.info and .join answer them.
func (w *web) latestOn(ctx context.Context, me caller, channel store.Channel, object *conversationWire) error {
	if object.LatestTS = latestTS(channel); object.LatestTS == "" {
		return nil
	}
	message, err := me.data.Message(ctx, channel.PK, channel.Latest)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{message}))
	if err != nil {
		return err
	}
	records := []messageWire{messageRecord(message, people, me.workspace.ID)}
	w.filesOn(ctx, message, &records[0], people)
	if err := writersTeams(ctx, me.data, people, records); err != nil {
		return err
	}
	records[0].goesOut(me.app != "")
	object.Latest = &records[0]
	return nil
}
