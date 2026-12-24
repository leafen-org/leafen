package messenger

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// The MCP server's tools of the person's to-dos: reading them, making one of
// words or of a message, and finishing, putting off or changing one.

var (
	mcpTodoStatus = mcpText("pending (the default), completed, snoozed or all.")
	mcpTodoWhen   = "Unix seconds, a day (2026-09-10), a day and time in the person's time zone (2026-09-10 17:00:00) or an RFC 3339 time with its offset."
)

func slackMCPTodoTools() []slackMCPTool {
	return []slackMCPTool{
		{name: "slack_list_todos", title: "List to-dos", reads: true, run: mcpListTodos, scopes: []string{"todos:read"},
			about: "Lists the person's own to-dos: those they wrote and the messages, files and list items they saved as one.",
			input: map[string]any{"status": mcpTodoStatus, "sort_by": mcpText("date_due (the default) or date_created."), "sort_direction": mcpText("asc (the default) or desc."),
				"limit": mcpNumber("The most to-dos on a page, 1 to 50 (20 when not said)."), "cursor": mcpCursor}},
		{name: "slack_create_todo", title: "Create a to-do", run: mcpCreateTodo, scopes: []string{"todos:write"},
			about: "Adds a to-do to the person's own: words (title), or a message (channel_id and message_ts), which is titled by its own. Nobody is told.",
			input: map[string]any{"title": mcpText("What there is to do, up to 500 characters."), "date_due": mcpText("When it is due: " + mcpTodoWhen),
				"channel_id": mcpText("A message's conversation, with message_ts."), "message_ts": mcpText("The message's timestamp, with channel_id.")}},
		{name: "slack_update_todo", title: "Update a to-do", overwrites: true, needs: []string{"todo_id"}, run: mcpUpdateTodo, scopes: []string{"todos:write"},
			about: "Changes one of the person's own to-dos: finishes it, puts it back or off, moves when it is due, or changes its words.",
			input: map[string]any{"todo_id": mcpText("The to-do's ID, as slack_list_todos gives it."), "status": mcpText("pending, completed or snoozed (with date_snoozed_until)."),
				"title": mcpText("New words, for one that isn't a message's."), "date_due": mcpText("When it is due, or 0 for no time: " + mcpTodoWhen),
				"date_snoozed_until": mcpText("When it comes back, with status snoozed: " + mcpTodoWhen)}},
	}
}

// unix is a time as a tool takes it, in Unix seconds: those, a day or a day
// and time in the person's zone, or one with its offset; "" for none given.
func (c *mcpCaller) unix(ctx context.Context, args map[string]any, name string) (string, error) {
	given := strings.TrimSpace(mcpArg(args, name))
	if given == "" {
		return "", nil
	}
	if _, err := strconv.ParseInt(given, 10, 64); err == nil {
		return given, nil
	}
	if at, err := time.Parse(time.RFC3339, given); err == nil {
		return strconv.FormatInt(at.Unix(), 10), nil
	}
	for _, shape := range []string{time.DateTime, "2006-01-02T15:04:05", "2006-01-02 15:04", time.DateOnly} {
		if at, err := time.ParseInLocation(shape, given, c.zone(ctx)); err == nil {
			return strconv.FormatInt(at.Unix(), 10), nil
		}
	}
	return "", &mcpRefusal{"execution_failed: invalid_arguments: " + name + ": " + given + " is no time. Give " + mcpTodoWhen}
}

// todoSaid is a to-do as the tools write it.
func (c *mcpCaller) todoSaid(ctx context.Context, todo map[string]any) string {
	at := func(name string) string { return c.when(ctx, mcpArg(todo, name)) }
	due, source := "none set", "manually created"
	if mcpArg(todo, "date_due") != "" {
		due = at("date_due")
	}
	switch mcpArg(todo, "source_type") {
	case "message":
		source = "saved message in channel " + mcpArg(todo, "channel_id") + " (message ts " + mcpArg(todo, "message_ts") + ")"
	case "file":
		source = "saved file " + mcpArg(todo, "file_id")
	case "list_record":
		source = "list item " + mcpArg(todo, "record_id") + " in list " + mcpArg(todo, "file_id")
	}
	said := "**" + strings.Join(strings.Fields(mcpArg(todo, "title")), " ") + "**\n   ID: " + mcpArg(todo, "id") + "\n   Status: " + mcpArg(todo, "status") + "\n   Due: " + due + "\n"
	if mcpArg(todo, "date_snoozed_until") != "" {
		said += "   Snoozed until: " + at("date_snoozed_until") + "\n"
	}
	if mcpArg(todo, "date_completed") != "" {
		said += "   Completed: " + at("date_completed") + "\n"
	}
	said += "   Source: " + source + "\n   Created: " + at("date_created") + "\n"
	if link := mcpArg(todo, "permalink"); link != "" {
		said += "   Link: " + link + "\n"
	}
	return said
}

