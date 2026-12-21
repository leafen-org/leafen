package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A huddle begun in a thread, as Slack's "스레드에서 허들 시작" begins one:
// the conversation's huddle all the same — one at a time, joined from its
// header —, its message a reply in that thread also sent to the
// conversation (thread_broadcast, its room's thread_root_ts the thread's),
// and what its people write in it that thread's replies.

// huddleThread is the thread a huddle is to begin in, by the time a call
// names (thread_ts): a reply named stands for its own thread; 0 where none
// is named, the conversation's own.
func (w *web) huddleThread(ctx context.Context, me caller, channel store.Channel, named string) (int64, error) {
	if named == "" {
		return 0, nil
	}
	ts, ok := store.ParseTS(named)
	if !ok {
		return 0, slackapi.Refuse("thread_not_found")
	}
	message, err := me.data.Message(ctx, channel.PK, ts)
	if err != nil {
		return 0, found(err, "thread_not_found")
	}
	// A deleted message's thread stands only as long as it has replies.
	if message.Deleted && message.ReplyCount == 0 {
		return 0, slackapi.Refuse("thread_not_found")
	}
	if message.ThreadTS != 0 && message.ThreadTS != message.TS {
		return message.ThreadTS, nil
	}
	return ts, nil
}

// threadHuddleLine says a message is a huddle's that stands as a reply also
// sent to its conversation: the reply's kind on the wire, as Slack's.
func threadHuddleLine(message store.Stored) bool {
	return message.Subtype == huddleSubtype && message.ThreadTS != 0 && message.ThreadTS != message.TS
}

// huddleLine says a message as the wire has it is a huddle's: what a person
// says, for the workflows and apps that start on that, it is not.
func huddleLine(message map[string]any) bool {
	return message["room"] != nil
}
