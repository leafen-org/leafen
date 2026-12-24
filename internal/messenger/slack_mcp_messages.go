package messenger

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// What the MCP server's tools say of messages: a conversation's, a thread's,
// those pinned, and the reactions on one.

// plainMarks writes a message's words as they were written: its text keeps
// its own markup's three characters escaped.
var plainMarks = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&")

// writer is who wrote a message, as the tools name them, and their ID.
func (c *mcpCaller) writer(ctx context.Context, message map[string]any) (name, id string) {
	if id = mcpArg(message, "user"); id != "" {
		return c.person(ctx, id).addressed(), id
	}
	return cmpOr(mcpArg(message, "username"), mcpArg(message, "bot_id")), ""
}

// words are a message's: its text, or in brackets what it is for a line of
// the conversation's own, as someone joining, and the app it was sent by.
func (c *mcpCaller) words(message map[string]any) string {
	text := plainMarks.Replace(mcpArg(message, "text"))
	if kind := mcpArg(message, "subtype"); text == "" && kind != "" {
		text = "(" + strings.ReplaceAll(kind, "_", " ") + ")"
	}
	if via := mcpArg(message, "via"); via != "" {
		text += "\n*Sent using* " + via
	}
	return text
}

// around are a message's files, its thread and the reactions on it.
func (c *mcpCaller) around(ctx context.Context, message map[string]any) string {
	said := ""
	files, _ := message["files"].([]any)
	named := []string{}
	for _, one := range files {
		file, _ := one.(map[string]any)
		named = append(named, mcpArg(file, "name")+" (ID: "+mcpArg(file, "id")+", "+mcpArg(file, "mimetype")+", "+mcpArg(file, "size")+" Bytes)")
	}
	if len(named) > 0 {
		said += "\n> Files: " + strings.Join(named, ", ")
	}
	if count := mcpArg(message, "reply_count"); count != "" && count != "0" {
		said += "\n> Thread: " + count + " replies (latest: " + c.when(ctx, mcpArg(message, "latest_reply")) + ")"
	}
	reactions, _ := message["reactions"].([]any)
	each := []string{}
	for _, one := range reactions {
		reaction, _ := one.(map[string]any)
		each = append(each, mcpArg(reaction, "name")+" ("+mcpArg(reaction, "count")+")")
	}
	if len(each) > 0 {
		said += "\n> Reactions: " + strings.Join(each, ", ")
	}
	return said
}

// headed is where a page of messages is from.
func (c *mcpCaller) headed(ctx context.Context, channel string) string {
	name, direct := c.place(ctx, channel)
	if !direct && name != "" {
		name = "#" + name
	}
	return "Channel: " + strings.TrimSpace(name+" ("+channel+")") + "\n\n"
}

func mcpReadChannel(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	_, limit := mcpPage(args, 100, 100)
	answer, err := c.call(ctx, conversationsHistoryMethod, map[string]any{"channel": channel, "limit": strconv.Itoa(limit), "cursor": mcpArg(args, "cursor"),
		"oldest": mcpArg(args, "oldest"), "latest": mcpArg(args, "latest")})
	if err != nil {
		return "", err
	}
	said := []string{}
	messages, _ := answer["messages"].([]any)
	for _, one := range messages {
		message, _ := one.(map[string]any)
		ts, words := mcpArg(message, "ts"), c.words(message)
		name, id := c.writer(ctx, message)
		switch {
		case mcpArg(args, "response_format") != "concise":
			said = append(said, "=== Message from "+name+" ("+id+") at "+c.when(ctx, ts)+" ===\nMessage TS: "+ts+"\n"+mcpQuoted(words)+c.around(ctx, message))
		case strings.Contains(words, "\n"):
			said = append(said, name+": ["+c.when(ctx, ts)+"]\n"+mcpQuoted(words))
		default:
			said = append(said, name+": "+words+" ["+c.when(ctx, ts)+"]")
		}
	}
	if len(said) == 0 {
		said = []string{"No messages found."}
	}
	return mcpAnswer("messages", c.headed(ctx, channel)+strings.Join(said, "\n\n"), pageAfter(answer), "There are no more messages available."), nil
}

// pageAfter is where a method's next page starts, "" after the last.
func pageAfter(answer map[string]any) string {
	meta, _ := answer["response_metadata"].(map[string]any)
	return mcpArg(meta, "next_cursor")
}

func mcpReadThread(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	root, concise := mcpArg(args, "message_ts"), mcpArg(args, "response_format") == "concise"
	_, limit := mcpPage(args, 999, 100)
	// The first message comes with its replies, and counts as none of them.
	answer, err := c.call(ctx, conversationsRepliesMethod, map[string]any{"channel": channel, "ts": root, "limit": strconv.Itoa(limit + 1),
		"cursor": mcpArg(args, "cursor"), "oldest": mcpArg(args, "oldest"), "latest": mcpArg(args, "latest")})
	if err != nil {
		return "", err
	}
	// One of them in full, and in brief.
	full := func(message map[string]any) string {
		name, id := c.writer(ctx, message)
		return "From: " + name + " (" + id + ")\nTime: " + c.when(ctx, mcpArg(message, "ts")) + "\nMessage TS: " + mcpArg(message, "ts") + "\n" + mcpQuoted(c.words(message)) + c.around(ctx, message) + "\n"
	}
	brief := func(message map[string]any) string { return mcpQuoted(mcpQuoted(c.words(message))) + "\n" }
	lines, replies, total := c.headed(ctx, channel), []map[string]any{}, 0
	messages, _ := answer["messages"].([]any)
	for _, one := range messages {
		message, _ := one.(map[string]any)
		if ts, thread := mcpArg(message, "ts"), mcpArg(message, "thread_ts"); thread != "" && thread != ts {
			replies = append(replies, message)
			continue
		}
		total, _ = strconv.Atoi(mcpArg(message, "reply_count"))
		if name, _ := c.writer(ctx, message); concise {
			lines += "THREAD: [" + name + "]\n" + brief(message)
		} else {
			lines += "=== THREAD PARENT MESSAGE ===\n" + full(message)
		}
	}
	if len(replies) == 0 {
		lines += "\nNo thread messages\n"
	} else if !concise {
		lines += fmt.Sprintf("\n=== THREAD REPLIES (%d of %d replies) ===\n", len(replies), max(total, len(replies)))
	}
	for at, reply := range replies {
		if name, _ := c.writer(ctx, reply); concise {
			lines += "\n> " + name + ":\n" + brief(reply)
		} else {
			lines += fmt.Sprintf("\n--- Reply %d of %d ---\n", at+1, len(replies)) + full(reply)
		}
	}
	return mcpAnswer("messages", lines, pageAfter(answer), "There are no more messages in this thread."), nil
}

