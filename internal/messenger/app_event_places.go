package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// Where an event happened, as the apps are told it: an app installed in a
// workspace hears what happened there and nothing of another workspace of
// the organization, as Slack's Events API tells an app what its people can
// see on their workspace. What is of no workspace known is told to no app.

// wholeOrgKey names, in a live event of the whole organization (its emoji),
// the organization: the apps installed in each of its workspaces hear it,
// and the key is not told.
const wholeOrgKey = "_org"

// eventPlace is where an event happened: the workspaces it names
// (placesKey), else those of its conversation.
type eventPlace struct {
	workspaces []string
	// of is the organization those workspaces are of: an app installed over
	// the whole of it is installed in each of them.
	of string
	// org is the organization an event of all of it is of (wholeOrgKey, a
	// channel the whole organization shares).
	org string
	// members says its conversation is placed in no workspace (a direct
	// message): its people alone see it, whichever workspace the app that
	// acts for them is installed in.
	members bool
}

// placeOf is where an event happened, false when that is nowhere known.
func (apps *apps) placeOf(ctx context.Context, event realtime.Event, channel string) (eventPlace, bool) {
	if org, _ := event[wholeOrgKey].(string); org != "" {
		return eventPlace{org: org}, true
	}
	data := apps.web.service.Data()
	if places := eventPlaces(event); places != nil {
		return eventPlace{workspaces: places, of: orgOf(ctx, data, places)}, true
	}
	if channel == "" || data == nil {
		return eventPlace{}, false
	}
	pk, err := data.ConversationPK(ctx, channel)
	if err != nil {
		return eventPlace{}, false
	}
	found, err := data.ChannelByPK(ctx, 0, pk)
	if err != nil {
		return eventPlace{}, false
	}
	return placeOfChannel(found), true
}

// placeOfChannel is where what happens in a conversation happens.
func placeOfChannel(channel store.Channel) eventPlace {
	switch {
	case channel.OrgWide:
		return eventPlace{org: channel.Org}
	case len(channel.Workspaces) == 0:
		return eventPlace{members: true}
	}
	return eventPlace{workspaces: channel.Workspaces, of: channel.Org}
}

// orgOf is the organization some workspaces are of, "" for none known.
func orgOf(ctx context.Context, data *store.Store, workspaces []string) string {
	if data == nil || len(workspaces) == 0 {
		return ""
	}
	all, err := data.Workspaces(ctx)
	if err != nil {
		return ""
	}
	for _, one := range all {
		if slices.Contains(workspaces, one.ID) {
			return one.Org
		}
	}
	return ""
}

// holds says whether an installation is installed where an event happened:
// one over a whole organization (no workspace of its own) is installed in
// each workspace it is added to, as Slack's organization-wide installation
// hears each workspace it is in — and of what the whole organization
// shares, once it is added to any.
func (place eventPlace) holds(installation store.Installation) bool {
	switch {
	case place.members:
		return true
	case place.org != "":
		return installation.Org == place.org && len(installation.Places()) > 0
	}
	return slices.ContainsFunc(place.workspaces, installation.Covers)
}

// toldAt is an installation as it is told of an event: one over a whole
// organization is told the workspace the event happened in — the first the
// event names that it is added to —, as Slack's team_id names where an
// event occurred; one of a workspace is told its own.
func (place eventPlace) toldAt(ctx context.Context, data *store.Store, one heardBy) heardBy {
	if one.installation.Workspace != "" || len(place.workspaces) == 0 || data == nil {
		return one
	}
	all, err := data.Workspaces(ctx)
	if err != nil {
		return one
	}
	for _, id := range place.workspaces {
		for _, workspace := range all {
			if workspace.ID == id && one.installation.Covers(id) {
				one.workspace = workspace
				return one
			}
		}
	}
	return one
}

// placeFileEvent names where a file's event happens: the workspaces of the
// conversations it is shared in (shares; read when nil), given to or is the
// own canvas of, and the one it was acted on in ("" for none) — else where
// its owner acts (homeOf). A file is its organization's; it is of where it
// reaches.
func (w *web) placeFileEvent(ctx context.Context, data *store.Store, file store.File, acting string, shares []store.FileShare, event realtime.Event) {
	conversations := []int64{}
	if shares == nil {
		shares, _ = data.FileShares(ctx, file.PK)
	}
	for _, share := range shares {
		conversations = append(conversations, share.Conversation)
	}
	if grants, err := data.FileGrants(ctx, file.PK); err == nil {
		for _, grant := range grants {
			conversations = append(conversations, grant.Conversation)
		}
	}
	places := []string{}
	if acting != "" {
		places = append(places, acting)
	}
	for _, pk := range slices.Compact(slices.Sorted(slices.Values(append(conversations, file.Home)))) {
		if pk == 0 {
			continue
		}
		channel, err := data.ChannelByPK(ctx, 0, pk)
		if err != nil {
			continue
		}
		if channel.OrgWide {
			event[wholeOrgKey] = channel.Org
			return
		}
		places = append(places, channel.Workspaces...)
	}
	if len(places) == 0 && file.User != 0 {
		places = w.homeOf(ctx, data, file.User)
	}
	event[placesKey] = slices.Compact(slices.Sorted(slices.Values(places)))
}

// homeOf is the workspace someone acts in when no other is named: a
// person's first, as their calls are; a bot's, where its app is installed.
func (w *web) homeOf(ctx context.Context, data *store.Store, user int64) []string {
	if theirs, err := data.MemberOf(ctx, user); err == nil && len(theirs) > 0 {
		return []string{theirs[0].ID}
	}
	if installed, err := w.apps.installed(ctx); err == nil {
		for _, one := range installed {
			if one.installation.BotUser == user {
				return []string{one.installation.Workspace}
			}
		}
	}
	return nil
}
