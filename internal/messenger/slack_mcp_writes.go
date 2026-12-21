package messenger

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The rest of Slack's MCP tools: what reads the person's channels, emoji,
// reactions and lists, and what writes — messages, drafts, reactions,
// conversations, canvases, files and lists.

func slackMCPWrites() []slackMCPTool {
	list, things := mcpText("The list's ID (F…)."), func(about string) map[string]any { return map[string]any{"type": "array", "description": about} }
	return []slackMCPTool{
		{name: "slack_send_message", title: "Send message", needs: []string{"channel_id", "message"}, run: mcpSend,
			about: "Sends a message, in standard Markdown, to a conversation or a thread; a person's user ID sends it to them directly.",
			input: map[string]any{"channel_id": mcpChannel, "message": mcpText("The message, in standard Markdown."), "thread_ts": mcpText("The thread's timestamp, to reply in it."),
				"reply_broadcast": mcpFlag("Also send a thread's reply to the conversation."), "unfurl_app_links": mcpFlag("Let apps preview its links."),
				"draft_id": mcpText("A draft this message sends, deleted once it is sent.")}},
		{name: "slack_schedule_message", title: "Schedule message", needs: []string{"channel_id", "message", "post_at"}, run: mcpSchedule,
			about: "Schedules a message, in standard Markdown, for a time to come (2 minutes to 120 days ahead).",
			input: map[string]any{"channel_id": mcpChannel, "message": mcpText("The message, in standard Markdown."), "post_at": mcpNumber("When to send it, in Unix seconds."),
				"thread_ts": mcpText("The thread's timestamp, to reply in it."), "reply_broadcast": mcpFlag("Also send a thread's reply to the conversation.")}},
		{name: "slack_send_message_draft", title: "Draft message", needs: []string{"channel_id", "message"}, run: mcpDraft,
			about: "Saves a message, in standard Markdown, as the person's draft in a conversation, for them to send; what they left there already stays, before it.",
			input: map[string]any{"channel_id": mcpChannel, "message": mcpText("The message, in standard Markdown."), "thread_ts": mcpText("The thread's timestamp, for a reply.")}},
		{name: "slack_add_reaction", title: "Add reaction", needs: []string{"channel_id", "emoji", "message_ts"}, run: mcpReact,
			about: "Adds an emoji reaction to a message.", input: map[string]any{"channel_id": mcpChannel, "emoji": mcpText("The emoji's name, without colons."), "message_ts": mcpTS}},
		{name: "slack_create_conversation", title: "Create conversation", run: mcpCreateConversation,
			about: "Makes a channel (with channel_name) and adds the people named, or opens a direct or group message with them.",
			input: map[string]any{"channel_name": mcpText("The channel's name: lowercase, hyphens, at most 80 characters; leave it out for a direct message."),
				"is_private": mcpFlag("Make the channel private."), "user_ids": things("The people's user IDs: one for a direct message, 2 to 8 for a group message.")}},
		{name: "slack_create_canvas", title: "Create a canvas", needs: []string{"title", "content"}, run: mcpCreateCanvas,
			about: "Makes a canvas of the person's from Markdown.", input: map[string]any{"title": mcpText("The canvas's title."), "content": mcpText("Its content, in canvas Markdown (without the title).")}},
		{name: "slack_update_canvas", title: "Update a canvas", needs: []string{"canvas_id"}, run: mcpUpdateCanvas,
			about: "Changes a canvas: appends or prepends Markdown, or replaces a section (section_id from slack_read_canvas) or the whole canvas.",
			input: map[string]any{"canvas_id": mcpText("The canvas's ID (F…)."), "action": mcpText("append (the default), prepend or replace."),
				"content": mcpText("The Markdown to put in."), "section_id": mcpText("The section to replace.")}},
		{name: "slack_get_file_upload_url", title: "Get a file upload URL", needs: []string{"filename", "length"}, run: mcpUploadURL,
			about: "Gives an address to send a file's bytes to, and the file's ID; the file shows once slack_complete_file_upload finishes it.",
			input: map[string]any{"filename": mcpText("The file's name."), "length": mcpNumber("Its size in bytes.")}},
		{name: "slack_complete_file_upload", title: "Complete a file upload", needs: []string{"file_id"}, run: mcpCompleteUpload,
			about: "Finishes an upload, and shares the file in a conversation with a message when one is named.",
			input: map[string]any{"file_id": mcpText("The file's ID from slack_get_file_upload_url."), "title": mcpText("The file's title."),
				"channel_id": mcpChannel, "message": mcpText("A message to share it with."), "thread_ts": mcpText("A thread to share it in.")}},
		{name: "slack_create_list", title: "Create a list", needs: []string{"name"}, run: mcpCreateList,
			about: "Makes a list, with the columns its schema names.", input: map[string]any{"name": mcpText("The list's name."), "schema": things("Its columns: [{\"key\": \"…\", \"name\": \"…\", \"type\": \"text\"}].")}},
		{name: "slack_update_list", title: "Update a list", needs: []string{"list_id"}, run: mcpUpdateList,
			about: "Renames a list.", input: map[string]any{"list_id": list, "name": mcpText("Its new name.")}},
		{name: "slack_add_list_record", title: "Add a list record", needs: []string{"list_id"}, run: mcpAddRecord,
			about: "Adds a record to a list.", input: map[string]any{"list_id": list, "initial_fields": things("[{\"column_id\": \"Col…\", \"text\": \"…\"}]: each field's value under its kind.")}},
		{name: "slack_update_list_record", title: "Update a list record", needs: []string{"list_id", "cells"}, run: mcpUpdateRecord,
			about: "Changes a list's records.", input: map[string]any{"list_id": list, "cells": things("[{\"row_id\": \"Rec…\", \"column_id\": \"Col…\", \"text\": \"…\"}].")}},
	}
}

