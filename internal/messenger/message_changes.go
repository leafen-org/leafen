package messenger

import (
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// messageChanged is the live line's word that a message in a conversation
// says something else now, as Slack's message_changed: hidden, the message
// as it stands and, where it is known, as it was; at is when it changed.
func messageChanged(channel store.Channel, now messageWire, before *messageWire, at string) realtime.Event {
	return realtime.Event(slackapi.Fields(messageChangedEventWire{Type: "message", Subtype: "message_changed", Hidden: true,
		Channel: channel.ID, ChannelType: channelType(channel.Kind), Message: now, PreviousMessage: before, TS: at, EventTS: at}))
}

// messageDeleted is the live line's word that a message (deleted, its time)
// was deleted, as Slack's message_deleted; at is when, and thread, of a
// reply, its thread's first message as it stands without it.
func messageDeleted(channel store.Channel, deleted int64, thread map[string]any, at string) realtime.Event {
	return realtime.Event(slackapi.Fields(messageDeletedEventWire{Type: "message", Subtype: "message_deleted", Hidden: true,
		Channel: channel.ID, ChannelType: channelType(channel.Kind), DeletedTS: store.TS(deleted), Thread: thread, TS: at, EventTS: at}))
}
