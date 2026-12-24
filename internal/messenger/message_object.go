package messenger

import (
	"context"
	"encoding/json"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// messageObject is a message as the live line and the apps carry it: its
// record (messageRecord) as the fields of a JSON object.
func messageObject(message store.Stored, people map[int64]store.Person, team string) map[string]any {
	return slackapi.Fields(messageRecord(message, people, team))
}

// metadataFields are what a system message says beside its words, by its
// field in the message object, as the Web API's: who added someone, a channel's
// new topic, description or name.
var metadataFields = []struct {
	name  string
	field func(*messageWire) **string
}{
	{"inviter", func(m *messageWire) **string { return &m.Inviter }},
	{"topic", func(m *messageWire) **string { return &m.Topic }},
	{"purpose", func(m *messageWire) **string { return &m.Purpose }},
	{"name", func(m *messageWire) **string { return &m.Name }},
	{"old_name", func(m *messageWire) **string { return &m.OldName }},
	// The organization whose workspaces a channel was put in, which a screen of its own names in its reader's language.
	{"org", func(m *messageWire) **string { return &m.Org }},
	{"username", func(m *messageWire) **string { return &m.Username }},
	{"streaming_state", func(m *messageWire) **string { return &m.StreamingState }},
	{"via", func(m *messageWire) **string { return &m.Via }},
	{"hidden_by", func(m *messageWire) **string { return &m.HiddenBy }},
	{"canvas", func(m *messageWire) **string { return &m.Canvas }},
	{"canvas_title", func(m *messageWire) **string { return &m.CanvasTitle }},
	{"editors", func(m *messageWire) **string { return &m.Editors }},
	{"retention_days", func(m *messageWire) **string { return &m.RetentionDays }},
	{"frozen", func(m *messageWire) **string { return &m.Frozen }},
}

// messageRecord is a message as conversations.history, the live line and
// the apps show it, in its contract's shape
// (contracts/messenger-messages-wire.json).
func messageRecord(message store.Stored, people map[int64]store.Person, team string) messageWire {
	object := messageWire{Type: "message", Text: message.Text, TS: store.TS(message.TS), Team: team}
	if person, ok := people[message.User]; ok {
		object.User = person.ID
	}
	if message.Bot != "" {
		object.BotID = message.Bot
		if bot, ok := people[message.User]; ok {
			object.BotProfile = botProfileRecord(message.Bot, bot, team)
			// An app's bot says which app it is.
			object.AppID = bot.App
		}
	}
	object.Subtype = message.Subtype
	// A huddle begun in a thread stands there as a reply also sent to the
	// conversation (huddles_thread.go).
	if threadHuddleLine(message) {
		object.Subtype = "thread_broadcast"
	}
	if message.Deleted {
		// A deleted thread's parent stays for its replies, the Web API's
		// tombstone: no words, no sender's reactions.
		object.Subtype, object.Text, object.User = "tombstone", "This message was deleted.", ""
	}
	object.ClientMsgID = message.ClientMsgID
	if message.Blocks != "" && !message.Deleted {
		object.Blocks = json.RawMessage(message.Blocks)
	}
	if message.Attachments != "" && !message.Deleted {
		object.Attachments = json.RawMessage(message.Attachments)
	}
	if message.Metadata != "" {
		var metadata map[string]string
		if json.Unmarshal([]byte(message.Metadata), &metadata) == nil {
			for _, one := range metadataFields {
				if value, ok := metadata[one.name]; ok {
					*one.field(&object) = &value
				}
			}
			// The app that wrote it for its writer.
			if app := metadata["via_app"]; app != "" && object.AppID == "" {
				object.AppID = app
			}
			// The picture an app posts under, and what it tells other apps.
			if emoji, image := metadata["icon_emoji"], metadata["icon_url"]; emoji != "" || image != "" {
				object.Icons = &messageIconsWire{Emoji: emoji, Image48: image}
			}
			object.AgentViews = agentViewsSaid(metadata)
			if room := metadata["room"]; room != "" {
				object.Room = json.RawMessage(room)
			}
			if about := metadata["assistant"]; about != "" {
				object.AssistantAppThread = json.RawMessage(about)
			}
			if event := metadata["event"]; event != "" {
				object.Metadata = json.RawMessage(event)
			}
			// One an app of another server's wrote, in a channel shared with it.
			if metadata["remote_bot"] == "1" && message.Bot == "" {
				if bot, ok := people[message.User]; ok {
					object.BotID = "B" + strings.TrimPrefix(bot.ID, "U")
					object.BotProfile = botProfileRecord(object.BotID, bot, team)
				}
			}
			// The bot's own line (a channel's reminder come).
			if metadata["slackbot"] == "1" {
				object.User, object.BotID = "USLACKBOT", "B01"
			}
		}
	}
	if message.ThreadTS != 0 {
		object.ThreadTS = store.TS(message.ThreadTS)
	}
	// A reply says whose its thread is; one also sent to the conversation
	// doesn't.
	if parent, ok := people[message.ParentUser]; ok && message.ThreadTS != message.TS && !message.Broadcast {
		object.ParentUserID = parent.ID
	}
	if message.ReplyCount > 0 {
		object.ReplyCount = message.ReplyCount
		object.LatestReply = store.TS(message.LatestReply)
		object.ReplyUsers = []string{}
		for _, pk := range message.ReplyUsers {
			if person, ok := people[pk]; ok {
				object.ReplyUsers = append(object.ReplyUsers, person.ID)
			}
		}
		count := len(object.ReplyUsers)
		object.ReplyUsersCount = &count
	}
	if message.EditedTS != 0 {
		// Who edited it last, its writer where that isn't known.
		object.Edited = &messageEditedWire{User: object.User, TS: store.TS(message.EditedTS)}
		if editor, ok := people[message.EditedBy]; ok {
			object.Edited.User = editor.ID
		}
	}
	for _, reaction := range message.Reactions {
		users := []string{}
		for _, pk := range reaction.Users {
			if person, ok := people[pk]; ok {
				users = append(users, person.ID)
			}
		}
		object.Reactions = append(object.Reactions, messageReactionWire{Name: reaction.Name, Users: users, Count: len(reaction.Users)})
	}
	return object
}

// threadsMarked puts on the threads' parents among records what the Web API's
// say to their reader: that their replies are open (is_locked — never turned
// off here), whether the reader follows the thread (subscribed), and of one
// they follow how far they read it and how many replies wait for them.
func (w *web) threadsMarked(ctx context.Context, me caller, channel store.Channel, records []messageWire) error {
	parents := map[int]int64{}
	var threads []int64
	for at, record := range records {
		if ts, ok := store.ParseTS(record.TS); ok && record.ThreadTS == record.TS {
			parents[at] = ts
			threads = append(threads, ts)
		}
	}
	if len(threads) == 0 {
		return nil
	}
	follows, err := me.data.FollowsAll(ctx, me.user.PK, channel.PK, threads)
	if err != nil {
		return err
	}
	waiting, err := me.data.ThreadsWaiting(ctx, me.user.PK, channel.PK, threads)
	if err != nil {
		return err
	}
	for at, ts := range parents {
		locked, subscribed := false, follows[ts]
		records[at].IsLocked, records[at].Subscribed = &locked, &subscribed
		if one := waiting[ts]; subscribed {
			read := store.TS(one.Read)
			records[at].LastRead, records[at].UnreadCount = &read, &one.Unread
		}
	}
	return nil
}

// botProfile is who a workflow's or an app's message comes from, as the Web
// API's messages carry it (botProfileRecord) and events pass it on.
func botProfile(id string, bot store.Person, team string) map[string]any {
	return slackapi.Fields(botProfileRecord(id, bot, team))
}

// botProfileRecord is botProfile in its contract's shape
// (contracts/messenger-messages-wire.json).
func botProfileRecord(id string, bot store.Person, team string) *messageBotProfileWire {
	return &messageBotProfileWire{ID: id, Name: bot.RealName, IsWorkflowBot: strings.HasPrefix(id, "Wf"), Deleted: bot.Bot.Gone, Updated: bot.Bot.Updated,
		AppID: bot.App, UserID: bot.ID, TeamID: team, Icons: botIcons(bot)}
}

// botIcons are a bot's picture as the Web API's bots carry it, in three sizes
// always: one without a picture of its own has any app's (appPicture).
func botIcons(bot store.Person) *messageBotIconsWire {
	url := photoURL(bot.Profile)
	if url == "" {
		url = Prefix + "photos/" + appPicture
	}
	return &messageBotIconsWire{Image36: url, Image48: url, Image72: url}
}
