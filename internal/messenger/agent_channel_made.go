package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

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
	// The workspace it is made in, where the caller chose one ("" for theirs).
	place string
}

// codeChannelMade is a code channel just made: with its title, the message it
// was asked in and its conversation (none for one made by name), and who asked.
type codeChannelMade struct {
	channel, origin store.Channel
	asked           store.Stored
	title           string
	private         bool
	bot, asker      int64
}

// makeAgentChannel makes a code channel as the caller — the agent itself, or
// a person from a message's menu —, with its session open. The message it was
// asked in is marked once its people are in it (markMade).
func (w *web) makeAgentChannel(ctx context.Context, call *slackapi.Call, me caller, made codeChannelAsked) (codeChannelMade, error) {
	var origin store.Channel
	var asked store.Stored
	var err error
	none := codeChannelMade{}
	// Its name is its session's title: the one given, else what it was
	// asked (agent_channel_name.go).
	title, private := made.name, made.private
	if (made.from == "") != (made.at == "") {
		return none, slackapi.Refuse("invalid_origin_link")
	}
	if made.from != "" {
		if origin, err = me.data.ConversationByID(ctx, me.user.PK, me.workspace, made.from); err != nil || !readable(me, origin) {
			return none, slackapi.Refuse("invalid_origin_link")
		}
		ts, ok := store.ParseTS(made.at)
		if !ok {
			return none, slackapi.Refuse("invalid_origin_link")
		}
		if asked, err = me.data.Message(ctx, origin.PK, ts); err != nil {
			return none, slackapi.Refuse("invalid_origin_link")
		}
		if title == "" {
			title = askedTitle(asked)
		}
		if !made.privateGiven {
			private = origin.Kind != "public"
		}
	}
	if title == "" {
		return none, slackapi.Refuse("name_or_origin_required")
	}
	if utf8.RuneCountInString(title) > codeTitleMost {
		return none, slackapi.Refuse("invalid_arguments")
	}
	answer, err := w.makeConversation(ctx, with(call, map[string]any{"name": codeChannelName(title), "is_private": private, "team_id": made.place}), true, true)
	if err != nil {
		var refusal *slackapi.Error
		if errors.As(err, &refusal) {
			return none, err
		}
		return none, errors.Join(err, slackapi.Refuse("channel_creation_failed"))
	}
	id := answer["channel"].(conversationWire).ID
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	if err != nil {
		return none, err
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
		if _, err := writer.OpenAgentSession(channel.PK, 0, title, asker, w.now().Unix()); err != nil {
			return err
		}
		return writer.SetAgentState(channel.PK, 0, store.AgentState{App: made.app, Bot: made.bot, Status: "active", Looks: "{}"})
	})
	return codeChannelMade{channel: channel, origin: origin, asked: asked, title: title, private: private, bot: made.bot, asker: asker}, err
}

// markMade gives the message a code channel was made from its line and its
// card. It is told to that conversation's people as each reads the channel then,
// so whoever asked is in it before.
func (w *web) markMade(ctx context.Context, me caller, made codeChannelMade) error {
	if made.origin.PK == 0 {
		return nil
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{made.bot, made.asker})
	if bot, ok := people[made.bot]; err == nil && ok {
		err = w.markOrigin(ctx, me, made.origin, made.asked, made.channel, bot, people[made.asker], made.title, made.private)
	}
	return err
}