// refusedAs is a refusal's word, "" for another failure or none.
func refusedAs(err error) string {
	if refused := (*slackapi.Error)(nil); errors.As(err, &refused) {
		return refused.Code
	}
	return ""
}

func mcpReact(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	name := strings.Trim(mcpArg(args, "emoji"), ":")
	// There already, it is as asked.
	if _, err = c.call(ctx, reactionsAddMethod, map[string]any{"channel": channel, "timestamp": mcpArg(args, "message_ts"), "name": name}); err != nil && refusedAs(err) != "already_reacted" {
		return "", err
	}
	return mcpResult("Successfully added :" + name + ": reaction to the message."), nil
}

func mcpGetReactions(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	answer, err := c.call(ctx, reactionsGetMethod, map[string]any{"channel": channel, "timestamp": mcpArg(args, "message_ts"), "full": true})
	if err != nil {
		return "", err
	}
	message, _ := answer["message"].(map[string]any)
	reactions, _ := message["reactions"].([]any)
	if len(reactions) == 0 {
		return mcpResult("No reactions found on this message."), nil
	}
	lines := []string{"Reactions on message:", ""}
	for _, one := range reactions {
		reaction, _ := one.(map[string]any)
		users, _ := reaction["users"].([]any)
		who := []string{}
		for _, user := range users {
			who = append(who, c.person(ctx, fmt.Sprint(user)).identified())
		}
		lines = append(lines, ":"+mcpArg(reaction, "name")+": × "+mcpArg(reaction, "count")+" — "+strings.Join(who, ", "))
	}
	return mcpResult(strings.Join(lines, "\n")), nil
}

// mcpPin pins a message to its conversation, or takes it down; one that is as
// asked already is said to be.
func mcpPin(add bool) func(context.Context, *mcpCaller, map[string]any) (string, error) {
	return func(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
		channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
		if err != nil {
			return "", err
		}
		ts, method := mcpArg(args, "message_ts"), pinsRemoveMethod
		if add {
			method = pinsAddMethod
		}
		_, err = c.call(ctx, method, map[string]any{"channel": channel, "timestamp": ts})
		switch why := refusedAs(err); {
		case add && why == "already_pinned":
			return mcpResult("Message " + ts + " was already pinned to channel " + channel + "."), nil
		case !add && (why == "no_pin" || why == "not_pinned"):
			return mcpResult("Message " + ts + " in channel " + channel + " was not pinned, so there was nothing to unpin."), nil
		case err != nil:
			return "", err
		case add:
			return mcpResult("Pinned message " + ts + " to channel " + channel + "."), nil
		}
		return mcpResult("Unpinned message " + ts + " from channel " + channel + "."), nil
	}
}

// mostPinned is how much of a pinned message's words the list of them says.
const mostPinned = 500

func mcpListPins(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	answer, err := c.call(ctx, pinsListMethod, map[string]any{"channel": channel})
	if err != nil {
		return "", err
	}
	items, _ := answer["items"].([]any)
	if len(items) == 0 {
		return mcpResult("No pinned items found in this channel."), nil
	}
	slices.Reverse(items)
	_, limit := mcpPage(args, 100, 20)
	said := fmt.Sprintf("Pinned items in channel %s (%d):\n", channel, len(items))
	for at, one := range items[:min(limit, len(items))] {
		item, _ := one.(map[string]any)
		message, _ := item["message"].(map[string]any)
		ts, id := mcpArg(message, "ts"), mcpArg(message, "user")
		wrote := cmpOr(mcpArg(message, "username"), mcpArg(message, "bot_id"))
		if id != "" {
			wrote = c.person(ctx, id).identified()
		}
		place := "message_ts=" + ts
		if thread := mcpArg(message, "thread_ts"); thread != "" && thread != ts {
			place += " thread_ts=" + thread
		}
		pinned, _ := strconv.ParseInt(mcpArg(item, "created"), 10, 64)
		words := []rune(c.words(message))
		if len(words) > mostPinned {
			words = append(words[:mostPinned], '…')
		}
		said += fmt.Sprintf("\n%d. Message %s from %s, pinned by %s at %s\n   %s", at+1, place, wrote, c.person(ctx, mcpArg(item, "created_by")).identified(),
			time.Unix(pinned, 0).UTC().Format("2006-01-02 15:04 UTC"), strings.ReplaceAll(mcpQuoted(string(words)), "\n", "\n   "))
	}
	if left := len(items) - limit; left > 0 {
		said += fmt.Sprintf("\n\n%d more are pinned: give a larger limit to see them.", left)
	}
	return mcpResult(said), nil
}