func mcpListTodos(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	status, by, direction := cmpOr(mcpArg(args, "status"), "pending"), cmpOr(mcpArg(args, "sort_by"), "date_due"), cmpOr(mcpArg(args, "sort_direction"), "asc")
	for _, one := range []struct {
		given string
		words []string
	}{{status, []string{"pending", "completed", "snoozed", "all"}}, {by, []string{"date_due", "date_created"}}, {direction, []string{"asc", "desc"}}} {
		if !slices.Contains(one.words, one.given) {
			return "", &mcpRefusal{"execution_failed: invalid_arguments: " + one.given + ", " + strings.Join(one.words, ", ")}
		}
	}
	_, limit := mcpPage(args, 50, 20)
	answer, err := c.call(ctx, todosListMethod, map[string]any{"status": status, "sort_by": by, "sort_direction": direction, "limit": strconv.Itoa(limit), "cursor": mcpArg(args, "cursor")})
	if err != nil {
		return "", err
	}
	filters := "Filters applied: status=" + status + ", sort_by=" + by + ", sort_direction=" + direction + "."
	todos, _ := answer["todos"].([]any)
	if len(todos) == 0 {
		return mcpResult("## To-dos\n\nNo to-dos found.\n\n" + filters + " Widening or removing these filters may return to-dos.\n"), nil
	}
	lines, overdue, now := "", 0, c.web.now().Unix()
	for at, one := range todos {
		todo, _ := one.(map[string]any)
		mark := ""
		if due, _ := strconv.ParseInt(mcpArg(todo, "date_due"), 10, 64); due > 0 && due < now && mcpArg(todo, "status") == "pending" {
			mark, overdue = "[OVERDUE] ", overdue+1
		}
		lines += fmt.Sprintf("\n%d. %s%s", at+1, mark, c.todoSaid(ctx, todo))
	}
	many, late, order := "to-dos", "", map[string]string{"date_due": "due date", "date_created": "date created"}[by]+", "+map[string]string{"asc": "earliest", "desc": "latest"}[direction]+" first"
	if len(todos) == 1 {
		many = "to-do"
	}
	if overdue > 0 {
		late = fmt.Sprintf(" (%d overdue)", overdue)
	}
	if next := pageAfter(answer); next != "" {
		lines += "\n---\n\nMore to-dos are available. Pass `cursor=\"" + next + "\"` to fetch the next page.\n"
	}
	return mcpResult(fmt.Sprintf("## To-dos\n\n%d %s%s, sorted by %s.\n%s\n%s", len(todos), many, late, order, filters, lines)), nil
}

func mcpCreateTodo(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	due, err := c.unix(ctx, args, "date_due")
	if err != nil {
		return "", err
	}
	title := []rune(strings.TrimSpace(mcpArg(args, "title")))
	answer, err := c.call(ctx, todosCreateMethod, map[string]any{"title": string(title[:min(len(title), maxTodoTitle)]), "date_due": due, "channel_id": mcpArg(args, "channel_id"), "message_ts": mcpArg(args, "message_ts")})
	if err != nil {
		return "", err
	}
	todo, _ := answer["todo"].(map[string]any)
	return mcpResult("## To-do created\n\n" + c.todoSaid(ctx, todo) + "\n"), nil
}

func mcpUpdateTodo(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	change := map[string]any{"todo_id": mcpArg(args, "todo_id")}
	for _, name := range []string{"date_due", "date_snoozed_until"} {
		at, err := c.unix(ctx, args, name)
		if err != nil {
			return "", err
		} else if at != "" {
			change[name] = at
		}
	}
	status := mcpArg(args, "status")
	if status == "" && change["date_snoozed_until"] != nil {
		status = "snoozed"
	}
	if status != "" {
		change["status"] = status
	}
	if title := mcpArg(args, "title"); title != "" {
		change["title"] = title
	}
	if len(change) == 1 {
		return "", &mcpRefusal{"execution_failed: invalid_arguments: there is nothing to update. Give status, title, date_due or date_snoozed_until beside todo_id."}
	}
	answer, err := c.call(ctx, todosUpdateMethod, change)
	if refusedAs(err) == "todo_not_found" {
		return "", &slackapi.Error{Code: "invalid_todo_id"}
	} else if err != nil {
		return "", err
	}
	todo, _ := answer["todo"].(map[string]any)
	said := "## To-do updated\n\n" + c.todoSaid(ctx, todo) + "\n"
	if change["date_due"] == "0" {
		said += "Note: the due date was cleared. The to-do stays on the list, without one.\n"
	}
	return mcpResult(said), nil
}
