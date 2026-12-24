package messenger

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// What the MCP server's tools that write do: messages sent, set for later
// and left as drafts, conversations opened, and the workspace's emoji found.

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
	return mcpSaid(sent), nil
}

func mcpSchedule(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	schedule := map[string]any{"channel": channel, "text": mrkdwn(mcpArg(args, "message")), "post_at": mcpArg(args, "post_at"),
		"thread_ts": mcpArg(args, "thread_ts"), "reply_broadcast": mcpBool(args, "reply_broadcast", false)}
	if files := mcpFiles(args); files != "" {
		schedule["files"] = files
	}
	answer, err := c.call(ctx, "chat.scheduleMessage", schedule)
	if err != nil {
		return "", err
	}
	name, _ := c.place(ctx, channel)
	at := mcpArg(answer, "post_at")
	return mcpResult("Message scheduled successfully!\n\nScheduled Message ID: " + mcpArg(answer, "scheduled_message_id") + "\nChannel: " + strings.TrimSpace(name+" ("+channel+")") +
		"\nPost Time: " + c.when(ctx, at) + " (" + at + ")"), nil
}

func mcpDraft(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	destinations, _ := json.Marshal([]map[string]any{{"channel_id": channel, "thread_ts": mcpArg(args, "thread_ts")}})
	// Beside what the person left there, never in its place.
	keep := map[string]any{"destinations": string(destinations), "text": mrkdwn(mcpArg(args, "message")), "join": true}
	if files := mcpFiles(args); files != "" {
		keep["files"] = files
	}
	made, err := c.call(ctx, "drafts.create", keep)
	if err != nil {
		return "", err
	}
	draft, _ := made["draft"].(map[string]any)
	team, _ := c.call(ctx, "auth.test", nil)
	name, direct := c.place(ctx, channel)
	said := map[string]any{"channel_link": strings.TrimSuffix(mcpArg(team, "url"), "/") + "/archives/" + channel, "draft_id": mcpArg(draft, "id"),
		"channel_info": map[string]any{"channel_id": channel, "name": name, "is_dm": direct},
		"result":       "The draft is saved and nothing is sent: it waits in the conversation's message box and under Drafts & sent, for the person to read over, change and send."}
	// A file that isn't there, or that they may not read, waits with nothing.
	if missing := filesMissing(mcpIDs(args, "file_ids"), draft); len(missing) > 0 {
		said["files_not_added"] = missing
	}
	return mcpSaid(said), nil
}

// mcpFiles are the files a message goes with (file_ids), as the methods take
// them; "" for none.
func mcpFiles(args map[string]any) string {
	files := []map[string]any{}
	for _, id := range mcpIDs(args, "file_ids") {
		files = append(files, map[string]any{"id": id})
	}
	if len(files) == 0 {
		return ""
	}
	raw, _ := json.Marshal(files)
	return string(raw)
}

// filesMissing are the files asked for that a draft doesn't have.
func filesMissing(asked []string, draft map[string]any) []string {
	has := map[string]bool{}
	for _, one := range objects(draft["files"]) {
		has[mcpArg(one, "id")] = true
	}
	return slices.DeleteFunc(slices.Clone(asked), func(id string) bool { return has[id] })
}

func mcpUsers(args map[string]any) []string { return mcpIDs(args, "user_ids") }

// mcpIDs are an argument of several IDs, a list or one written with commas.
func mcpIDs(args map[string]any, name string) []string {
	ids := []string{}
	switch given := args[name].(type) {
	case []any:
		for _, one := range given {
			ids = append(ids, mcpArg(map[string]any{"id": one}, "id"))
		}
	case string:
		if given != "" {
			ids = strings.Split(given, ",")
		}
	}
	return ids
}

// openedSaid is a conversation made or opened, as its tool says it.
func openedSaid(done, id string, about ...string) string {
	said := done + " successfully.\n\nChannel ID: " + id + "\n" + strings.Join(about, "\n") + "\nYou can now use `slack_send_message` with this channel_id."
	return mcpSaid(map[string]any{"result": said, "channel_id": id})
}

func mcpCreateConversation(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	users := mcpUsers(args)
	if name := mcpArg(args, "channel_name"); name != "" {
		private, kind := mcpBool(args, "is_private", false), "Public Channel"
		if private {
			kind = "Private Channel"
		}
		made, err := c.call(ctx, conversationsCreateMethod, map[string]any{"name": name, "is_private": private})
		if err != nil {
			return "", err
		}
		channel, _ := made["channel"].(map[string]any)
		id := mcpArg(channel, "id")
		// The maker is in it already.
		self, _ := c.self(ctx)
		users = slices.DeleteFunc(users, func(one string) bool { return one == self })
		in, left := 1+len(users), []string{}
		if len(users) > 0 {
			// The channel is there whatever becomes of its people: both are said.
			added, err := c.call(ctx, conversationsInviteMethod, map[string]any{"channel": id, "users": strings.Join(users, ","), "force": true})
			errs, _ := added["errors"].([]any)
			for _, one := range errs {
				why, _ := one.(map[string]any)
				left = append(left, mcpArg(why, "user")+" ("+mcpArg(why, "error")+")")
			}
			if in -= len(left); err != nil {
				in, left = 1, []string{strings.Join(users, ", ") + " (" + cmpOr(refusedAs(err), err.Error()) + ")"}
			}
		}
		about := []string{"Type: " + kind, "Name: " + mcpArg(channel, "name"), fmt.Sprintf("Members invited: %d", in)}
		if len(left) > 0 {
			about = append(about, "Could not add: "+strings.Join(left, ", "))
		}
		return openedSaid("Channel created", id, about...), nil
	}
	if len(users) == 0 {
		return "", &slackapi.Error{Code: "invalid_arguments"}
	}
	// Opening one asks what the kind of conversation it is does.
	scope, kind := "im:write", "Direct Message"
	if len(users) > 1 {
		scope, kind = "mpim:write", "Group DM"
	}
	if !c.scopes[scope] {
		return "", &slackapi.Error{Code: "missing_scope", Needed: scope}
	}
	opened, err := c.call(ctx, conversationsOpenMethod, map[string]any{"users": strings.Join(users, ",")})
	if err != nil {
		return "", err
	}
	channel, _ := opened["channel"].(map[string]any)
	return openedSaid("Conversation opened", mcpArg(channel, "id"), "Type: "+kind), nil
}

func mcpSearchEmoji(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	answer, err := c.call(ctx, "emoji.list", nil)
	if err != nil {
		return "", err
	}
	emoji, _ := answer["emoji"].(map[string]any)
	query, found := strings.ToLower(strings.Trim(mcpArg(args, "query"), ":")), []string{}
	for name := range emoji {
		if !strings.Contains(name, query) {
			continue
		}
		said := ":" + name + ":"
		if of, alias := strings.CutPrefix(mcpArg(emoji, name), "alias:"); alias {
			said += " (alias for :" + of + ":)"
		}
		found = append(found, said)
	}
	if len(found) == 0 {
		return mcpSaid(map[string]any{"results": `No custom emojis found matching "` + query + `".`}), nil
	}
	slices.Sort(found)
	return mcpSaid(map[string]any{"results": fmt.Sprintf("Found %d custom emojis matching %q:\n%s", len(found), query, strings.Join(found, ", "))}), nil
}
