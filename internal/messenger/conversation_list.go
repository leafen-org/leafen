package messenger

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// conversations.list and users.conversations: what a person sees, a page at
// a time.

const (
	// conversationsAPage is how many a page holds where a call says none, as
	// Slack's, and mostConversationsAPage the most one may ask for: a greater
	// limit is taken as that.
	conversationsAPage, mostConversationsAPage = 100, 1000
	// afterConversation begins a next_cursor: the rest is the conversation
	// the page ended with.
	afterConversation = "c"
)

// listedKinds are the kinds of conversations a call's types name, "" for
// public channels alone, without those its token may not read.
func listedKinds(call *slackapi.Call) ([]string, error) {
	types := arg(call, "types")
	if types == "" {
		types = "public_channel"
	}
	kinds := []string{}
	for _, named := range strings.Split(types, ",") {
		kind, ok := map[string]string{"public_channel": "public", "private_channel": "private", "im": "im", "mpim": "mpim"}[strings.TrimSpace(named)]
		if !ok {
			return nil, slackapi.Refuse("invalid_types")
		}
		if call.MayIn(kind) {
			kinds = append(kinds, kind)
		}
	}
	return kinds, nil
}

func (w *web) conversationsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	return w.conversationsPage(ctx, me, call, 0)
}

// usersConversations are the conversations someone is in — the caller, or
// another, as far as the caller sees them.
func (w *web) usersConversations(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	whose := me.user.PK
	if id := arg(call, "user"); id != "" && id != me.user.ID {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil || !person.Here() {
			return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
		}
		// One a guest doesn't see is no one to them (guests_people.go).
		if seen, err := seesPerson(ctx, me, person.PK); err != nil {
			return nil, err
		} else if !seen {
			return nil, slackapi.Refuse("user_not_found")
		}
		whose = person.PK
	}
	answer, err := w.conversationsPage(ctx, me, call, whose)
	if err != nil || flag(call, "brief") {
		return answer, err
	}
	// Who is in each, and whether the caller is, its list leaves out, as
	// Slack's: conversations.info says it.
	listed := answer["channels"].([]conversationWire)
	channels := make([]map[string]any, 0, len(listed))
	for _, channel := range listed {
		fields := slackapi.Fields(channel)
		delete(fields, "is_member")
		delete(fields, "num_members")
		channels = append(channels, fields)
	}
	answer["channels"] = channels
	return answer, nil
}

// conversationsPage is the page of what its caller sees a call asks for:
// those a person is in, or with 0 all of them.
func (w *web) conversationsPage(ctx context.Context, me caller, call *slackapi.Call, whose int64) (slackapi.Result, error) {
	kinds, err := listedKinds(call)
	if err != nil {
		return nil, err
	}
	// A person's list is of all their workspaces, as Slack's screens of an
	// organization; team_id keeps it to one of them (an app's token keeps to
	// where the app is installed, as Slack's workspace tokens do).
	ask := store.ConversationsAsk{Workspaces: me.placeIDs(), Kinds: kinds, Standing: flag(call, "exclude_archived"), With: whose}
	if team := arg(call, "team_id"); team != "" && me.app == "" && me.bot == "" {
		if _, ok := me.in(team); !ok {
			return nil, slackapi.Refuse("team_access_not_granted")
		}
		ask.Workspaces, ask.Placed = []string{team}, team
	}
	// Those someone muted are left out of what they are in, where a call asks.
	if whose != 0 && flag(call, "exclude_muted") {
		ask.Unmuted = w.now().Unix()
	}
	limit := conversationsAPage
	if n, err := strconv.Atoi(arg(call, "limit")); err == nil && n > 0 {
		limit = min(n, mostConversationsAPage)
	}
	if cursor := arg(call, "cursor"); cursor != "" {
		after, led := strings.CutPrefix(cursor, afterConversation)
		if ask.After, err = strconv.ParseInt(after, 10, 64); err != nil || !led {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	page, next, err := me.data.ConversationsPage(ctx, me.user.PK, me.workspace.Org, ask, limit)
	if err != nil {
		return nil, err
	}
	others := []int64{me.user.PK}
	for _, channel := range page {
		others = append(others, channel.Others...)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, others)
	if err != nil {
		return nil, err
	}
	cursor := conversationsCursorWire{}
	if next != 0 {
		cursor.NextCursor = afterConversation + strconv.FormatInt(next, 10)
	}
	if flag(call, "brief") {
		channels := make([]map[string]any, 0, len(page))
		for _, channel := range page {
			channels = append(channels, briefConversation(me, channel, people))
		}
		return slackapi.Result{"channels": channels, "response_metadata": cursor}, nil
	}
	// When each was last written in is said, not what: a list is of
	// conversations, and its messages could be any size.
	objects := make([]conversationWire, len(page))
	at := make([]*conversationWire, len(page))
	for one, channel := range page {
		objects[one] = conversationObject(me, channel, people)
		objects[one].LatestTS = latestTS(channel)
		at[one] = &objects[one]
	}
	if err := w.unreadOn(ctx, me, page, at); err != nil {
		return nil, err
	}
	if err := w.connectedOn(ctx, me, page, at); err != nil {
		return nil, err
	}
	return slackapi.Answer(conversationsListAnswer{Channels: objects, ResponseMetadata: cursor}), nil
}

// latestTS is when a conversation's newest message came, "" where it has
// none.
func latestTS(channel store.Channel) string {
	if channel.Latest == 0 {
		return ""
	}
	return store.TS(channel.Latest)
}
