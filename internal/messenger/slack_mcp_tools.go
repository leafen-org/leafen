package messenger

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The tools of Slack's MCP server, under its names and with its arguments:
// search, read, send and react, canvases, files and lists.

type slackMCPTool struct {
	name, title, about string
	reads              bool
	// again says calling it once more with the same arguments changes nothing
	// further, as every one that reads; overwrites, that it puts something in
	// place of what was there.
	again, overwrites bool
	input             map[string]any
	needs             []string
	// scopes are what a token needs for it to be offered: any one of them,
	// one that is several with a + all of these.
	scopes []string
	run    func(context.Context, *mcpCaller, map[string]any) (string, error)
}

// offered says whether a token granted some scopes is offered the tool.
func (tool slackMCPTool) offered(granted map[string]bool) bool {
	return slices.ContainsFunc(tool.scopes, func(one string) bool {
		return !slices.ContainsFunc(strings.Split(one, "+"), func(scope string) bool { return !granted[scope] })
	})
}

// listed is the tool as tools/list says it.
func (tool slackMCPTool) listed() *mcp.Tool {
	schema := map[string]any{"type": "object", "properties": tool.input, "required": tool.needs}
	if tool.input == nil {
		schema["properties"] = map[string]any{}
	}
	if tool.needs == nil {
		schema["required"] = []string{}
	}
	raw, _ := json.Marshal(schema)
	yes := true
	return &mcp.Tool{Name: tool.name, Title: tool.title, Description: tool.about, InputSchema: json.RawMessage(raw), Annotations: &mcp.ToolAnnotations{
		Title: tool.title, ReadOnlyHint: tool.reads, DestructiveHint: &tool.overwrites, IdempotentHint: tool.reads || tool.again, OpenWorldHint: &yes}}
}

// The scopes a search, or a read of a conversation, needs one of.
var (
	mcpSearchesAnywhere = []string{"search:read.private", "search:read.mpim", "search:read.im", "search:read"}
	mcpReadsMessages    = []string{"channels:history", "groups:history", "mpim:history", "im:history"}
)

func mcpText(about string) map[string]any {
	return map[string]any{"type": "string", "description": about}
}
func mcpNumber(about string) map[string]any {
	return map[string]any{"type": "integer", "description": about}
}
func mcpFlag(about string) map[string]any {
	return map[string]any{"type": "boolean", "description": about}
}
func mcpOneOf(about string, words ...string) map[string]any {
	return map[string]any{"type": "string", "enum": words, "description": about}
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
	mcpFormat  = mcpOneOf("How much is said of each: detailed (the default), concise, or ids_only.", "detailed", "concise", "ids_only")
	mcpDetail  = mcpOneOf("How much is said of each: detailed (the default) or concise.", "detailed", "concise")
	mcpWanted  = map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Words that must all be there, each a single word or an exact phrase in double quotes: the names and nouns of the subject, as its writer would put them."}
	mcpAsked   = mcpText("What the person wants to know, in their own words. What is found goes by the keywords and filters.")
	mcpChannel = mcpText("The channel's ID, or a person's user ID for the direct message with them.")
	mcpTS      = mcpText("The message's timestamp (ts).")
)

func searchInput(withTypes bool) map[string]any {
	input := map[string]any{
		"keywords":               mcpWanted,
		"filters":                mcpText("Who, where, when and what kind, as search modifiers: in:<#C…>, from:<@U…>, to:<@U…>, is:thread, has:link, has:pin, before:YYYY-MM-DD, after:YYYY-MM-DD, on:YYYY-MM-DD."),
		"natural_language_query": mcpAsked,
		"after":                  mcpText("Only results at or after this Unix time."),
		"before":                 mcpText("Only results at or before this Unix time."),
		"content_types":          mcpText("messages, files, or both, comma-separated (messages when not said)."),
		"context_channel_id":     mcpText("A channel whose results come first (with sort score)."),
		"cursor":                 mcpCursor, "limit": mcpNumber("The most results on a page, up to 20 (20 when not said)."),
		"include_bots":       mcpFlag("Include messages from bots (false when not said)."),
		"include_context":    mcpFlag("Include the messages around each result, up to 3 before and after (true when not said; never with concise)."),
		"max_context_length": mcpNumber("The most characters of each result's context."),
		"only_my_channels":   mcpFlag("Only channels the person is in."),
		"response_format":    mcpDetail,
		"sort":               mcpOneOf("score (the default) or timestamp.", "score", "timestamp"),
		"sort_dir":           mcpOneOf("desc (the default) or asc.", "asc", "desc"),
	}
	if withTypes {
		input["channel_types"] = mcpText("public_channel, private_channel, mpim, im — comma-separated; every kind the connection may search when not said.")
	}
	return input
}

