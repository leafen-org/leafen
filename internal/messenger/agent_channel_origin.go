package messenger

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/store"
)

// originStatusBlock is the block ID of the line a code channel's origin
// message gets, by the code channel's ID after it.
const originStatusBlock = "agent_channel_origin_status_"

// originWords are what a code channel's two lines say, written once in the
// language of who asked: under the message it was made from, whom it was
// handed to and where (the agent, the channel); and first in the channel,
// where that message is (its link, its conversation) — and the name of a code
// channel made of nothing but its agent (fresh, by the agent's name).
var originWords = map[string]struct{ handed, from, fresh string }{
	delivery.English: {handed: "Handed to <@%[1]s> in <#%[2]s>", from: "Made from <%[1]s|a message> in <#%[2]s>", fresh: "New work for %s"},
	delivery.Korean:  {handed: "<#%[2]s>에서 <@%[1]s>에게 맡겼습니다", from: "<#%[2]s>에 있는 <%[1]s|메시지>에서 만들었습니다", fresh: "%s에게 맡길 새 작업"},
}

// originHead is the line saying which message a code channel was made from,
// in the language of an account.
func (w *web) originHead(ctx context.Context, account, origin string, ts int64) string {
	return fmt.Sprintf(originWords[w.writtenFor(ctx, account)].from, w.origin()+messageLink(origin, ts), origin)
}

// quotedText is a message's text as a quote.
func quotedText(text string) string { return "> " + strings.ReplaceAll(text, "\n", "\n> ") }

// markOrigin puts on the message a code channel was made from a line under
// its words saying which agent has it and where (a context block), and the
// code channel's card (an attachment the screens draw:
// agent_channel_unfurl) — neither counting as an edit, both told to the
// conversation's people as a change.
func (w *web) markOrigin(ctx context.Context, me caller, origin store.Channel, asked store.Stored, channel store.Channel, bot, asker store.Person, title string, private bool) error {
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
	line := fmt.Sprintf(originWords[w.writtenFor(ctx, asker.AccountID)].handed, bot.ID, channel.ID)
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

// sayOrigin begins a code channel an agent made of a message: by the one who
// asked, the message's link and its conversation, and what it said under
// them.
func (w *web) sayOrigin(ctx context.Context, me caller, origin store.Channel, asked store.Stored, channel store.Channel, asker store.Person) error {
	head := w.originHead(ctx, asker.AccountID, origin.ID, asked.TS)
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
	_, _, err = w.say(ctx, me, channel, saying{text: head + ":\n" + quotedText(asked.Text), blocks: string(whole), author: store.User{PK: asker.PK, ID: asker.ID}}, nil)
	return err
}
