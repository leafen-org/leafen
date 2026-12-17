package messenger

import (
	"context"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// nameGroup names a group direct message, as Slack's "대화 이름 편집": any of
// its people may, the name is free text (shown to all of them), an empty
// one takes the name away. It says so in the conversation in Slack's words
// — "named the conversation “…”." and "removed the conversation name “…”."
// — and its people hear of it.
func (w *web) nameGroup(ctx context.Context, me caller, call *slackapi.Call, group store.Channel) (slackapi.Result, error) {
	name := strings.TrimSpace(arg(call, "name"))
	switch {
	case !group.IsMember:
		return nil, slackapi.Refuse("not_in_channel")
	case utf8.RuneCountInString(name) > 80:
		return nil, slackapi.Refuse("invalid_name_maxlength")
	}
	if name == group.GroupName {
		return slackapi.Answer(conversationsChannelAnswer{Channel: conversationObject(me, group, nil)}), nil
	}
	text := "named the conversation “" + name + "”."
	if name == "" {
		text = "removed the conversation name “" + group.GroupName + "”."
	}
	said, err := w.saySet(ctx, me, group, func(writer *store.Writer) error { return writer.NameGroup(group.PK, name) },
		"mpim_name", text, map[string]string{"old_name": group.GroupName, "name": name})
	if err != nil {
		return nil, err
	}
	if accounts, err := me.data.MemberAccounts(ctx, group.PK); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "mpim_rename", "channel": map[string]any{"id": group.ID, "name": name}})
	}
	return slackapi.Answer(conversationsChannelAnswer{Channel: conversationObject(me, said, nil)}), nil
}
