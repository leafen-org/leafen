package messenger

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// The tools of Slack's MCP server, under its names and arguments (read from
// listings of mcp.slack.com's tools; the test Slack's own tools/list is to
// confirm them): search, read, send and react, canvases, files and lists.

type slackMCPTool struct {
	name, title, about string
	reads              bool
	input              map[string]any
	needs              []string
	run                func(context.Context, *mcpCaller, map[string]any) (string, error)
}

func mcpText(about string) map[string]any {
	return map[string]any{"type": "string", "description": about}
}
func mcpNumber(about string) map[string]any {
	return map[string]any{"type": "integer", "description": about}
}
func mcpFlag(about string) map[string]any {
	return map[string]any{"type": "boolean", "description": about}
}

// mcpArg is an argument as text: a number or a flag said as Slack's API says it.
func mcpArg(args map[string]any, name string) string {
	switch value := args[name].(type) {
	case string:
		return value
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(value)
	case nil:
		return ""
	default:
		return fmt.Sprint(value)
	}
}

func mcpBool(args map[string]any, name string, otherwise bool) bool {
	if said := mcpArg(args, name); said != "" {
		return said == "true"
	}
	return otherwise
}

var (
	mcpCursor  = mcpText("The cursor the last answer gave, for the next page.")
	mcpLimit   = mcpNumber("The most results on a page.")
	mcpFormat  = mcpText("detailed (the default), concise or ids_only.")
	mcpChannel = mcpText("The channel's ID, or a person's user ID for the direct message with them.")
	mcpTS      = mcpText("The message's timestamp (ts).")
)

func searchInput(withTypes bool) map[string]any {
	input := map[string]any{
		"query":              mcpText("What to look for, with Slack's modifiers: in:#channel, from:@person, to:, is:thread, has:link, before:YYYY-MM-DD, after:YYYY-MM-DD, \"exact phrase\"."),
		"after":              mcpText("Only results at or after this Unix time."),
		"before":             mcpText("Only results at or before this Unix time."),
		"content_types":      mcpText("messages, files, or both, comma-separated (messages when not said)."),
		"context_channel_id": mcpText("A channel whose results come first (with sort score)."),
		"cursor":             mcpCursor, "limit": mcpLimit,
		"include_bots":       mcpFlag("Include messages from bots (false when not said)."),
		"include_context":    mcpFlag("Include the messages around each result, up to 3 before and after (true when not said)."),
		"max_context_length": mcpNumber("The most characters of each result's context."),
		"only_my_channels":   mcpFlag("Only channels the person is in."),
		"response_format":    mcpFormat,
		"sort":               mcpText("score (the default) or timestamp."),
		"sort_dir":           mcpText("desc (the default) or asc."),
	}
	if withTypes {
		input["channel_types"] = mcpText("public_channel, private_channel, mpim, im — comma-separated; all when not said.")
	}
	return input
}