// markdownLinks, markdownBold and the rest turn standard Markdown into the
// message markup the messenger keeps, as Slack's server posts Markdown.
var (
	markdownLink   = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)`)
	markdownBold   = regexp.MustCompile(`\*\*([^*\n]+)\*\*|__([^_\n]+)__`)
	markdownItalic = regexp.MustCompile(`(^|[^*\w])\*([^*\s][^*\n]*)\*`)
	markdownStrike = regexp.MustCompile(`~~([^~\n]+)~~`)
	markdownHead   = regexp.MustCompile(`(?m)^#{1,6}\s+(.+)$`)
)

// mrkdwn is standard Markdown as message markup; code is left as it is.
func mrkdwn(markdown string) string {
	parts := strings.Split(markdown, "```")
	for at := 0; at < len(parts); at += 2 {
		spans := strings.Split(parts[at], "`")
		for one := 0; one < len(spans); one += 2 {
			text := markdownLink.ReplaceAllString(spans[one], "<$2|$1>")
			text = markdownItalic.ReplaceAllString(text, "${1}_${2}_")
			text = markdownHead.ReplaceAllString(text, "*$1*")
			text = markdownBold.ReplaceAllStringFunc(text, func(bold string) string { return "*" + strings.Trim(bold, "*_") + "*" })
			spans[one] = markdownStrike.ReplaceAllString(text, "~$1~")
		}
		parts[at] = strings.Join(spans, "`")
	}
	return strings.Join(parts, "```")
}

func mcpSend(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	post := map[string]any{"channel": channel, "text": mrkdwn(mcpArg(args, "message")), "thread_ts": mcpArg(args, "thread_ts"),
		"reply_broadcast": mcpBool(args, "reply_broadcast", false), "unfurl_links": mcpBool(args, "unfurl_app_links", true)}
	answer, err := c.call(ctx, "chat.postMessage", post)
	if err != nil {
		return "", err
	}
	ts := mcpArg(answer, "ts")
	sent := map[string]any{"message_context": map[string]any{"message_ts": ts, "channel_id": channel}}
	if draft := mcpArg(args, "draft_id"); draft != "" {
		if _, err := c.call(ctx, "drafts.delete", map[string]any{"draft_id": draft}); err != nil {
			sent["draft_not_deleted"] = err.Error()
		}
	}
	// Sent: a link that can't be read makes it no less so.
	link, _ := c.call(ctx, "chat.getPermalink", map[string]any{"channel": channel, "message_ts": ts})
	sent["message_link"] = mcpArg(link, "permalink")
	said, _ := json.Marshal(sent)
	return string(said), nil
}

func mcpSchedule(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	answer, err := c.call(ctx, "chat.scheduleMessage", map[string]any{"channel": channel, "text": mrkdwn(mcpArg(args, "message")), "post_at": mcpArg(args, "post_at"),
		"thread_ts": mcpArg(args, "thread_ts"), "reply_broadcast": mcpBool(args, "reply_broadcast", false)})
	if err != nil {
		return "", err
	}
	said, _ := json.Marshal(map[string]any{"scheduled_message_id": mcpArg(answer, "scheduled_message_id"), "channel_id": channel, "post_at": mcpArg(answer, "post_at")})
	return string(said), nil
}

