package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/fillbound"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// send posts a message step's message: in a channel, to people one by one,
// or in a thread. With buttons the run waits for one to be pressed.
func (turn *turn) send(ctx context.Context, step workflowdoc.Step) (*wait, error) {
	blocks, text, err := turn.words(ctx, step)
	if err != nil {
		return nil, err
	}
	buttons := []workflowdoc.Button{}
	step.Input("buttons", &buttons)
	if len(buttons) > 0 {
		elements := []any{}
		for _, button := range buttons {
			// Each its own action, as blocks are read anywhere: a copy of the
			// channel on another server keeps them so.
			element := map[string]any{"type": "button", "text": map[string]any{"type": "plain_text", "text": button.Label},
				"action_id": "workflow_" + button.ID, "value": turn.run.ID + "|" + step.ID + "|" + button.ID}
			if button.Style != "" {
				element["style"] = button.Style
			}
			if button.URL != "" {
				element["url"] = turn.state.Vars.Fill(button.URL)
			}
			elements = append(elements, element)
		}
		blocks = append(blocks, map[string]any{"type": "actions", "elements": elements})
	}
	raw, err := json.Marshal(blocks)
	if err != nil {
		return nil, err
	}
	type place struct {
		channel store.Channel
		thread  int64
	}
	places := []place{}
	switch step.Type {
	case "send_channel":
		channel, err := turn.channelOf(ctx, turn.id(step, "channel"))
		if err != nil {
			return nil, err
		}
		places = append(places, place{channel: channel})
	case "reply":
		channel, message, err := turn.message(ctx, step, "to")
		if err != nil {
			return nil, err
		}
		thread := message.TS
		if message.ThreadTS != 0 {
			thread = message.ThreadTS
		}
		places = append(places, place{channel, thread})
	default:
		for _, id := range turn.people(step, "users") {
			channel, err := turn.direct(ctx, id)
			if err != nil {
				return nil, err
			}
			places = append(places, place{channel: channel})
		}
	}
	if len(places) == 0 {
		return nil, slackapi.Refuse("no_recipient")
	}
	// The files someone put in a form go with the message that names them.
	files := []store.File{}
	for _, name := range workflowdoc.Named(step.Inputs["message"]) {
		value := turn.state.Vars[name]
		if value.Type != workflowdoc.Files && value.Type != workflowdoc.File {
			continue
		}
		for _, id := range value.IDs() {
			// As whoever published the workflow may read it: an app's step
			// may name any file.
			file, err := fileFor(ctx, turn.me, turn.me.user.PK, id)
			if err != nil {
				return nil, err
			}
			files = append(files, file)
		}
	}
	sent := []any{}
	for _, place := range places {
		ts, err := turn.post(ctx, place.channel, place.thread, text, string(raw), files...)
		if err != nil {
			return nil, err
		}
		sent = append(sent, turn.messageValue(place.channel, ts, place.thread, text))
	}
	turn.give(step, "message", workflowdoc.Message, sent[0])
	if len(step.Buttons()) > 0 {
		return &wait{}, nil
	}
	return nil, nil
}

