package messenger

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What Slack's MCP tools that read answer, in the Markdown they answer in.

// zone is the person's time zone, read once a call.
func (c *mcpCaller) zone(ctx context.Context) *time.Location {
	if c.tz == nil {
		c.tz = time.UTC
		if me, err := c.self(ctx); err == nil {
			if info, err := c.call(ctx, "users.info", map[string]any{"user": me}); err == nil {
				user, _ := info["user"].(map[string]any)
				if zone, err := time.LoadLocation(mcpArg(user, "tz")); err == nil {
					c.tz = zone
				}
			}
		}
	}
	return c.tz
}

// when is a message's time in the person's zone.
func (c *mcpCaller) when(ctx context.Context, ts string) string {
	seconds, err := strconv.ParseFloat(ts, 64)
	if err != nil {
		return ts
	}
	return time.Unix(int64(seconds), 0).In(c.zone(ctx)).Format("2006-01-02 15:04:05 MST")
}

// day is a Unix time as the day search modifiers take.
func (c *mcpCaller) day(ctx context.Context, unix string) string {
	seconds, err := strconv.ParseFloat(unix, 64)
	if err != nil {
		return unix
	}
	return time.Unix(int64(seconds), 0).In(c.zone(ctx)).Format("2006-01-02")
}

// conversation is the conversation a channel_id names: a person's ID names
// the direct message with them.
func (c *mcpCaller) conversation(ctx context.Context, id string) (string, error) {
	if !strings.HasPrefix(id, "U") && !strings.HasPrefix(id, "W") {
		return id, nil
	}
	opened, err := c.call(ctx, conversationsOpenMethod, map[string]any{"users": id})
	if err != nil {
		return "", err
	}
	channel, _ := opened["channel"].(map[string]any)
	return mcpArg(channel, "id"), nil
}

// messageLines are messages as the tools show them.
func (c *mcpCaller) messageLines(ctx context.Context, messages []any, format string) []string {
	names := map[string]string{}
	lines := []string{}
	for _, one := range messages {
		message, _ := one.(map[string]any)
		ts, user := mcpArg(message, "ts"), mcpArg(message, "user")
		if format == "ids_only" {
			lines = append(lines, "- "+ts)
			continue
		}
		name, known := names[user]
		if !known && user != "" {
			name = user
			if info, err := c.call(ctx, "users.info", map[string]any{"user": user}); err == nil {
				person, _ := info["user"].(map[string]any)
				name = cmpOr(mcpArg(person, "real_name"), mcpArg(person, "name"), user)
			}
			names[user] = name
		}
		if user == "" {
			name = cmpOr(mcpArg(message, "username"), mcpArg(message, "bot_id"))
		}
		lines = append(lines, "", "=== Message from "+name+" ("+user+") at "+c.when(ctx, ts)+" ===", "Message TS: "+ts)
		if count := mcpArg(message, "reply_count"); count != "" && format != "concise" {
			lines = append(lines, "Thread: "+count+" replies (thread_ts: "+ts+")")
		}
		lines = append(lines, mcpArg(message, "text"))
		if files, _ := message["files"].([]any); len(files) > 0 && format != "concise" {
			for _, one := range files {
				file, _ := one.(map[string]any)
				lines = append(lines, "File: "+mcpArg(file, "name")+" ("+mcpArg(file, "id")+")")
			}
		}
		if reactions, _ := message["reactions"].([]any); len(reactions) > 0 && format != "concise" {
			said := []string{}
			for _, one := range reactions {
				reaction, _ := one.(map[string]any)
				said = append(said, ":"+mcpArg(reaction, "name")+": "+mcpArg(reaction, "count"))
			}
			lines = append(lines, "Reactions: "+strings.Join(said, ", "))
		}
	}
	return lines
}

