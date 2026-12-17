package messenger

import (
	"net/url"
	"regexp"
	"strings"

	"leafen.org/leafen/internal/agenttools"
)

// SearchTool is the tool that searches the person's messages, which an agent
// searching Leafen's pages alone is pointed at (app.Service.SearchTool).
const SearchTool = Name + "-search"

// messageTime is a message's time in its link: p, then its ts without the dot.
var messageTime = regexp.MustCompile(`^p(\d{10})(\d{6})$`)

// conversationID is a conversation's ID: a channel's (C…), a direct
// message's (D…) or a group message's (G…).
var conversationID = regexp.MustCompile(`^[CDG][A-Z0-9]+$`)

// Links are the messenger's addresses a person copies — a message's, a
// channel's, a canvas's, a list's, the conversation open in the address bar —
// each with the tool that reads what it names, as the links are made
// (chat.getPermalink, the screens' address.ts): an agent handed one for a
// page is told that call (app.Service.Links).
func Links() []agenttools.Link {
	return []agenttools.Link{
		// A message's, a reply's with its thread's ts after it: the thread, from its first message.
		{Path: Prefix + "archives/{channel}/{message}", Tool: Name + "-read-thread",
			Arguments: func(wildcard func(string) string, query url.Values) map[string]any {
				time := messageTime.FindStringSubmatch(wildcard("message"))
				if time == nil || !conversationID.MatchString(wildcard("channel")) {
					return nil
				}
				ts := time[1] + "." + time[2]
				if thread := strings.TrimSpace(query.Get("thread_ts")); thread != "" {
					ts = thread
				}
				return map[string]any{"channel": wildcard("channel"), "ts": ts}
			}},
		{Path: Prefix + "archives/{channel}", Tool: Name + "-read-channel", Arguments: conversation("channel")},
		{Path: Prefix + "client/{team}/{conversation}", Tool: Name + "-read-channel", Arguments: conversation("conversation")},
		{Path: Prefix + "docs/{team}/{canvas}", Tool: Name + "-read-canvas",
			Arguments: func(wildcard func(string) string, _ url.Values) map[string]any {
				return map[string]any{"canvas_id": wildcard("canvas")}
			}},
		{Path: Prefix + "lists/{team}/{list}", Tool: Name + "-list-items",
			Arguments: func(wildcard func(string) string, _ url.Values) map[string]any {
				return map[string]any{"list_id": wildcard("list")}
			}},
	}
}

// conversation reads a conversation's messages from its ID in the address,
// where it is one (an address bar's place may be the to-dos instead).
func conversation(wildcard string) func(func(string) string, url.Values) map[string]any {
	return func(value func(string) string, _ url.Values) map[string]any {
		if !conversationID.MatchString(value(wildcard)) {
			return nil
		}
		return map[string]any{"channel": value(wildcard)}
	}
}