func slackMCPTools() []slackMCPTool {
	const how = " Put the words to look for in keywords and the people, channels and dates in filters: one of the two at least. Finding nothing, try fewer or other keywords."
	conversations := []string{"channels:read", "groups:read", "mpim:read", "im:read"}
	return []slackMCPTool{
		{name: "slack_search_public", title: "Search public messages and files", reads: true, input: searchInput(false), scopes: []string{"search:read.public", "search:read"},
			about: "Searches messages and files in the workspace's public channels." + how, run: mcpSearch(false)},
		{name: "slack_search_public_and_private", title: "Search messages and files", reads: true, input: searchInput(true), scopes: mcpSearchesAnywhere,
			about: "Searches messages and files in every conversation the person can read: public and private channels, group and direct messages. Ask the person before you look through what is private." + how, run: mcpSearch(true)},
		{name: "slack_search_channels", title: "Search channels", reads: true, run: mcpSearchChannels, scopes: []string{"search:read.public", "search:read.private", "search:read"},
			about: "Finds channels by name, topic or description: every one of keywords is in one of them. A channel's ID ends its permalink; read its messages with slack_read_channel.",
			input: map[string]any{"keywords": mcpWanted, "natural_language_query": mcpAsked, "channel_types": mcpText("public_channel (when not said), private_channel — comma-separated."),
				"code_channels_only": mcpFlag("Only agents' code channels."), "include_archived": mcpFlag("Include archived channels."),
				"cursor": mcpCursor, "limit": mcpNumber("The most results on a page, up to 20 (20 when not said)."), "response_format": mcpDetail}},
		{name: "slack_search_users", title: "Search users", reads: true, run: mcpSearchUsers, scopes: []string{"search:read.users", "search:read"},
			about: "Finds people by name, display name, title or email: every one of keywords is in one of them, none of those with a - before it.",
			input: map[string]any{"keywords": mcpWanted, "natural_language_query": mcpAsked, "cursor": mcpCursor, "limit": mcpNumber("The most people on a page, up to 20 (20 when not said)."), "response_format": mcpDetail}},
		{name: "slack_search_emojis", title: "Search emojis", reads: true, needs: []string{"query"}, run: mcpSearchEmoji, scopes: []string{"emoji:read"},
			about: "Finds the workspace's custom emoji by name.", input: map[string]any{"query": mcpText("Words of the emoji's name.")}},
		{name: "slack_read_channel", title: "Read channel messages", reads: true, needs: []string{"channel_id"}, run: mcpReadChannel, scopes: mcpReadsMessages,
			about: "Reads a conversation's messages, newest first; a thread's replies are read with slack_read_thread.",
			input: map[string]any{"channel_id": mcpChannel, "cursor": mcpCursor, "limit": mcpNumber("The most messages on a page, 1 to 100 (100 when not said)."),
				"oldest": mcpText("Only messages after this Unix time."), "latest": mcpText("Only messages before this Unix time."), "response_format": mcpDetail}},
		{name: "slack_read_thread", title: "Read thread messages", reads: true, needs: []string{"channel_id", "message_ts"}, run: mcpReadThread, scopes: mcpReadsMessages,
			about: "Reads a thread: its first message and replies.",
			input: map[string]any{"channel_id": mcpChannel, "message_ts": mcpText("The thread's first message's timestamp."), "cursor": mcpCursor,
				"limit":  mcpNumber("The most replies on a page, 1 to 999 (100 when not said)."),
				"oldest": mcpText("Only replies after this Unix time."), "latest": mcpText("Only replies before this Unix time."), "response_format": mcpDetail}},
		{name: "slack_read_canvas", title: "Read a canvas", reads: true, needs: []string{"canvas_id"}, run: mcpReadCanvas, scopes: []string{"canvases:read"},
			about: "Reads a canvas as Markdown, and each of its sections by its ID, for slack_update_canvas.", input: map[string]any{"canvas_id": mcpText("The canvas's ID (F…).")}},
		{name: "slack_read_file", title: "Read file", reads: true, needs: []string{"file_id"}, run: mcpReadFile, scopes: []string{"files:read"},
			about: "Reads what a file is, and its text when it is plain text or a canvas (a part at a time when it is long).",
			input: map[string]any{"file_id": mcpText("The file's ID (F…)."), "cursor": mcpCursor}},
		{name: "slack_read_user_profile", title: "Read a user profile", reads: true, run: mcpReadProfile, scopes: []string{"users:read+users:read.email"},
			about: "Reads a person's profile: name, title, contact, status and time zone; the person's own when no one is named.",
			input: map[string]any{"user_id": mcpText("The person's user ID."), "include_locale": mcpFlag("Include their language."), "response_format": mcpDetail}},
		{name: "slack_list_channel_members", title: "List channel members", reads: true, needs: []string{"channel_id"}, run: mcpChannelMembers, scopes: conversations,
			about: "Lists the people in a conversation, bots and deactivated people left out unless asked for (ids_only says every ID).",
			input: map[string]any{"channel_id": mcpChannel, "cursor": mcpCursor, "limit": mcpNumber("The most people on a page, up to 30 (30 when not said)."), "include_bots": mcpFlag("Include bots."),
				"include_deleted": mcpFlag("Include deactivated people."), "response_format": mcpFormat}},
		{name: "slack_list_user_channels", title: "List user channels", reads: true, run: mcpUserChannels, scopes: conversations,
			about: "Lists the conversations the person is in: their channels, and their direct and group messages when types names them.",
			input: map[string]any{"types": mcpText("public_channel, private_channel, mpim, im — comma-separated (the two kinds of channel when not said)."),
				"shared": mcpText("any (the default), slack_connect for channels shared with another organization alone, or internal for the others."), "name_prefix": mcpText("Only those whose name starts so."),
				"exclude_archived": mcpFlag("Leave archived channels out."), "cursor": mcpCursor, "limit": mcpNumber("The most conversations on a page, up to 200 (50 when not said)."),
				"format": mcpText("full (the default), ids_only or names_only."), "team_id": mcpText("One workspace's ID (T…), to list its own alone.")}},
		{name: "slack_get_reactions", title: "Get reactions on a message", reads: true, needs: []string{"channel_id", "message_ts"}, run: mcpGetReactions, scopes: []string{"reactions:read"},
			about: "Reads a message's reactions and who added them.", input: map[string]any{"channel_id": mcpChannel, "message_ts": mcpTS}},
		{name: "slack_list_pins", title: "List pinned items in a channel", reads: true, needs: []string{"channel_id"}, run: mcpListPins, scopes: []string{"pins:read"},
			about: "Lists the messages pinned in a conversation, the last pinned first, with who pinned each and when.",
			input: map[string]any{"channel_id": mcpChannel, "limit": mcpNumber("The most pins, up to 100 (20 when not said).")}},
	}
}

// slackMCPAll are every tool, those that read first.
func slackMCPAll() []slackMCPTool {
	return slices.Concat(slackMCPTools(), slackMCPWrites(), slackMCPListTools(), slackMCPTodoTools())
}

// mcpPage is a cursor as the offset it stands for.
func mcpPage(args map[string]any, most, otherwise int) (from, limit int) {
	from, _ = strconv.Atoi(mcpArg(args, "cursor"))
	limit, err := strconv.Atoi(mcpArg(args, "limit"))
	if err != nil || limit < 1 {
		limit = otherwise
	}
	return max(from, 0), min(limit, most)
}
