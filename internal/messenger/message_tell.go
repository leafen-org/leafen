package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// Whom what happens in a conversation is told on the live line: its people,
// the workspaces it is in, or the whole organization.

// sendMessage puts a message on the live line of a conversation's people.
func (w *web) sendMessage(ctx context.Context, me caller, channel store.Channel, message map[string]any) {
	accounts, err := me.data.MemberAccounts(ctx, channel.PK)
	if err != nil {
		return
	}
	event := realtime.Event{}
	for key, value := range message {
		event[key] = value
	}
	event["channel"] = channel.ID
	event["channel_type"] = channelType(channel.Kind)
	event["event_ts"] = message["ts"]
	// One with files is told as Slack's file_share, and read as any message
	// (the store keeps it a plain one, which its people edit and answer).
	if files, _ := message["files"].([]map[string]any); len(files) > 0 && (message["subtype"] == nil || message["subtype"] == "") {
		event["subtype"] = "file_share"
	}
	w.live.Send(accounts, event)
	w.tellMetadata(ctx, me, channel, message, nil)
	w.messagePosted(ctx, me, channel, message)
	if thread, _ := message["thread_ts"].(string); thread != "" && thread != message["ts"] {
		w.tellReplied(ctx, me, channel, thread, message["ts"])
	}
}

// tellReplied tells the apps in a conversation that a thread got a reply,
// as Slack's message_replied: its parent as it is now (the people's own
// screens hear the reply itself).
func (w *web) tellReplied(ctx context.Context, me caller, channel store.Channel, thread string, ts any) {
	at, ok := store.ParseTS(thread)
	if !ok {
		return
	}
	parent, err := me.data.Message(ctx, channel.PK, at)
	if err != nil {
		return
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{parent.User})
	if err != nil {
		return
	}
	w.apps.hear(realtime.Event{"type": "message", "subtype": "message_replied", "hidden": true, "channel": channel.ID, "channel_type": channelType(channel.Kind),
		"ts": ts, "event_ts": ts, "message": messageObject(parent, people, me.workspace.ID)})
}

// sendToWorkspace puts an event on the live line of a workspace's members:
// the apps installed there hear it, and those of no other workspace.
func (w *web) sendToWorkspace(ctx context.Context, me caller, event realtime.Event) {
	if _, named := event[placesKey]; !named {
		event[placesKey] = []string{me.workspace.ID}
	}
	accounts, err := me.data.WorkspaceAccounts(ctx, me.workspace.ID)
	if err != nil {
		return
	}
	w.live.Send(accounts, event)
}

// sendToPlaces puts a channel's event on the live line of the people of the
// workspaces it is placed in — the whole organization's for one it shares.
func (w *web) sendToPlaces(ctx context.Context, me caller, channel store.Channel, event realtime.Event) {
	var accounts []string
	var err error
	switch {
	case channel.OrgWide:
		accounts, err = me.data.OrgAccounts(ctx, me.workspace.Org)
	case len(channel.Workspaces) > 0:
		accounts, err = me.data.PlacesAccounts(ctx, channel.Workspaces)
	default:
		accounts, err = me.data.WorkspaceAccounts(ctx, me.workspace.ID)
	}
	if err != nil {
		return
	}
	w.live.Send(accounts, event)
}

// sendToOrg puts an event of the organization's people's or groups' on the
// live line of all its people: the apps hear it in the workspace it came
// from (placesKey), or in those it names already.
func (w *web) sendToOrg(ctx context.Context, me caller, event realtime.Event) {
	if _, named := event[placesKey]; !named {
		event[placesKey] = []string{me.workspace.ID}
	}
	w.sendToWholeOrg(ctx, me, event)
}

// sendToWholeOrg puts an event of the whole organization's (its emoji, its
// profile fields) on the live line of all its people, and its apps in every
// workspace hear it — or in those it names.
func (w *web) sendToWholeOrg(ctx context.Context, me caller, event realtime.Event) {
	if _, named := event[placesKey]; !named {
		event[wholeOrgKey] = me.workspace.Org
	}
	accounts, err := me.data.OrgAccounts(ctx, me.workspace.Org)
	if err != nil {
		return
	}
	w.live.Send(accounts, event)
}

// channelPlaces are the workspaces a channel is in: those it is placed in,
// all of the organization's for one it shares, the caller's for an old
// channel placed nowhere.
func (w *web) channelPlaces(ctx context.Context, me caller, channel store.Channel) []string {
	if channel.OrgWide {
		if all, err := me.data.Workspaces(ctx); err == nil {
			ids := []string{}
			for _, workspace := range all {
				if workspace.Org == channel.Org {
					ids = append(ids, workspace.ID)
				}
			}
			return ids
		}
	}
	if len(channel.Workspaces) > 0 {
		return channel.Workspaces
	}
	return []string{me.workspace.ID}
}