func mcpDraft(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	destinations, _ := json.Marshal([]map[string]any{{"channel_id": channel, "thread_ts": mcpArg(args, "thread_ts")}})
	// Beside what the person left there, never in its place.
	if _, err := c.call(ctx, "drafts.create", map[string]any{"destinations": string(destinations), "text": mrkdwn(mcpArg(args, "message")), "join": true}); err != nil {
		return "", err
	}
	team, _ := c.call(ctx, "auth.test", nil)
	said, _ := json.Marshal(map[string]any{"channel_link": strings.TrimSuffix(mcpArg(team, "url"), "/") + "/archives/" + channel})
	return string(said), nil
}

func mcpReact(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	name := strings.Trim(mcpArg(args, "emoji"), ":")
	if _, err := c.call(ctx, "reactions.add", map[string]any{"channel": channel, "timestamp": mcpArg(args, "message_ts"), "name": name}); err != nil {
		return "", err
	}
	return "Added :" + name + ": to the message " + mcpArg(args, "message_ts") + " in " + channel + ".", nil
}

func mcpUsers(args map[string]any) []string {
	ids := []string{}
	switch given := args["user_ids"].(type) {
	case []any:
		for _, one := range given {
			ids = append(ids, mcpArg(map[string]any{"id": one}, "id"))
		}
	case string:
		ids = strings.Split(given, ",")
	}
	return ids
}

func mcpCreateConversation(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	users := mcpUsers(args)
	if name := mcpArg(args, "channel_name"); name != "" {
		made, err := c.call(ctx, conversationsCreateMethod, map[string]any{"name": name, "is_private": mcpBool(args, "is_private", false)})
		if err != nil {
			return "", err
		}
		channel, _ := made["channel"].(map[string]any)
		said := "Created #" + mcpArg(channel, "name") + " (" + mcpArg(channel, "id") + ")."
		// The maker is in it already.
		self, _ := c.self(ctx)
		users = slices.DeleteFunc(users, func(one string) bool { return one == self })
		if len(users) > 0 {
			// The channel is there whatever becomes of its people: both are said.
			added, err := c.call(ctx, conversationsInviteMethod, map[string]any{"channel": mcpArg(channel, "id"), "users": strings.Join(users, ","), "force": true})
			if err != nil {
				return said + " Nobody was added to it: " + err.Error() + ".", nil
			}
			left := []string{}
			errs, _ := added["errors"].([]any)
			for _, one := range errs {
				why, _ := one.(map[string]any)
				left = append(left, mcpArg(why, "user")+" ("+mcpArg(why, "error")+")")
			}
			if len(left) > 0 {
				said += " Could not add " + strings.Join(left, ", ") + "."
			}
		}
		return said, nil
	}
	if len(users) == 0 {
		return "", &mcpRefusal{"user_ids_required"}
	}
	opened, err := c.call(ctx, conversationsOpenMethod, map[string]any{"users": strings.Join(users, ",")})
	if err != nil {
		return "", err
	}
	channel, _ := opened["channel"].(map[string]any)
	return "Opened the conversation " + mcpArg(channel, "id") + ".", nil
}

type mcpRefusal struct{ code string }

func (refusal *mcpRefusal) Error() string { return refusal.code }

func mcpCreateCanvas(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	made, err := c.call(ctx, "canvases.create", map[string]any{"title": mcpArg(args, "title"),
		"document_content": map[string]any{"type": "markdown", "markdown": mcpArg(args, "content")}})
	if err != nil {
		return "", err
	}
	id := mcpArg(made, "canvas_id")
	info, _ := c.call(ctx, "files.info", map[string]any{"file": id})
	file, _ := info["file"].(map[string]any)
	said, _ := json.Marshal(map[string]any{"canvas_id": id, "canvas_url": mcpArg(file, "permalink")})
	return string(said), nil
}

func mcpUpdateCanvas(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	change := map[string]any{"document_content": map[string]any{"type": "markdown", "markdown": mcpArg(args, "content")}}
	switch mcpArg(args, "action") {
	case "", "append":
		change["operation"] = "insert_at_end"
	case "prepend":
		change["operation"] = "insert_at_start"
	case "replace":
		change["operation"] = "replace"
		if section := mcpArg(args, "section_id"); section != "" {
			change["section_id"] = section
		}
	default:
		return "", &mcpRefusal{"invalid_action"}
	}
	if _, err := c.call(ctx, "canvases.edit", map[string]any{"canvas_id": mcpArg(args, "canvas_id"), "changes": []any{change}}); err != nil {
		return "", err
	}
	info, _ := c.call(ctx, "files.info", map[string]any{"file": mcpArg(args, "canvas_id")})
	file, _ := info["file"].(map[string]any)
	said, _ := json.Marshal(map[string]any{"canvas_id": mcpArg(args, "canvas_id"), "canvas_url": mcpArg(file, "permalink")})
	return string(said), nil
}

