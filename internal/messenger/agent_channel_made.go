package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// codeChannelAsked is what a code channel is made of: its agent (the app and
// its bot), the session it is for, its name or the message it was asked in
// (whose privacy it takes unless it is given), and who asked for it — the
// message's writer when none is said.
type codeChannelAsked struct {
	app, session, name, from, at string
	bot, asker                   int64
	private, privateGiven        bool
}

// makeAgentChannel makes a code channel as the caller — the agent itself, or
// a person from a message's menu —, with its session open, and answers it
// with the message it was asked in (none for one made by name).
func (w *web) makeAgentChannel(ctx context.Context, call *slackapi.Call, me caller, made codeChannelAsked) (store.Channel, store.Stored, error) {
	var origin store.Channel
	var asked store.Stored
	var err error
	name, private := made.name, made.private
	// The session's title: what it was asked, else the name it was given.
	title := name
	if (made.from == "") != (made.at == "") {
		return origin, asked, slackapi.Refuse("invalid_origin_link")
	}
	if made.from != "" {
		if origin, err = me.data.ConversationByID(ctx, me.user.PK, me.workspace, made.from); err != nil || !readable(me, origin) {
			return origin, asked, slackapi.Refuse("invalid_origin_link")
		}
		ts, ok := store.ParseTS(made.at)
		if !ok {
			return origin, asked, slackapi.Refuse("invalid_origin_link")
		}
		if asked, err = me.data.Message(ctx, origin.PK, ts); err != nil {
			return origin, asked, slackapi.Refuse("invalid_origin_link")
		}
		if name == "" {
			// What it says in plain words: a message of text alone is read
			// as Slack's mrkdwn, so "*slow*" names a session "slow".
			words := strings.Fields(richtext.Words(asked.Blocks))
			if len(words) == 0 {
				words = strings.Fields(richtext.Words(richtext.FromTextBlocks(asked.Text)))
			}
			name = nameOfTitle(strings.Join(words[:min(len(words), 6)], " "))
			title = strings.Join(words, " ")
		}
		if !made.privateGiven {
			private = origin.Kind != "public"
		}
	}
	if name == "" {
		return origin, asked, slackapi.Refuse("name_or_origin_required")
	}
	name = nameOfTitle(name)
	if runes := []rune(name); len(runes) > 72 {
		name = string(runes[:72])
	}
	free := name
	for at := 2; at < 100; at++ {
		taken, err := me.data.NameTakenIn(ctx, me.workspace.Org, free, []string{me.workspace.ID}, 0)
		if err != nil {
			return origin, asked, err
		}
		if !taken {
			break
		}
		free = fmt.Sprintf("%s-%d", name, at)
	}
	answer, err := w.conversationsCreate(ctx, with(call, map[string]any{"name": free, "is_private": private}))
	if err != nil {
		var refusal *slackapi.Error
		if errors.As(err, &refusal) {
			return origin, asked, err
		}
		return origin, asked, errors.Join(err, slackapi.Refuse("channel_creation_failed"))
	}
	id := answer["channel"].(conversationWire).ID
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	if err != nil {
		return channel, asked, err
	}
	asker := made.asker
	if asker == 0 {
		asker = asked.User
	}
	agent := store.AgentChannel{Conversation: channel.PK, App: made.app, Bot: made.bot, SessionID: made.session, Origin: origin.PK, OriginTS: asked.TS}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.AddAgentChannel(agent); err != nil {
			return err
		}
		if runes := []rune(title); len(runes) > 200 {
			title = string(runes[:200])
		}
		if _, err := writer.OpenAgentSession(channel.PK, 0, title, asker, w.now().Unix()); err != nil {
			return err
		}
		return writer.SetAgentState(channel.PK, 0, store.AgentState{App: made.app, Bot: made.bot, Status: "active", Looks: "{}"})
	})
	if err != nil || made.from == "" {
		return channel, asked, err
	}
	// The message it was made from gets its line and its card.
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{made.bot})
	if bot, ok := people[made.bot]; err == nil && ok {
		err = w.markOrigin(ctx, me, origin, asked, channel, bot, title, private)
	}
	return channel, asked, err
}

// agentChannelStart is a person's code channel, as Slack's message menu
// makes one: of an agent they choose that works in code channels, linked
// to the message it is about, the agent in it, and its first message the
// person's own calling on the agent with what they ask of it (if anything)
// — so the agent hears it as it hears a code channel it didn't make
// (app_mention). The messenger's own, for its screens.
func (w *web) agentChannelStart(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if me.app != "" || me.bot != "" {
		return nil, slackapi.Refuse("not_allowed_token_type")
	}
	one, err := w.used(ctx, me, arg(call, "app_id"))
	if err != nil {
		return nil, err
	}
	if !codeChannelsOn(one.manifest) || !one.bot.Here() {
		return nil, slackapi.Refuse("feature_disabled")
	}
	from, at := arg(call, "origin_channel_id"), arg(call, "origin_message_ts")
	if from == "" || at == "" {
		return nil, slackapi.Refuse("invalid_origin_link")
	}
	channel, _, err := w.makeAgentChannel(ctx, call, me, codeChannelAsked{app: one.app.ID, bot: one.bot.PK, asker: me.user.PK, from: from, at: at})
	if err != nil {
		return nil, err
	}
	if _, err := w.addPeople(ctx, me, channel, []store.Person{one.bot}); err != nil {
		return nil, errors.Join(err, slackapi.Refuse("invite_failed"))
	}
	// The asking goes with the files put in it, as a message with files does.
	text, blocks := callingOn(one.bot.ID, arg(call, "text"), arg(call, "blocks"))
	if files := arg(call, "files"); files != "" {
		_, err = w.filesCompleteUpload(ctx, with(call, map[string]any{"files": files, "channel_id": channel.ID, "initial_comment": text, "blocks": blocks}))
	} else {
		_, err = w.chatPostMessage(ctx, with(call, map[string]any{"channel": channel.ID, "text": text, "blocks": blocks}))
	}
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"channel_id": channel.ID}, nil
}

// codeChannelsOn is whether an app works in code channels: an agent a person
// may make one of.
func codeChannelsOn(manifest appdoc.Manifest) bool {
	return manifest.Features.CodeChannels != nil && manifest.Features.CodeChannels.Enabled
}

// callingOn is what a person asks, as text and rich text blocks, with the one
// it is asked of called on before it.
func callingOn(user, text, blocks string) (string, string) {
	said := "<@" + user + ">"
	if strings.TrimSpace(text) != "" {
		said += " " + text
	}
	mention := map[string]any{"type": "user", "user_id": user}
	var given []map[string]any
	if json.Unmarshal([]byte(blocks), &given) != nil || len(given) == 0 || given[0]["type"] != "rich_text" {
		given = []map[string]any{{"type": "rich_text", "elements": richtext.FromText(text)}}
	}
	elements, _ := given[0]["elements"].([]any)
	first := map[string]any{}
	if len(elements) > 0 {
		first, _ = elements[0].(map[string]any)
	}
	if inner, ok := first["elements"].([]any); ok && first["type"] == "rich_text_section" && len(inner) > 0 {
		first["elements"] = append([]any{mention, map[string]any{"type": "text", "text": " "}}, inner...)
	} else if ok && first["type"] == "rich_text_section" {
		first["elements"] = []any{mention}
	} else {
		elements = append([]any{map[string]any{"type": "rich_text_section", "elements": []any{mention}}}, elements...)
	}
	given[0]["elements"] = elements
	whole, _ := json.Marshal(given)
	return said, string(whole)
}
