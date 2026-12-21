package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A reply of one's own sent to its channel after it was written, or taken
// out of it again, as Slack's message menu does ("이 채널에 댓글 보내기",
// "채널에서 댓글 제거"): chat.update with reply_broadcast, as Slack documents
// it, puts it in the channel (alone, never with a change of its words); the
// same false and nothing else, the messenger's own, takes it out. The reply
// stays where it is in its thread either way.

// broadcastAsked says whether chat.update asks for this alone: true, or
// false with no words, blocks or cards to change.
func broadcastAsked(call *slackapi.Call) (bool, bool) {
	if arg(call, "reply_broadcast") == "" {
		return false, false
	}
	on := flag(call, "reply_broadcast")
	return on || !changesWords(call), on
}

// changesWords says whether chat.update is given anything of the message to change.
func changesWords(call *slackapi.Call) bool {
	for _, name := range []string{"text", "blocks", "attachments", "markdown_text", "metadata", "file_ids"} {
		if arg(call, name) != "" {
			return true
		}
	}
	return false
}

func (w *web) broadcastReply(ctx context.Context, me caller, channel store.Channel, message store.Stored, call *slackapi.Call, on bool) (slackapi.Result, error) {
	if on && changesWords(call) {
		return nil, slackapi.Refuse("no_dual_broadcast_content_update")
	}
	reply := message.ThreadTS != 0 && message.ThreadTS != message.TS
	if !reply || message.User != me.user.PK || message.Bot != me.bot || (message.Subtype != "" && message.Subtype != "thread_broadcast") {
		return nil, slackapi.Refuse("cant_broadcast_message")
	}
	// A channel another server keeps is changed there.
	if _, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		return nil, slackapi.Refuse("cant_broadcast_message")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetBroadcast(channel.PK, message.TS, on)
	}); err != nil {
		return nil, err
	}
	now, err := me.data.Message(ctx, channel.PK, message.TS)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{now, message}))
	if err != nil {
		return nil, err
	}
	record, before := messageRecord(now, people, me.workspace.ID), messageRecord(message, people, me.workspace.ID)
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, messageChanged(channel, record, &before, store.TS(w.now().UnixMicro())))
	}
	said := slackapi.Fields(record)
	delete(said, "ts")
	return slackapi.Answer(chatUpdateAnswer{Channel: channel.ID, TS: store.TS(message.TS), Text: now.Text, Message: said}), nil
}