func mcpUploadURL(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	answer, err := c.call(ctx, "files.getUploadURLExternal", map[string]any{"filename": mcpArg(args, "filename"), "length": mcpArg(args, "length")})
	if err != nil {
		return "", err
	}
	said, _ := json.Marshal(map[string]any{"upload_url": mcpArg(answer, "upload_url"), "file_id": mcpArg(answer, "file_id")})
	return string(said), nil
}

func mcpCompleteUpload(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	files, _ := json.Marshal([]map[string]any{{"id": mcpArg(args, "file_id"), "title": mcpArg(args, "title")}})
	complete := map[string]any{"files": string(files)}
	if channel := mcpArg(args, "channel_id"); channel != "" {
		id, err := c.conversation(ctx, channel)
		if err != nil {
			return "", err
		}
		complete["channel_id"], complete["initial_comment"], complete["thread_ts"] = id, mrkdwn(mcpArg(args, "message")), mcpArg(args, "thread_ts")
	}
	answer, err := c.call(ctx, "files.completeUploadExternal", complete)
	if err != nil {
		return "", err
	}
	done, _ := answer["files"].([]any)
	said, _ := json.Marshal(map[string]any{"files": done})
	return string(said), nil
}

func mcpJSON(args map[string]any, name string) string {
	switch value := args[name].(type) {
	case string:
		return value
	case nil:
		return ""
	default:
		raw, _ := json.Marshal(value)
		return string(raw)
	}
}

func mcpCreateList(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	made := map[string]any{"name": mcpArg(args, "name")}
	if schema := mcpJSON(args, "schema"); schema != "" {
		made["schema"] = schema
	}
	answer, err := c.call(ctx, "slackLists.create", made)
	if err != nil {
		return "", err
	}
	said, _ := json.Marshal(map[string]any{"list_id": mcpArg(answer, "list_id")})
	return string(said), nil
}

func mcpUpdateList(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	if _, err := c.call(ctx, "slackLists.update", map[string]any{"id": mcpArg(args, "list_id"), "name": mcpArg(args, "name")}); err != nil {
		return "", err
	}
	return "Updated the list " + mcpArg(args, "list_id") + ".", nil
}

func mcpAddRecord(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	answer, err := c.call(ctx, "slackLists.items.create", map[string]any{"list_id": mcpArg(args, "list_id"), "initial_fields": mcpJSON(args, "initial_fields")})
	if err != nil {
		return "", err
	}
	item, _ := answer["item"].(map[string]any)
	said, _ := json.Marshal(map[string]any{"record_id": mcpArg(item, "id")})
	return string(said), nil
}

func mcpUpdateRecord(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	if _, err := c.call(ctx, "slackLists.items.update", map[string]any{"list_id": mcpArg(args, "list_id"), "cells": mcpJSON(args, "cells")}); err != nil {
		return "", err
	}
	return "Updated the list " + mcpArg(args, "list_id") + "'s records.", nil
}

func mcpSearchChannels(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	types := cmpOr(mcpArg(args, "channel_types"), "public_channel,private_channel")
	found, cursor := []map[string]any{}, ""
	query := strings.ToLower(mcpArg(args, "query"))
	for range 50 {
		answer, err := c.call(ctx, conversationsListMethod, map[string]any{"types": types, "exclude_archived": !mcpBool(args, "include_archived", false), "limit": "1000", "cursor": cursor})
		if err != nil {
			return "", err
		}
		channels, _ := answer["channels"].([]any)
		for _, one := range channels {
			channel, _ := one.(map[string]any)
			topic, _ := channel["topic"].(map[string]any)
			purpose, _ := channel["purpose"].(map[string]any)
			if strings.Contains(strings.ToLower(mcpArg(channel, "name")+" "+mcpArg(topic, "value")+" "+mcpArg(purpose, "value")), query) {
				found = append(found, channel)
			}
		}
		meta, _ := answer["response_metadata"].(map[string]any)
		if cursor = mcpArg(meta, "next_cursor"); cursor == "" {
			break
		}
	}
	if len(found) == 0 {
		return "No results found.", nil
	}
	slices.SortStableFunc(found, func(a, b map[string]any) int { return strings.Compare(mcpArg(a, "name"), mcpArg(b, "name")) })
	from, limit := mcpPage(args, 100, 20)
	page := found[min(from, len(found)):min(from+limit, len(found))]
	lines := append([]string{"# Channels matching \"" + mcpArg(args, "query") + "\""}, channelLines(page, mcpArg(args, "response_format"))...)
	return strings.Join(mcpNext(lines, from, limit, len(found)), "\n"), nil
}