func cmpOr(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// nextCursor is a method's own next page, said as the tools say it.
func nextCursor(lines []string, answer map[string]any) []string {
	meta, _ := answer["response_metadata"].(map[string]any)
	if next := mcpArg(meta, "next_cursor"); next != "" {
		lines = append(lines, "", "Next cursor: "+next)
	}
	return lines
}

func mcpReadChannel(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	_, limit := mcpPage(args, 100, 50)
	answer, err := c.call(ctx, "conversations.history", map[string]any{"channel": channel, "limit": strconv.Itoa(limit), "cursor": mcpArg(args, "cursor"),
		"oldest": mcpArg(args, "oldest"), "latest": mcpArg(args, "latest")})
	if err != nil {
		return "", err
	}
	messages, _ := answer["messages"].([]any)
	if len(messages) == 0 {
		return "No messages found.", nil
	}
	lines := append([]string{"# Messages in " + channel}, c.messageLines(ctx, messages, mcpArg(args, "response_format"))...)
	return strings.Join(nextCursor(lines, answer), "\n"), nil
}

func mcpReadThread(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	_, limit := mcpPage(args, 200, 100)
	answer, err := c.call(ctx, "conversations.replies", map[string]any{"channel": channel, "ts": mcpArg(args, "message_ts"), "limit": strconv.Itoa(limit),
		"cursor": mcpArg(args, "cursor"), "oldest": mcpArg(args, "oldest"), "latest": mcpArg(args, "latest")})
	if err != nil {
		return "", err
	}
	messages, _ := answer["messages"].([]any)
	lines := append([]string{"# Thread in " + channel + " (thread_ts: " + mcpArg(args, "message_ts") + ")"}, c.messageLines(ctx, messages, mcpArg(args, "response_format"))...)
	return strings.Join(nextCursor(lines, answer), "\n"), nil
}

func mcpReadCanvas(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	answer, err := c.call(ctx, "canvases.getContent", map[string]any{"canvas_id": mcpArg(args, "canvas_id")})
	if err != nil {
		return "", err
	}
	content, _ := answer["document_content"].(map[string]any)
	lines := []string{"# " + mcpArg(answer, "title"), "", mcpArg(content, "markdown")}
	// Each heading's section, for slack_update_canvas.
	if found, err := c.call(ctx, "canvases.sections.lookup", map[string]any{"canvas_id": mcpArg(args, "canvas_id"),
		"criteria": map[string]any{"section_types": []string{"any_header"}}}); err == nil {
		if sections, _ := found["sections"].([]any); len(sections) > 0 {
			lines = append(lines, "", "## Section IDs")
			for _, one := range sections {
				section, _ := one.(map[string]any)
				lines = append(lines, "- "+mcpArg(section, "id"))
			}
		}
	}
	return strings.Join(lines, "\n"), nil
}

func mcpReadFile(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	answer, err := c.call(ctx, "files.info", map[string]any{"file": mcpArg(args, "file_id"), "content": true, "content_from": mcpArg(args, "cursor")})
	if err != nil {
		return "", err
	}
	file, _ := answer["file"].(map[string]any)
	lines := []string{"# " + cmpOr(mcpArg(file, "title"), mcpArg(file, "name")), "File ID: " + mcpArg(file, "id"), "Name: " + mcpArg(file, "name"),
		"Type: " + mcpArg(file, "filetype") + " (" + mcpArg(file, "mimetype") + ")", "Size: " + mcpArg(file, "size") + " bytes", "Created: " + c.when(ctx, mcpArg(file, "created")),
		"Link: " + mcpArg(file, "permalink")}
	text, worded := file["content"].(string)
	switch next := mcpArg(file, "content_next"); {
	case mcpArg(file, "mode") == "quip":
		lines = append(lines, "", "This is a canvas: read it with slack_read_canvas.")
	case mcpArg(file, "mode") == "list":
		lines = append(lines, "", "This is a list: read it with slack_read_list.")
	case !worded:
		lines = append(lines, "", "Its content isn't plain text, so it can't be read here.")
	case text == "":
		lines = append(lines, "", "It is empty.")
	case next != "":
		lines = append(lines, "", "## Content (cut here: "+mcpArg(file, "size")+" bytes in all)", text, "", "Next cursor: "+next)
	default:
		lines = append(lines, "", "## Content", text)
	}
	return strings.Join(lines, "\n"), nil
}

func mcpReadProfile(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	user := mcpArg(args, "user_id")
	if user == "" {
		var err error
		if user, err = c.self(ctx); err != nil {
			return "", err
		}
	}
	answer, err := c.call(ctx, "users.info", map[string]any{"user": user, "include_locale": mcpBool(args, "include_locale", false)})
	if err != nil {
		return "", err
	}
	person, _ := answer["user"].(map[string]any)
	profile, _ := person["profile"].(map[string]any)
	lines := []string{"# " + cmpOr(mcpArg(person, "real_name"), mcpArg(person, "name")), "User ID: " + mcpArg(person, "id"), "Display name: " + mcpArg(profile, "display_name"),
		"Title: " + mcpArg(profile, "title"), "Email: " + mcpArg(profile, "email"), "Phone: " + mcpArg(profile, "phone"),
		"Status: " + strings.TrimSpace(mcpArg(profile, "status_emoji")+" "+mcpArg(profile, "status_text")), "Time zone: " + mcpArg(person, "tz_label") + " (" + mcpArg(person, "tz") + ")"}
	for flag, word := range map[string]string{"is_admin": "Admin", "is_owner": "Owner", "is_restricted": "Guest", "is_bot": "Bot", "deleted": "Deactivated"} {
		if person[flag] == true {
			lines = append(lines, "Role: "+word)
		}
	}
	if locale := mcpArg(person, "locale"); locale != "" {
		lines = append(lines, "Locale: "+locale)
	}
	return strings.Join(lines, "\n"), nil
}

// peopleList is a list of people as the tools show it.
func peopleLines(people []map[string]any, format string) []string {
	lines := []string{}
	for _, person := range people {
		if format == "ids_only" {
			lines = append(lines, "- "+mcpArg(person, "id"))
			continue
		}
		profile, _ := person["profile"].(map[string]any)
		line := "- " + cmpOr(mcpArg(person, "real_name"), mcpArg(person, "name")) + " (" + mcpArg(person, "id") + ")"
		if title := mcpArg(profile, "title"); title != "" && format != "concise" {
			line += " — " + title
		}
		lines = append(lines, line)
	}
	return lines
}

// everyone are the workspace's people, a page of users.list at a time.
func (c *mcpCaller) everyone(ctx context.Context) ([]map[string]any, error) {
	people, cursor := []map[string]any{}, ""
	for range 50 {
		answer, err := c.call(ctx, "users.list", map[string]any{"limit": "1000", "cursor": cursor})
		if err != nil {
			return nil, err
		}
		members, _ := answer["members"].([]any)
		for _, one := range members {
			if person, ok := one.(map[string]any); ok {
				people = append(people, person)
			}
		}
		meta, _ := answer["response_metadata"].(map[string]any)
		if cursor = mcpArg(meta, "next_cursor"); cursor == "" {
			break
		}
	}
	return people, nil
}

func mcpSearchUsers(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	people, err := c.everyone(ctx)
	if err != nil {
		return "", err
	}
	query := strings.ToLower(mcpArg(args, "query"))
	found := []map[string]any{}
	for _, person := range people {
		profile, _ := person["profile"].(map[string]any)
		words := strings.ToLower(strings.Join([]string{mcpArg(person, "name"), mcpArg(person, "real_name"), mcpArg(profile, "display_name"),
			mcpArg(profile, "title"), mcpArg(profile, "email")}, " "))
		if person["deleted"] != true && strings.Contains(words, query) {
			found = append(found, person)
		}
	}
	if len(found) == 0 {
		return "No results found.", nil
	}
	from, limit := mcpPage(args, 100, 20)
	page := found[min(from, len(found)):min(from+limit, len(found))]
	return strings.Join(mcpNext(append([]string{"# Users matching \"" + mcpArg(args, "query") + "\""}, peopleLines(page, mcpArg(args, "response_format"))...), from, limit, len(found)), "\n"), nil
}

func mcpChannelMembers(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	channel, err := c.conversation(ctx, mcpArg(args, "channel_id"))
	if err != nil {
		return "", err
	}
	_, limit := mcpPage(args, 1000, 100)
	answer, err := c.call(ctx, conversationsMembersMethod, map[string]any{"channel": channel, "limit": strconv.Itoa(limit), "cursor": mcpArg(args, "cursor")})
	if err != nil {
		return "", err
	}
	ids, _ := answer["members"].([]any)
	people, err := c.everyone(ctx)
	if err != nil {
		return "", err
	}
	shown := []map[string]any{}
	for _, person := range people {
		if !slices.Contains(ids, any(mcpArg(person, "id"))) {
			continue
		}
		if (person["is_bot"] == true && !mcpBool(args, "include_bots", false)) || (person["deleted"] == true && !mcpBool(args, "include_deleted", false)) {
			continue
		}
		shown = append(shown, person)
	}
	lines := append([]string{"# Members of " + channel}, peopleLines(shown, mcpArg(args, "response_format"))...)
	return strings.Join(nextCursor(lines, answer), "\n"), nil
}
