package messenger

import (
	"context"
	"errors"
	"math"
	"strconv"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The Huddles view, as Slack's: the huddles going on in the caller's
// conversations, then those of late they took part in or missed — a direct
// message's that rang them as it began, which they didn't join —, a page at
// a time, the latest first. Its filters, as Slack's: missed only
// (type=missed), of some conversations (channels), with some people (with),
// begun within some days (after, until — Unix seconds), whose thread has a
// reply (has=thread). Each says whether the caller missed it and how many
// replies its thread holds; the first page names too the conversations
// they huddled in most this past week, for the view to suggest one there
// again.

// huddleSuggestionsSince is how far back the view's suggestions look.
const huddleSuggestionsSince = 7 * 24 * 60 * 60

func (w *web) huddlesList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	wanted := store.HuddlesWanted{Before: math.MaxInt64, Missed: arg(call, "type") == "missed", HasThread: arg(call, "has") == "thread"}
	cursor := arg(call, "cursor")
	if cursor != "" {
		if wanted.Before, err = strconv.ParseInt(cursor, 10, 64); err != nil {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	for name, bound := range map[string]*int64{"after": &wanted.After, "until": &wanted.Until} {
		if given := arg(call, name); given != "" {
			if *bound, err = strconv.ParseInt(given, 10, 64); err != nil || *bound < 0 {
				return nil, slackapi.Refuse("invalid_arguments")
			}
		}
	}
	channels, err := names(call, "channels")
	if err != nil {
		return nil, err
	}
	for _, id := range channels {
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
		if err != nil {
			return nil, found(err, "channel_not_found")
		}
		wanted.Conversations = append(wanted.Conversations, channel.PK)
	}
	with, err := names(call, "with")
	if err != nil {
		return nil, err
	}
	for _, id := range with {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil {
			return nil, found(err, "user_not_found")
		}
		wanted.With = append(wanted.With, person.PK)
	}
	const atOnce = 30
	open, err := me.data.OpenHuddlesOf(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	past, err := me.data.HuddlesListed(ctx, me.user.PK, wanted, atOnce+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(past) > atOnce {
		past = past[:atOnce]
		next = strconv.FormatInt(past[atOnce-1].StartedAt, 10)
	}
	active, err := w.roomsOf(ctx, me, open, nil)
	if err != nil {
		return nil, err
	}
	ended, err := w.roomsOf(ctx, me, nil, past)
	if err != nil {
		return nil, err
	}
	answer := slackapi.Result{"active": active, "past": ended, "response_metadata": map[string]any{"next_cursor": next}}
	if cursor == "" {
		if answer["suggestions"], err = w.huddleSuggestions(ctx, me); err != nil {
			return nil, err
		}
	}
	return answer, nil
}

// roomsOf are huddles as the view lists them, of conversations the caller
// still sees: those going on, or those listed with whether they missed each
// and its thread's replies.
func (w *web) roomsOf(ctx context.Context, me caller, open []store.Huddle, listed []store.ListedHuddle) ([]map[string]any, error) {
	for _, one := range open {
		listed = append(listed, store.ListedHuddle{Huddle: one})
	}
	rooms := []map[string]any{}
	for _, one := range listed {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, one.Conversation)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		room, err := w.roomObject(ctx, me.data, me.workspace, channel.ID, one.Huddle)
		if err != nil {
			return nil, err
		}
		if one.EndedAt != 0 {
			room["missed"], room["reply_count"] = one.Missed, one.Replies
		}
		rooms = append(rooms, room)
	}
	return rooms, nil
}

// huddleSuggestions are the conversations the caller huddled in most this
// past week, three at most: how many times, and the faces of who with.
func (w *web) huddleSuggestions(ctx context.Context, me caller) ([]map[string]any, error) {
	places, err := me.data.HuddlePlaces(ctx, me.user.PK, w.now().Unix()-huddleSuggestionsSince, 3)
	if err != nil {
		return nil, err
	}
	suggested := []map[string]any{}
	for _, place := range places {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, place.Conversation)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		people, err := me.data.PeopleByPK(ctx, me.workspace, place.People)
		if err != nil {
			return nil, err
		}
		faces := []string{}
		for _, pk := range place.People {
			faces = append(faces, people[pk].ID)
		}
		suggested = append(suggested, map[string]any{"channel": channel.ID, "count": place.Count, "users": faces})
	}
	return suggested, nil
}
