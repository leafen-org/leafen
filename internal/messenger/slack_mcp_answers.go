package messenger

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// The shapes the tools answer in, and what they say of a call that couldn't
// be done.

// mcpAnswer is a page of what a tool read or found: its words under what
// they are, and how the next page is read, or that there is none (end).
func mcpAnswer(what, words, next, end string) string {
	return mcpSaid(map[string]any{what: words, "pagination_info": cmpOr(mcpMore(next), end)})
}

// mcpResult is what a tool did, or read whole.
func mcpResult(said string) string { return mcpSaid(map[string]any{"result": said}) }

// mcpFound is a page of what a search for some words found, "" for nothing.
func mcpFound(words []string, lines, next string) string {
	return mcpAnswer("results", "# Search Results for: "+strings.Join(words, " ")+"\n\n"+cmpOr(lines, "No results found.\n"), next, "End of results: no more pages.")
}

// mcpFrom is where the next page starts, "" after the last.
func mcpFrom(next, total int) string {
	if next >= total {
		return ""
	}
	return strconv.Itoa(next)
}

// mcpNoCriteria refuses a search for nothing.
var mcpNoCriteria = &mcpRefusal{"execution_failed: parameter_validation_failed: no search criteria: keywords and natural_language_query are both empty. Give one of them; the same call again changes nothing."}

// mcpSaid is a tool's answer in JSON, its words as they are: an agent reads
// the text itself, where an escaped > or & is only noise.
func mcpSaid(answer any) string {
	said := strings.Builder{}
	encoder := json.NewEncoder(&said)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(answer)
	return strings.TrimSuffix(said.String(), "\n")
}

// mcpMore says how the next page is read, "" where there is none.
func mcpMore(cursor string) string {
	if cursor == "" {
		return ""
	}
	return "There is more: call again with the cursor: `" + cursor + "`"
}

// mcpQuoted is what someone wrote, each line of it marked as theirs.
func mcpQuoted(text string) string { return "> " + strings.ReplaceAll(text, "\n", "\n> ") }

// mcpRefusal is a call refused before it reaches a method.
type mcpRefusal struct{ code string }

func (refusal *mcpRefusal) Error() string { return refusal.code }

// slackMCPRefusal is a tool's answer that it couldn't do what was asked: a
// method's refusal by its name, with what an agent does about it.
func slackMCPRefusal(err error) *mcp.CallToolResult {
	said := err.Error()
	if refused := (*slackapi.Error)(nil); errors.As(err, &refused) {
		said = "execution_failed: " + refused.Code
		advice := mcpAdvice[refused.Code]
		if refused.Needed != "" {
			advice = "The connection wasn't granted what this needs: " + refused.Needed + ". Whoever looks after the app adds the scope, and the person connects it again."
		}
		if advice != "" {
			said += "\n\n" + advice
		}
	}
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: said}}}
}

// mcpAdvice is, by a method's refusal, what it means and what to do next.
var mcpAdvice = map[string]string{
	"channel_not_found":        "No conversation of this ID is there for the person: it was deleted, or they aren't in it. Look its ID up with slack_search_channels rather than trying the same one again.",
	"not_in_channel":           "The person isn't in this channel. They join it first; the same call works then.",
	"is_archived":              "The channel is archived: it can be read, and nothing more is written in it.",
	"message_not_found":        "No message of this timestamp is in the conversation. Take message_ts as slack_read_channel or a search gave it, all of it.",
	"thread_not_found":         "No thread of this timestamp is in the conversation. Give the thread's first message's, as slack_read_channel or a search gave it.",
	"user_not_found":           "Nobody of this ID is in the workspace. Look them up with slack_search_users.",
	"invalid_name":             "There is no emoji of this name. Give its name without colons, as thumbsup; slack_search_emojis finds the workspace's own.",
	"canvas_not_found":         "No canvas of this ID is there for the person: it was deleted, or isn't shared with them.",
	"file_not_found":           "No file of this ID is there for the person: it was deleted, or isn't shared with them.",
	"target_section_not_found": "The canvas has no section of this ID now. Read it with slack_read_canvas and take the ID from there.",
	"comment_not_found":        "The record has no comment of yours of this comment_ts. Read them with slack_read_list_comments.",
	"invalid_todo_id":          "None of the person's to-dos has this ID. Take it as slack_list_todos gave it.",
	"list_not_found":           "No list of this ID is there for the person: it was deleted, or isn't shared with them.",
	"time_in_past":             "post_at has passed. Give a time at least 2 minutes ahead, in Unix seconds.",
	"time_too_far":             "post_at is too far ahead. Give a time within 120 days, in Unix seconds.",
	"msg_too_long":             "The message is too long. Send it in several.",
	"restricted_action":        "The workspace's rules don't let the person do this here; trying again changes nothing.",
	"name_taken":               "A channel has this name already. Give another.",
	"invalid_cursor":           "The cursor isn't one the last answer gave. Begin again without it.",
	"ratelimited":              "Too many calls in a short time. Wait a minute before the next.",
	"service_unavailable":      "The messenger can't answer now. Wait a little, then try once more.",
}

// cmpOr is the first of some words that says something, "" when none does.
func cmpOr(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