func slackMCPTools() []slackMCPTool {
	return []slackMCPTool{
		{name: "slack_search_public", title: "Search public channels", reads: true, input: searchInput(false), needs: []string{"query"},
			about: "Searches messages and files in the workspace's public channels.", run: mcpSearch(false)},
		{name: "slack_search_public_and_private", title: "Search all channels", reads: true, input: searchInput(true), needs: []string{"query"},
			about: "Searches messages and files in every conversation the person can read: public and private channels, group and direct messages.", run: mcpSearch(true)},
		{name: "slack_search_channels", title: "Search channels", reads: true, needs: []string{"query"}, run: mcpSearchChannels,
			about: "Finds channels by name, topic or description.",
			input: map[string]any{"query": mcpText("Words of the channel's name, topic or description."), "channel_types": mcpText("public_channel, private_channel — comma-separated."),
				"include_archived": mcpFlag("Include archived channels."), "cursor": mcpCursor, "limit": mcpLimit, "response_format": mcpFormat}},
		{name: "slack_search_users", title: "Search users", reads: true, needs: []string{"query"}, run: mcpSearchUsers,
			about: "Finds people by name, display name, title or email.",
			input: map[string]any{"query": mcpText("Words of the person's name, title or email."), "cursor": mcpCursor, "limit": mcpLimit, "response_format": mcpFormat}},
		{name: "slack_search_emojis", title: "Search emoji", reads: true, needs: []string{"query"}, run: mcpSearchEmoji,
			about: "Finds the workspace's custom emoji by name.", input: map[string]any{"query": mcpText("Words of the emoji's name.")}},
		{name: "slack_read_channel", title: "Read a channel", reads: true, needs: []string{"channel_id"}, run: mcpReadChannel,
			about: "Reads a conversation's messages, newest first.",
			input: map[string]any{"channel_id": mcpChannel, "cursor": mcpCursor, "limit": mcpLimit, "oldest": mcpText("Only messages after this Unix time."),
				"latest": mcpText("Only messages before this Unix time."), "response_format": mcpFormat}},
		{name: "slack_read_thread", title: "Read a thread", reads: true, needs: []string{"channel_id", "message_ts"}, run: mcpReadThread,
			about: "Reads a thread: its first message and replies.",
			input: map[string]any{"channel_id": mcpChannel, "message_ts": mcpText("The thread's first message's timestamp."), "cursor": mcpCursor, "limit": mcpLimit,
				"oldest": mcpText("Only replies after this Unix time."), "latest": mcpText("Only replies before this Unix time."), "response_format": mcpFormat}},
		{name: "slack_read_canvas", title: "Read a canvas", reads: true, needs: []string{"canvas_id"}, run: mcpReadCanvas,
			about: "Reads a canvas as Markdown, with its sections' IDs.", input: map[string]any{"canvas_id": mcpText("The canvas's ID (F…).")}},
		{name: "slack_read_file", title: "Read a file", reads: true, needs: []string{"file_id"}, run: mcpReadFile,
			about: "Reads a file's details, and its text when it is plain text (a part at a time when it is long).",
			input: map[string]any{"file_id": mcpText("The file's ID (F…)."), "cursor": mcpCursor}},
		{name: "slack_read_user_profile", title: "Read a user profile", reads: true, run: mcpReadProfile,
			about: "Reads a person's profile: name, title, contact, status and time zone; the person's own when no one is named.",
			input: map[string]any{"user_id": mcpText("The person's user ID."), "include_locale": mcpFlag("Include their language."), "response_format": mcpFormat}},
		{name: "slack_list_channel_members", title: "List channel members", reads: true, needs: []string{"channel_id"}, run: mcpChannelMembers,
			about: "Lists the people in a conversation.",
			input: map[string]any{"channel_id": mcpChannel, "cursor": mcpCursor, "limit": mcpLimit, "include_bots": mcpFlag("Include bots."),
				"include_deleted": mcpFlag("Include deactivated people."), "response_format": mcpFormat}},
		{name: "slack_list_user_channels", title: "List user channels", reads: true, run: mcpUserChannels,
			about: "Lists the conversations the person is in.",
			input: map[string]any{"channel_types": mcpText("public_channel, private_channel, mpim, im — comma-separated."), "cursor": mcpCursor, "limit": mcpLimit, "response_format": mcpFormat}},
		{name: "slack_get_reactions", title: "Get reactions", reads: true, needs: []string{"channel_id", "message_ts"}, run: mcpGetReactions,
			about: "Reads a message's reactions and who added them.", input: map[string]any{"channel_id": mcpChannel, "message_ts": mcpTS}},
		{name: "slack_read_list", title: "Read a list", reads: true, needs: []string{"list_id"}, run: mcpReadList,
			about: "Reads a list's records.", input: map[string]any{"list_id": mcpText("The list's ID (F…)."), "cursor": mcpCursor, "limit": mcpLimit}},
	}
}

// slackMCPAll are every tool, those that read first.
func slackMCPAll() []slackMCPTool { return append(slackMCPTools(), slackMCPWrites()...) }

// mcpPage is a cursor as the offset it stands for.
func mcpPage(args map[string]any, most, otherwise int) (from, limit int) {
	from, _ = strconv.Atoi(mcpArg(args, "cursor"))
	limit, err := strconv.Atoi(mcpArg(args, "limit"))
	if err != nil || limit < 1 {
		limit = otherwise
	}
	return max(from, 0), min(limit, most)
}

// mcpNext says where the next page begins, when there is one.
func mcpNext(lines []string, from, limit, total int) []string {
	if from+limit < total {
		lines = append(lines, "", "Next cursor: "+strconv.Itoa(from+limit))
	}
	return lines
}

