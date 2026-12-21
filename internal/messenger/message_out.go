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
// in what an app is told — says what Slack's of its kind says, and leaves
// out what Slack's leaves out. Inside, and between servers that share a
// channel, it always says who wrote it.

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

// goesOut makes a message's record the one that goes out.
func (message *messageWire) goesOut() {
	kind, who, team := asTold(message.Subtype, message.BotID, message.Username != nil && *message.Username != "", len(message.Files) > 0)
	message.Subtype = kind
	if !who {
		message.User, message.BotProfile = "", nil
	}
	if !team {
		message.Team = ""
	}
	if message.Root != nil {
		message.Root.goesOut()
	}
}

// messageOut is a message as a method answers it: its record gone out, as
// the fields of a JSON object.
func messageOut(message store.Stored, people map[int64]store.Person, team string) map[string]any {
	record := messageRecord(message, people, team)
	record.goesOut()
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

// fieldsOut is goesOut on the fields of a JSON object.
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
}

// rootsWhole is how many bytes of words and blocks the parents a page's
// replies carry may come to: past that, each says its first words alone, so
// a page's weight goes with its own messages, not with what they answer.
const rootsWhole = 1 << 20

// rootsOn puts on the replies also sent to their conversation the message
// that began their thread (root), as Slack's.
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
		// What an app put beside its words isn't told again, as Slack's.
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
