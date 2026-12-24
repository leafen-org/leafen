package messenger

import (
	"context"
	"maps"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A message as it goes out of the messenger — in a Web API method's answer,
// in what an app is told — says what the Web API's of its kind says, and leaves
// out what that leaves out. Inside, and between servers that share a channel,
// it always says who wrote it.

// asTold is how a message of a kind (its subtype) goes out: the kind it is
// told as, and whether it says who wrote it and of which workspace. One an
// app posted under another name than its bot's is nobody's (bot_message,
// with that name alone), and only a plain message without files says its
// workspace.
func asTold(subtype, bot string, named, files bool) (kind string, who, team bool) {
	app := strings.HasPrefix(bot, "B") && !strings.HasPrefix(bot, accessBotPrefix)
	if kind = subtype; kind == "" && named && app {
		kind = "bot_message"
	}
	return kind, !(kind == "bot_message" && named && app), kind == "" && !files
}

// webhookPost says whether a message is one posted to an incoming webhook's
// address, by its kind as it is kept.
func webhookPost(subtype, bot string) bool {
	return subtype == "bot_message" && strings.HasPrefix(bot, "B") && !strings.HasPrefix(bot, accessBotPrefix)
}

// goesOut makes a message's record the one that goes out: to an app (app), or
// to a screen, which draws an incoming webhook's as its app's.
func (message *messageWire) goesOut(app bool) {
	webhook := webhookPost(message.Subtype, message.BotID)
	kind, who, team := asTold(message.Subtype, message.BotID, message.Username != nil && *message.Username != "", len(message.Files) > 0)
	message.Subtype = kind
	if !who && !webhook {
		message.User, message.BotProfile = "", nil
	}
	if !team {
		message.Team = ""
	}
	if app {
		message.toApp(webhook)
	}
	if message.Root != nil {
		message.Root.goesOut(app)
	}
}

// lineWords are the words an app reads of a line the screens word themselves,
// after who it is of.
var lineWords = map[string]string{"channel_join": " has joined the channel", "channel_leave": " has left the channel"}

// lineRead is a message's words as an app reads them.
func lineRead(kind, user, text string) string {
	if text == "" && user != "" && lineWords[kind] != "" {
		return "<@" + user + ">" + lineWords[kind]
	}
	return text
}

// toApp makes the record of a message going out the one an app reads: the words
// of a line of its own; of what was posted to an incoming webhook its bot's ID
// alone, and of a workflow's the workflow's name in place of its bot.
func (message *messageWire) toApp(webhook bool) {
	message.Text = lineRead(message.Subtype, message.User, message.Text)
	switch {
	case webhook:
		message.User, message.AppID, message.BotProfile, message.Username, message.Icons = "", "", nil, nil, nil
	case message.Subtype == "bot_message" && strings.HasPrefix(message.BotID, "Wf") && message.BotProfile != nil:
		message.Username = &message.BotProfile.Name
		message.User, message.BotProfile = "", nil
	}
}

// messageOut is a message as a method answers it: its record gone out, as
// the fields of a JSON object; app says an app reads it.
func messageOut(message store.Stored, people map[int64]store.Person, team string, app bool) map[string]any {
	record := messageRecord(message, people, team)
	record.goesOut(app)
	return slackapi.Fields(record)
}

// eventOut is an event of the live line as an app is told it: its message,
// and those it carries, gone out.
func eventOut(event realtime.Event) realtime.Event {
	if event["type"] != "message" {
		return event
	}
	told := maps.Clone(event)
	fieldsOut(told)
	for _, name := range []string{"message", "previous_message", "root"} {
		if carried, ok := told[name].(map[string]any); ok {
			carried = maps.Clone(carried)
			fieldsOut(carried)
			told[name] = carried
		}
	}
	return told
}

// fieldsOut is goesOut and toApp on the fields of a JSON object.
func fieldsOut(message map[string]any) {
	subtype, _ := message["subtype"].(string)
	bot, _ := message["bot_id"].(string)
	name, _ := message["username"].(string)
	files, _ := message["files"].([]map[string]any)
	kind, who, team := asTold(subtype, bot, name != "", len(files) > 0)
	if kind != subtype {
		message["subtype"] = kind
	}
	if !who {
		delete(message, "user")
		delete(message, "bot_profile")
	}
	if !team {
		delete(message, "team")
	}
	user, _ := message["user"].(string)
	if text, _ := message["text"].(string); lineRead(kind, user, text) != text {
		message["text"] = lineRead(kind, user, text)
	}
	switch profile, _ := message["bot_profile"].(map[string]any); {
	case webhookPost(subtype, bot):
		for _, field := range []string{"user", "app_id", "bot_profile", "username", "icons"} {
			delete(message, field)
		}
	case kind == "bot_message" && strings.HasPrefix(bot, "Wf") && profile != nil:
		message["username"] = profile["name"]
		delete(message, "user")
		delete(message, "bot_profile")
	}
}

// rootsWhole is how many bytes of words and blocks the parents a page's
// replies carry may come to: past that, each says its first words alone, so
// a page's weight goes with its own messages, not with what they answer.
const rootsWhole = 1 << 20

// rootsOn puts on the replies also sent to their conversation the message
// that began their thread (root).
func (w *web) rootsOn(ctx context.Context, me caller, channel store.Channel, records []messageWire) error {
	times := []int64{}
	for _, record := range records {
		if ts, ok := store.ParseTS(record.ThreadTS); ok && record.Subtype == "thread_broadcast" {
			times = append(times, ts)
		}
	}
	if len(times) == 0 {
		return nil
	}
	parents, err := me.data.MessagesAt(ctx, channel.PK, times)
	if err != nil {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf(parents))
	if err != nil {
		return err
	}
	began := map[string]store.Stored{}
	for _, parent := range parents {
		// What an app put beside its words isn't told again.
		parent.Attachments = ""
		began[store.TS(parent.TS)] = parent
	}
	left, unlocked := rootsWhole, false
	for at := range records {
		parent, ok := began[records[at].ThreadTS]
		if !ok || records[at].Subtype != "thread_broadcast" {
			continue
		}
		if left -= len(parent.Text) + len(parent.Blocks); left < 0 {
			parent.Text, parent.Blocks = cutTo(parent.Text, previewLetters), ""
		}
		root := messageRecord(parent, people, me.workspace.ID)
		root.IsLocked = &unlocked
		records[at].Root = &root
	}
	return nil
}
