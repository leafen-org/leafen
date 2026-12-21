package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/store"
)

// fileMessageKinds are the kinds of message someone sends files in.
var fileMessageKinds = map[string]bool{"": true, "file_share": true, "thread_broadcast": true, "bot_message": true}

// emptiedGo takes away the messages that were a file someone deleted and
// nothing else, as Slack's go with it: they would stand with no words. One
// whose file the rules that keep files let go of stays, as the rule is of
// files; a channel another server keeps has its own say.
func (w *web) emptiedGo(ctx context.Context, me caller, shares []store.FileShare) error {
	if me.user.PK == 0 {
		return nil
	}
	for _, share := range shares {
		message, err := me.data.Message(ctx, share.Conversation, share.TS)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return err
		}
		if message.Deleted || message.Text != "" || message.Blocks != "" || message.Attachments != "" || len(message.Files) > 0 || !fileMessageKinds[message.Subtype] {
			continue
		}
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, share.Conversation)
		if err != nil {
			return err
		}
		if _, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
			continue
		}
		if err := w.deleteMessage(ctx, me, channel, message); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	return nil
}