func channelLines(channels []map[string]any, format string) []string {
	lines := []string{}
	for _, channel := range channels {
		if format == "ids_only" {
			lines = append(lines, "- "+mcpArg(channel, "id"))
			continue
		}
		line := "- #" + mcpArg(channel, "name") + " (" + mcpArg(channel, "id") + ")"
		if channel["is_private"] == true {
			line += " — private"
		}
		if channel["is_archived"] == true {
			line += " — archived"
		}
		if topic, _ := channel["topic"].(map[string]any); mcpArg(topic, "value") != "" && format != "concise" {
			line += "\n  Topic: " + mcpArg(topic, "value")
		}
		if purpose, _ := channel["purpose"].(map[string]any); mcpArg(purpose, "value") != "" && format != "concise" {
			line += "\n  Description: " + mcpArg(purpose, "value")
		}
		lines = append(lines, line)
	}
	return lines
}

func mcpUserChannels(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	_, limit := mcpPage(args, 1000, 100)
	answer, err := c.call(ctx, "users.conversations", map[string]any{"types": cmpOr(mcpArg(args, "channel_types"), "public_channel,private_channel,mpim,im"),
		"limit": strconv.Itoa(limit), "cursor": mcpArg(args, "cursor")})
	if err != nil {
		return "", err
	}
	channels := []map[string]any{}
	listed, _ := answer["channels"].([]any)
	for _, one := range listed {
		if channel, ok := one.(map[string]any); ok {
			channels = append(channels, channel)
		}
	}
	return strings.Join(nextCursor(append([]string{"# Your conversations"}, channelLines(channels, mcpArg(args, "response_format"))...), answer), "\n"), nil
}

func mcpSearchEmoji(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	answer, err := c.call(ctx, "emoji.list", nil)
	if err != nil {
		return "", err
	}
	emoji, _ := answer["emoji"].(map[string]any)
	query, lines := strings.ToLower(strings.Trim(mcpArg(args, "query"), ":")), []string{}
	for name := range emoji {
		if strings.Contains(name, query) {
			lines = append(lines, "- :"+name+":")
		}
	}
	if len(lines) == 0 {
		return "No results found.", nil
	}
	slices.Sort(lines)
	return strings.Join(append([]string{"# Emoji matching \"" + query + "\""}, lines...), "\n"), nil
}

func mcpGetReactions(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	answer, err := c.call(ctx, "reactions.get", map[string]any{"channel": channel, "timestamp": mcpArg(args, "message_ts"), "full": true})
	if err != nil {
		return "", err
	}
	message, _ := answer["message"].(map[string]any)
	reactions, _ := message["reactions"].([]any)
	if len(reactions) == 0 {
		return "No reactions.", nil
	}
	lines := []string{"# Reactions on " + mcpArg(args, "message_ts")}
	for _, one := range reactions {
		reaction, _ := one.(map[string]any)
		users, _ := reaction["users"].([]any)
		ids := []string{}
		for _, user := range users {
			ids = append(ids, mcpArg(map[string]any{"id": user}, "id"))
		}
		lines = append(lines, "- :"+mcpArg(reaction, "name")+": "+mcpArg(reaction, "count")+" — "+strings.Join(ids, ", "))
	}
	return strings.Join(lines, "\n"), nil
}

func mcpReadList(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	_, limit := mcpPage(args, 1000, 100)
	answer, err := c.call(ctx, "slackLists.items.list", map[string]any{"list_id": mcpArg(args, "list_id"), "limit": strconv.Itoa(limit), "cursor": mcpArg(args, "cursor")})
	if err != nil {
		return "", err
	}
	items, _ := answer["items"].([]any)
	lines := []string{"# List " + mcpArg(args, "list_id")}
	for _, one := range items {
		item, _ := one.(map[string]any)
		fields, _ := item["fields"].([]any)
		said := []string{}
		for _, field := range fields {
			cell, _ := field.(map[string]any)
			value := cmpOr(mcpArg(cell, "text"), mcpArg(cell, "value"))
			said = append(said, mcpArg(cell, "column_id")+": "+value)
		}
		lines = append(lines, "- "+mcpArg(item, "id")+" — "+strings.Join(said, "; "))
	}
	return strings.Join(nextCursor(lines, answer), "\n"), nil
}