// post puts a message of the workflow's bot in a conversation, as any
// message goes.
func (turn *turn) post(ctx context.Context, channel store.Channel, thread int64, text, blocks string, files ...store.File) (int64, error) {
	said := saying{author: turn.bot, bot: turn.workflow.ID, subtype: "bot_message", thread: thread, text: text, blocks: blocks, files: files}
	if len(files) > 0 {
		said.marks = store.MarkFile
	}
	posted, _, err := turn.web.say(ctx, turn.me, channel, said, func(writer *store.Writer, ts int64) error {
		for _, file := range files {
			if err := writer.ShareFile(file.PK, channel.PK, ts, file.User, turn.web.now()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	ts := posted.TS
	for _, file := range files {
		turn.web.tellFileShared(ctx, turn.me, channel, file.ID, turn.bot.ID)
	}
	if !turn.state.ByApp {
		turn.web.unfurlLater(turn.me, channel, ts, posted.Text, posted.Blocks, false)
	}
	return ts, nil
}

// direct is the conversation between the workflow's bot and someone, made
// the first time it writes to them.
func (turn *turn) direct(ctx context.Context, id string) (store.Channel, error) {
	person, err := turn.me.data.PersonByID(ctx, turn.me.workspace, id)
	if err != nil || person.Role == "" || person.Deactivated {
		return store.Channel{}, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
	}
	return turn.web.directBetween(ctx, caller{data: turn.me.data, user: turn.bot, workspace: turn.me.workspace}, person.PK)
}

// whisper shows a message to some people alone, in a channel they are in:
// kept nowhere, as Slack's.
func (turn *turn) whisper(ctx context.Context, step workflowdoc.Step) error {
	blocks, text, err := turn.words(ctx, step)
	if err != nil {
		return err
	}
	channel, err := turn.channelOf(ctx, turn.id(step, "channel"))
	if err != nil {
		return err
	}
	people, err := turn.me.data.PeopleByPK(ctx, turn.me.workspace, []int64{turn.bot.PK})
	if err != nil {
		return err
	}
	to := []string{}
	members, err := turn.me.data.MemberIDs(ctx, channel.PK)
	if err != nil {
		return err
	}
	for _, id := range turn.people(step, "users") {
		if !slices.Contains(members, id) {
			return slackapi.Refuse("user_not_in_channel")
		}
		person, err := turn.me.data.PersonByID(ctx, turn.me.workspace, id)
		if err != nil {
			return found(err, "user_not_found")
		}
		to = append(to, person.AccountID)
	}
	at := store.TS(turn.web.now().UnixMicro())
	turn.web.live.Send(to, realtime.Event{"type": "message", "subtype": "bot_message", "is_ephemeral": true, "channel": channel.ID, "channel_type": channelType(channel.Kind),
		"ts": at, "event_ts": at, "user": turn.bot.ID, "text": text, "blocks": blocks, "bot_profile": botProfile(turn.workflow.ID, people[turn.bot.PK], turn.me.workspace.ID)})
	return nil
}

// say posts words and what follows them on a line.
func (turn *turn) say(ctx context.Context, channel store.Channel, words string, after []any) error {
	line := []any{}
	if words != "" {
		line = append(line, map[string]any{"type": "text", "text": words + "\n"})
	}
	blocks, err := json.Marshal([]any{map[string]any{"type": "rich_text", "elements": []any{map[string]any{"type": "rich_text_section", "elements": append(line, after...)}}}})
	if err != nil {
		return err
	}
	_, err = turn.post(ctx, channel, 0, richtext.Words(string(blocks)), string(blocks))
	return err
}

// sayLines posts a title and a list under it.
func (turn *turn) sayLines(ctx context.Context, channel store.Channel, title string, lines []any) error {
	blocks, err := json.Marshal([]any{map[string]any{"type": "rich_text", "elements": []any{
		map[string]any{"type": "rich_text_section", "elements": []any{map[string]any{"type": "text", "text": title, "style": map[string]any{"bold": true}}}},
		map[string]any{"type": "rich_text_list", "style": "bullet", "elements": lines},
	}}})
	if err != nil {
		return err
	}
	_, err = turn.post(ctx, channel, 0, richtext.Words(string(blocks)), string(blocks))
	return err
}

// words are a message step's blocks with the run's values in them, each in
// the shape its variable asks for, and their plain words.
func (turn *turn) words(ctx context.Context, step workflowdoc.Step) (blocks []any, text string, err error) {
	raw, err := turn.state.Vars.FillBlocks(step.Inputs["message"], turn.shape(ctx))
	if errors.Is(err, fillbound.ErrTooLong) {
		return nil, "", slackapi.Refuse("values_too_long")
	} else if err != nil {
		return nil, "", slackapi.Refuse("invalid_blocks")
	}
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, "", err
	}
	text = slackWords(blocks)
	if !richtext.LinksAllowed(blocks) {
		return nil, "", slackapi.Refuse("invalid_blocks")
	}
	if text == "" {
		return nil, "", slackapi.Refuse("no_text")
	}
	if len([]rune(text)) > maxText {
		return nil, "", slackapi.Refuse("msg_too_long")
	}
	return blocks, text, nil
}

// shape is how the values a message names are written: people's names and
// addresses as the workflow's publisher sees them, times in their language
// and zone, as Slack's.
func (turn *turn) shape(ctx context.Context) workflowdoc.Shape {
	zone, err := turn.web.zoneOfCaller(ctx, turn.me)
	if err != nil {
		zone = time.UTC
	}
	return workflowdoc.Shape{Language: turn.web.callerLanguage(ctx, turn.me), Zone: zone, Person: func(id string) (workflowdoc.Person, bool) {
		person, err := turn.me.data.PersonByID(ctx, turn.me.workspace, id)
		if err != nil {
			return workflowdoc.Person{}, false
		}
		return workflowdoc.Person{Display: person.DisplayName, Real: person.RealName, Email: person.Profile.Email}, true
	}}
}

// slackWords are a message's plain words in Slack's text format, as a box
// writes them: what its text says escaped (&amp; &lt; &gt;), so words that
// look like a mention — a person's ID written out in its own shape — never
// call anyone.
func slackWords(blocks []any) string {
	var escaped func(node any) any
	escaped = func(node any) any {
		switch is := node.(type) {
		case []any:
			list := make([]any, len(is))
			for at, one := range is {
				list[at] = escaped(one)
			}
			return list
		case map[string]any:
			copied := map[string]any{}
			for key, one := range is {
				copied[key] = escaped(one)
			}
			if text, ok := is["text"].(string); ok && is["type"] == "text" {
				copied["text"] = slackEscape.Replace(text)
			}
			return copied
		}
		return node
	}
	raw, err := json.Marshal(escaped(blocks))
	if err != nil {
		return ""
	}
	return richtext.Words(string(raw))
}

var slackEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
