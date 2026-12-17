package messenger

import (
	"context"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// conversationsInfo is a conversation as its reader is shown it: with its
// details, a direct message's unread counts, and its language where asked
// (include_locale), as Slack's.
func (w *web) conversationsInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, channel.Others)
	if err != nil {
		return nil, err
	}
	object := conversationObject(me, channel, people)
	if err := w.channelDetails(ctx, me, channel, &object); err != nil {
		return nil, err
	}
	if err := w.unreadOn(ctx, me, []store.Channel{channel}, []*conversationWire{&object}); err != nil {
		return nil, err
	}
	if flag(call, "include_locale") {
		object.Locale = slackLocale(w.service.workspaceLocale(ctx, me.data, me.workspace))
	}
	return slackapi.Answer(conversationsChannelAnswer{Channel: object}), nil
}

// unreadOn puts on the direct messages among conversation objects how many
// of their messages the reader hasn't read, as Slack's say it (unread_count,
// and unread_count_display of those that matter: all of a direct
// message's).
func (w *web) unreadOn(ctx context.Context, me caller, channels []store.Channel, objects []*conversationWire) error {
	var unreads map[int64]int
	for at, channel := range channels {
		if channel.Kind != "im" {
			continue
		}
		if unreads == nil {
			listed, err := me.data.Unreads(ctx, me.user.PK)
			if err != nil {
				return err
			}
			unreads = map[int64]int{}
			for _, unread := range listed {
				unreads[unread.Conversation] = unread.Count
			}
		}
		count, shown := unreads[channel.PK], unreads[channel.PK]
		objects[at].UnreadCount, objects[at].UnreadCountDisplay = &count, &shown
	}
	return nil
}

// slackLocale is a language as Slack names one: with its region, Korean as
// ko-KR, English as en-US.
func slackLocale(tag string) string {
	if strings.Contains(tag, "-") {
		return tag
	}
	if region, ok := map[string]string{"ko": "KR", "en": "US", "ja": "JP", "zh": "CN", "de": "DE", "fr": "FR", "es": "ES", "it": "IT", "pt": "BR", "ru": "RU"}[tag]; ok {
		return tag + "-" + region
	}
	return tag
}
