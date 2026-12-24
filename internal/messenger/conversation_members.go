package messenger

import (
	"context"
	"slices"
	"strconv"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// mostMembers is the most of a conversation's people one page has.
const mostMembers = 1000

// conversationsMembers is who is in a conversation, in the order they came
// in: all of them, or for an app that asks for so many (limit) that page of
// them and where the next begins — the first of those left (cursor).
func (w *web) conversationsMembers(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	members, err := me.data.MemberIDs(ctx, channel.PK)
	if err != nil {
		return nil, err
	}
	answer := conversationsMembersAnswer{Members: members}
	limit, cursor := arg(call, "limit"), arg(call, "cursor")
	if me.app == "" || limit == "" && cursor == "" {
		return slackapi.Answer(answer), nil
	}
	most := mostMembers
	if limit != "" {
		if most, err = strconv.Atoi(limit); err != nil || most < 0 || most > mostMembers {
			return nil, slackapi.Refuse("invalid_limit")
		} else if most == 0 {
			most = mostMembers
		}
	}
	from := 0
	if cursor != "" {
		if from = slices.Index(members, cursor); from < 0 {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	till := min(from+most, len(members))
	if answer.Members = members[from:till]; till < len(members) {
		answer.ResponseMetadata.NextCursor = members[till]
	}
	return slackapi.Answer(answer), nil
}