// agentChannelStart is a person's code channel, of an agent they choose that
// works in code channels: made from a message's menu, linked to that message
// and as private as its conversation, or by itself — public or private, in the
// workspace they choose, named as they say. It is named after the message or
// what they ask of the agent, else for its agent. The agent is in it, and its
// first message is the person's own calling on the agent with what they ask of
// it (none where it has neither a message nor an asking) — so the agent hears
// it as it hears a code channel it didn't make (app_mention). The messenger's
// own, for its screens.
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
	wanted := codeChannelAsked{app: one.app.ID, bot: one.bot.PK, asker: me.user.PK, from: arg(call, "origin_channel_id"), at: arg(call, "origin_message_ts"),
		place: arg(call, "team_id")}
	// One made from a message goes by its words: its name stands on that
	// message, before everyone there.
	if wanted.from == "" {
		wanted.name = strings.TrimSpace(arg(call, "name"))
	}
	asking := strings.TrimSpace(arg(call, "text")) != "" || arg(call, "files") != ""
	if _, given := call.Args["is_private"]; given && wanted.from == "" {
		wanted.private, wanted.privateGiven = flag(call, "is_private"), true
	}
	if wanted.name == "" && wanted.from == "" {
		if wanted.name = askedTitle(store.Stored{Text: arg(call, "text"), Blocks: arg(call, "blocks")}); wanted.name == "" {
			wanted.name = fmt.Sprintf(originWords[w.writtenFor(ctx, me.account.UserID)].fresh, cmpOr(one.bot.DisplayName, one.bot.RealName))
		}
	}
	made, err := w.makeAgentChannel(ctx, call, me, wanted)
	if err == nil {
		err = w.markMade(ctx, me, made)
	}
	if err != nil {
		return nil, err
	}
	channel, asked := made.channel, made.asked
	if _, err := w.bringIn(ctx, me, channel, []store.Person{one.bot}, false); err != nil {
		return nil, errors.Join(err, slackapi.Refuse("invite_failed"))
	}
	if wanted.from == "" && !asking {
		return slackapi.Result{"channel_id": channel.ID}, nil
	}
	// The asking goes with the files put in it, as a message with files does.
	text, blocks := w.firstSaid(ctx, me, wanted.from, asked, one.bot.ID, arg(call, "text"), arg(call, "blocks"))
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

// firstSaid is what a person begins a code channel with, as text and blocks:
// the message it was made from, if any — its link and conversation, its words
// quoted —, the agent called on, and under it what they ask of it.
func (w *web) firstSaid(ctx context.Context, me caller, origin string, asked store.Stored, agent, text, blocks string) (string, string) {
	said := "<@" + agent + ">"
	if strings.TrimSpace(text) != "" {
		said += " " + text
	}
	whole := []any{}
	if origin != "" {
		head := w.originHead(ctx, me.account.UserID, origin, asked.TS)
		said += "\n\n" + head + "\n" + quotedText(asked.Text)
		whole = append(whole, map[string]any{"type": "context", "block_id": "agent_channel_origin_context",
			"elements": []any{map[string]any{"type": "mrkdwn", "text": head, "verbatim": false}}})
		if quote := quotedBlock(asked); len(quote) > 0 {
			whole = append(whole, map[string]any{"type": "rich_text", "block_id": "agent_channel_origin_quote", "elements": quote})
		}
	}
	whole = append(whole, map[string]any{"type": "rich_text", "block_id": "agent_channel_agent_mention", "elements": []any{
		map[string]any{"type": "rich_text_section", "elements": []any{map[string]any{"type": "user", "user_id": agent}, map[string]any{"type": "text", "text": " "}}}}})
	var given []any
	if json.Unmarshal([]byte(blocks), &given) != nil || len(given) == 0 {
		given = nil
		if strings.TrimSpace(text) != "" {
			given = []any{map[string]any{"type": "rich_text", "elements": richtext.FromText(text)}}
		}
	}
	written, _ := json.Marshal(append(whole, given...))
	return said, string(written)
}

// quotedBlock is a message's rich text as a quote: its lines quoted, a list or
// a block of code of its as it is.
func quotedBlock(asked store.Stored) []any {
	var blocks []map[string]any
	if json.Unmarshal([]byte(asked.Blocks), &blocks) != nil || len(blocks) == 0 {
		blocks = nil
		_ = json.Unmarshal([]byte(richtext.FromTextBlocks(asked.Text)), &blocks)
	}
	quoted := []any{}
	for _, block := range blocks {
		if block["type"] != "rich_text" {
			continue
		}
		elements, _ := block["elements"].([]any)
		for _, element := range elements {
			if one, ok := element.(map[string]any); ok && one["type"] == "rich_text_section" {
				element = map[string]any{"type": "rich_text_quote", "elements": one["elements"]}
			}
			quoted = append(quoted, element)
		}
	}
	return quoted
}
