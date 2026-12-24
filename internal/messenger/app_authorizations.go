package messenger

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// apps.event.authorizations.list, as the Web API's: by an event's event_context
// ("4-<event>-<conversation>"), the app's own token lists who of its
// installations sees that conversation — each installation's bot, and the
// people it acts for — as authorizations: of the installations in a workspace
// the conversation is in alone (placeOf).
func (w *web) eventAuthorizations(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	as, ok := call.As.(appCaller)
	if !ok {
		return nil, slackapi.Refuse("not_allowed_token_type")
	}
	context_ := arg(call, "event_context")
	parts := strings.SplitN(context_, "-", 3)
	if len(parts) != 3 || parts[0] != "4" || parts[2] == "" {
		return nil, slackapi.Refuse("invalid_event_context")
	}
	app, err := as.data.AppByID(ctx, as.app)
	if err != nil || app.Deleted {
		return nil, slackapi.Refuse("invalid_event_context")
	}
	installations, err := as.data.Installations(ctx, app.Org, app.ID)
	if err != nil {
		return nil, err
	}
	found := []eventAuthorizationWire{}
	for _, one := range installations {
		place, err := w.workspaceOf(ctx, as.data, one)
		if err != nil {
			continue
		}
		if one.BotUser != 0 {
			if channel, err := as.data.ConversationByID(ctx, one.BotUser, place, parts[2]); err == nil && channel.IsMember && placeOfChannel(channel).holds(one) {
				bots, err := as.data.PeopleByPK(ctx, place, []int64{one.BotUser})
				if err == nil {
					found = append(found, eventAuthorizationWire{EnterpriseID: app.Org, TeamID: teamOf(one, place, channel), UserID: bots[one.BotUser].ID, IsBot: "true"})
				}
			}
		}
		people, err := as.data.TokenPeople(ctx, one.ID)
		if err != nil {
			continue
		}
		for _, person := range people {
			if channel, err := as.data.ConversationByID(ctx, person.PK, place, parts[2]); err == nil && channel.IsMember && placeOfChannel(channel).holds(one) {
				found = append(found, eventAuthorizationWire{EnterpriseID: app.Org, TeamID: teamOf(one, place, channel), UserID: person.ID, IsBot: "false"})
			}
		}
	}
	if len(found) == 0 {
		return nil, slackapi.Refuse("invalid_event_context")
	}
	return slackapi.Answer(eventAuthorizationsAnswer{Authorizations: found}), nil
}

// teamOf is the workspace an authorization names: an installation's own, or,
// for one over the whole organization, the conversation's first it is added
// to (as an event of it is told — toldAt).
func teamOf(one store.Installation, place store.Workspace, channel store.Channel) string {
	if one.Workspace == "" {
		if at := slices.IndexFunc(channel.Workspaces, one.Covers); at >= 0 {
			return channel.Workspaces[at]
		}
	}
	return place.ID
}
