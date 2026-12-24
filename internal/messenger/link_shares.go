package messenger

import (
	"context"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// linkSharesPage is how many of the messages a link is in are answered at a time.
const linkSharesPage = 30

// conversationsLinkShares answers where a link was said — what its details (ⓘ)
// in a conversation's files and links list —: a search for its address, so of
// the conversations the caller reads and no other. One they can't read isn't
// counted either.
func (w *web) conversationsLinkShares(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	address := arg(call, "url")
	if address == "" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	from := 0
	if cursor := arg(call, "cursor"); cursor != "" {
		if from, err = strconv.Atoi(cursor); err != nil || from < 0 {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	// Its words up to the first a text writes its own way (linkWritten).
	words := address
	if at := strings.IndexAny(address, "&<>"); at >= 0 {
		words = address[:at]
	}
	found, err := me.data.SearchPage(ctx, me.user.PK, store.Query{Phrases: []string{words}, Has: store.MarkLink,
		Kept: store.Kept{Links: linkWritten(address)}, Oldest: true, Count: true, Limit: linkSharesPage, Offset: from})
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf(found.Messages))
	if err != nil {
		return nil, err
	}
	channels := map[int64]store.Channel{}
	shares := make([]conversationLinkShareWire, 0, len(found.Messages))
	for _, message := range found.Messages {
		channel, known := channels[message.Conversation]
		if !known {
			if channel, err = me.data.ChannelByPK(ctx, me.user.PK, message.Conversation); err != nil {
				return nil, err
			}
			channels[message.Conversation] = channel
		}
		share := conversationLinkShareWire{Channel: channel.ID, ChannelName: channel.Name, TS: store.TS(message.TS)}
		if message.ThreadTS != 0 && message.ThreadTS != message.TS {
			share.ThreadTS = store.TS(message.ThreadTS)
		}
		if person, ok := people[message.User]; ok {
			share.User = person.ID
		}
		shares = append(shares, share)
	}
	next := ""
	if len(found.Messages) == linkSharesPage {
		next = strconv.Itoa(from + linkSharesPage)
	}
	return slackapi.Answer(conversationsLinkSharesAnswer{Shares: shares, Total: found.Total, TotalMore: found.More,
		ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

// linkWritten are the ways a message's text may write an address: as it is, or
// with the text's escapes.
func linkWritten(address string) []string {
	if escaped := escapedText.Replace(address); escaped != address {
		return []string{address, escaped}
	}
	return []string{address}
}