func mcpSearch(private bool) func(context.Context, *mcpCaller, map[string]any) (string, error) {
	return func(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
		types := "public_channel"
		if private {
			types = cmpOr(mcpArg(args, "channel_types"), "public_channel,private_channel,mpim,im")
		}
		_, limit := mcpPage(args, 20, 20)
		page, _ := strconv.Atoi(mcpArg(args, "cursor"))
		from := (max(page, 1) - 1) * limit
		format := mcpArg(args, "response_format")
		around := mcpBool(args, "include_context", true) && format != "ids_only" && format != "concise"
		most, _ := strconv.Atoi(mcpArg(args, "max_context_length"))
		search := map[string]any{"query": mcpArg(args, "query"), "channel_types": types, "content_types": cmpOr(mcpArg(args, "content_types"), "messages"),
			"limit": strconv.Itoa(limit), "cursor": mcpArg(args, "cursor"), "include_bots": mcpBool(args, "include_bots", false),
			"after": mcpArg(args, "after"), "before": mcpArg(args, "before"), "sort": mcpArg(args, "sort"), "sort_dir": mcpArg(args, "sort_dir"),
			"only_my_channels": mcpBool(args, "only_my_channels", false), "context_channel_id": mcpArg(args, "context_channel_id"),
			"include_context_messages": around}
		found, err := c.call(ctx, "assistant.search.context", search)
		if err != nil {
			return "", err
		}
		results, _ := found["results"].(map[string]any)
		messages, _ := results["messages"].([]any)
		files, _ := results["files"].([]any)
		if len(messages)+len(files) == 0 {
			if page > 1 {
				return "No more results.", nil
			}
			return "No results found.", nil
		}
		lines := []string{"# Search Results for \"" + mcpArg(args, "query") + "\""}
		if len(messages) > 0 {
			lines = append(lines, "", "## Messages")
		}
		for at, one := range messages {
			match, _ := one.(map[string]any)
			channel, ts := mcpArg(match, "channel_id"), mcpArg(match, "message_ts")
			if format == "ids_only" {
				lines = append(lines, "- "+channel+" "+ts)
				continue
			}
			place := channel
			if name := mcpArg(match, "channel_name"); name != "" {
				place = "#" + name + " (" + channel + ")"
			}
			lines = append(lines, "", fmt.Sprintf("### Result %d", from+at+1), "Channel: "+place, "From: "+mcpArg(match, "author_name")+" ("+mcpArg(match, "author_user_id")+")",
				"Time: "+c.when(ctx, ts), "Message_ts: "+ts)
			if thread := mcpArg(match, "thread_ts"); thread != "" && thread != ts {
				lines = append(lines, "Thread_ts: "+thread)
			}
			if format != "concise" {
				lines = append(lines, "Permalink: "+mcpArg(match, "permalink"))
			}
			if context, ok := match["context_messages"].(map[string]any); ok {
				lines = append(lines, contextLines("Before:", context["before"], most)...)
				lines = append(lines, "Text:", mcpArg(match, "content"))
				lines = append(lines, contextLines("After:", context["after"], most)...)
				continue
			}
			lines = append(lines, "Text:", mcpArg(match, "content"))
		}
		if len(files) > 0 {
			lines = append(lines, "", "## Files")
			for _, one := range files {
				file, _ := one.(map[string]any)
				lines = append(lines, "- "+mcpArg(file, "title")+" ("+mcpArg(file, "file_id")+", "+mcpArg(file, "file_type")+") "+mcpArg(file, "permalink"))
			}
		}
		meta, _ := found["response_metadata"].(map[string]any)
		if next := mcpArg(meta, "next_cursor"); next != "" {
			lines = append(lines, "", "Next cursor: "+next)
		} else if found["page_limit_reached"] == true {
			lines = append(lines, "", "There are more results than can be read a page at a time: narrow the search to see them.")
		}
		return strings.Join(lines, "\n"), nil
	}
}

// contextLines are the messages said on one side of a result, each cut at
// most characters of them in all when most is given.
func contextLines(head string, said any, most int) []string {
	messages, _ := said.([]any)
	if len(messages) == 0 {
		return nil
	}
	lines, left := []string{head}, most
	for _, one := range messages {
		message, _ := one.(map[string]any)
		text := []rune(mcpArg(message, "text"))
		if most > 0 && len(text) > left {
			text = append(text[:max(left, 0)], '…')
		}
		left -= len(text)
		lines = append(lines, "- "+mcpArg(message, "author_name")+" ("+mcpArg(message, "ts")+"): "+strings.ReplaceAll(string(text), "\n", "\n  "))
		if most > 0 && left <= 0 {
			break
		}
	}
	return lines
}
