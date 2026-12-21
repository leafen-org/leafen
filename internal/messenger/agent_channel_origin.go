package messenger

import (
	"context"
	"encoding/json"
	"strings"

	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/store"
)

// originStatusBlock is the block ID of the line a code channel's origin
// message gets, by the code channel's ID after it, as Slack's.
const originStatusBlock = "agent_channel_origin_status_"

// markOrigin puts on the message a code channel was made from what Slack
// puts there: under its words a line saying who the session is with and
// where (a context block, in Slack's words, which the message keeps as they
// are in every language), and the code channel's card (an attachment the
// screens draw: agent_channel_unfurl) — neither counting as an edit, both
// told to the conversation's people as a change.
func (w *web) markOrigin(ctx context.Context, me caller, origin store.Channel, asked store.Stored, channel store.Channel, bot store.Person, title string, private bool) error {
	var blocks []map[string]any
	if json.Unmarshal([]byte(asked.Blocks), &blocks) != nil || len(blocks) == 0 {
		blocks = nil
		_ = json.Unmarshal([]byte(richtext.FromTextBlocks(asked.Text)), &blocks)
	}
	id := originStatusBlock + channel.ID
	kept := blocks[:0]
	for _, block := range blocks {
		if block["block_id"] != id {
			kept = append(kept, block)
		}
	}
	line := "Started a session with <@" + bot.ID + "> in <#" + channel.ID + ">"
	kept = append(kept, map[string]any{"type": "context", "block_id": id, "elements": []any{map[string]any{"type": "mrkdwn", "text": line, "verbatim": false}}})
	var attachments []map[string]any
	_ = json.Unmarshal([]byte(asked.Attachments), &attachments)
	last := 0
	for _, one := range attachments {
		if number, ok := one["id"].(float64); ok && int(number) > last {
			last = int(number)
		}
	}
	card := map[string]any{"channel_id": channel.ID, "channel_name": title, "is_private": private, "agent_bot_user_id": bot.ID}
	// Who is in the channel it came from may come in, where it isn't private.
	if !private {
		card["joinable_from_channel_id"] = origin.ID
	}
	attachments = append(attachments, map[string]any{"agent_channel_unfurl": card, "id": last + 1, "fallback": "Code channel"})
	madeBlocks, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	madeAttachments, err := json.Marshal(attachments)
	if err != nil {
		return err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetBlocks(origin.PK, asked.TS, string(madeBlocks)); err != nil {
			return err
		}
		return writer.SetAttachments(origin.PK, asked.TS, string(madeAttachments))
	}); err != nil {
		return err
	}
	after, err := me.data.Message(ctx, origin.PK, asked.TS)
	if err != nil {
		return err
	}
	w.announceChanged(ctx, me, origin, asked, after)
	return nil
}

// sayOrigin begins a code channel an agent made of a message as Slack's
// does: by the one who asked, the message's link ("Context") and its
// conversation, and what it said under them — in Slack's words, kept as
// they are in every language.
func (w *web) sayOrigin(ctx context.Context, me caller, origin store.Channel, asked store.Stored, channel store.Channel, asker store.Person) error {
	link := w.origin() + messageLink(origin.ID, asked.TS)
	head := "<" + link + "|Context> from <#" + origin.ID + ">"
	blocks := []map[string]any{{"type": "context", "block_id": "agent_channel_origin_context", "elements": []any{map[string]any{"type": "mrkdwn", "text": head, "verbatim": false}}}}
	var said []map[string]any
	if json.Unmarshal([]byte(asked.Blocks), &said) != nil || len(said) == 0 {
		said = nil
		_ = json.Unmarshal([]byte(richtext.FromTextBlocks(asked.Text)), &said)
	}
	for _, block := range said {
		if block["type"] == "rich_text" {
			blocks = append(blocks, block)
		}
	}
	whole, err := json.Marshal(blocks)
	if err != nil {
		return err
	}
	quoted := "> " + strings.ReplaceAll(asked.Text, "\n", "\n> ")
	_, _, err = w.say(ctx, me, channel, saying{text: head + ":\n" + quoted, blocks: string(whole), author: store.User{PK: asker.PK, ID: asker.ID}}, nil)
	return err
}
