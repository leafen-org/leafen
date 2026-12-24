package messenger

// The tools of the MCP server that write, under Slack's names and with its
// arguments: messages, reactions and pins, conversations, canvases, files,
// and lists and their records.

// slackSendTool is the tool that sends a message, whose person's own ID is
// said beside it (offeredByScope).
const slackSendTool = "slack_send_message"

// mcpMany is an argument of several things.
func mcpMany(about string, item map[string]any) map[string]any {
	return map[string]any{"type": "array", "items": item, "description": about}
}

func mcpThing(properties map[string]any, needs ...string) map[string]any {
	return map[string]any{"type": "object", "properties": properties, "required": needs}
}

func slackMCPWrites() []slackMCPTool {
	message := mcpText("The message, in standard Markdown.")
	files := mcpMany("Files to go with it, up to 10: uploads from slack_get_file_upload_url, or files the person can open.", mcpText("A file's ID (F…)."))
	return []slackMCPTool{
		{name: slackSendTool, title: "Send message", needs: []string{"channel_id", "message"}, run: mcpSend, scopes: []string{"chat:write"},
			about: "Sends a message, in standard Markdown, to a conversation or a thread; a person's user ID sends it to them directly.",
			input: map[string]any{"channel_id": mcpChannel, "message": message, "thread_ts": mcpText("The thread's timestamp, to reply in it."),
				"reply_broadcast": mcpFlag("Also send a thread's reply to the conversation."), "unfurl_app_links": mcpFlag("Let apps preview its links."),
				"draft_id": mcpText("A draft this message sends, deleted once it is sent.")}},
		{name: "slack_schedule_message", title: "Schedule message", needs: []string{"channel_id", "message", "post_at"}, run: mcpSchedule, scopes: []string{"chat:write"},
			about: "Schedules a message, in standard Markdown, for a time to come (2 minutes to 120 days ahead).",
			input: map[string]any{"channel_id": mcpChannel, "message": message, "post_at": mcpNumber("When to send it, in Unix seconds."),
				"thread_ts": mcpText("The thread's timestamp, to reply in it."), "reply_broadcast": mcpFlag("Also send a thread's reply to the conversation."),
				"file_ids": files}},
		{name: "slack_send_message_draft", title: "Create a draft message", needs: []string{"channel_id", "message"}, run: mcpDraft, scopes: []string{"chat:write"},
			about: "Saves a message, in standard Markdown, as the person's draft in a conversation, for them to send; what they left there already stays, before it.",
			input: map[string]any{"channel_id": mcpChannel, "message": message, "thread_ts": mcpText("The thread's timestamp, for a reply."), "file_ids": files}},
		{name: "slack_add_reaction", title: "Add a reaction to a message", again: true, needs: []string{"channel_id", "message_ts", "emoji"}, run: mcpReact, scopes: []string{"reactions:write"},
			about: "Adds an emoji reaction to a message; one the person added already stays as it is.", input: map[string]any{"channel_id": mcpChannel, "emoji": mcpText("The emoji's name, without colons."), "message_ts": mcpTS}},
		{name: "slack_pin_message", title: "Pin a message", again: true, needs: []string{"channel_id", "message_ts"}, run: mcpPin(true), scopes: []string{"pins:write"},
			about: "Pins a message to its conversation, for everyone in it; slack_list_pins says what is pinned.", input: map[string]any{"channel_id": mcpChannel, "message_ts": mcpTS}},
		{name: "slack_unpin_message", title: "Unpin a message", again: true, overwrites: true, needs: []string{"channel_id", "message_ts"}, run: mcpPin(false), scopes: []string{"pins:write"},
			about: "Takes a pinned message down from its conversation's pins, for everyone in it; the message stays.", input: map[string]any{"channel_id": mcpChannel, "message_ts": mcpTS}},
		{name: "slack_create_conversation", title: "Create conversation", run: mcpCreateConversation, scopes: []string{"channels:write", "groups:write", "im:write", "mpim:write"},
			about: "Makes a channel (with channel_name) and adds the people named, or opens a direct or group message with them.",
			input: map[string]any{"channel_name": mcpText("The channel's name: lowercase, hyphens, at most 80 characters; leave it out for a direct message."),
				"is_private": mcpFlag("Make the channel private."), "user_ids": mcpMany("The people's user IDs: one for a direct message, 2 to 8 for a group message.", mcpText("A user ID."))}},
		{name: "slack_create_canvas", title: "Create a canvas", needs: []string{"title", "content"}, run: mcpCreateCanvas, scopes: []string{"canvases:read+canvases:write"},
			about: "Makes a canvas of the person's from Markdown.", input: map[string]any{"title": mcpText("The canvas's title."), "content": mcpText("Its content, in canvas Markdown (without the title).")}},
		{name: "slack_update_canvas", title: "Update a canvas", overwrites: true, needs: []string{"canvas_id"}, run: mcpUpdateCanvas, scopes: []string{"canvases:read+canvases:write"},
			about: "Changes a canvas by its sections, every change of a call together or none: Markdown put after one (append), before one (prepend) or in its place (replace), or one deleted. Take the sections' IDs from slack_read_canvas or the last answer. Code is written as words: whom it names and its links stay where the same code is written over it, and nowhere else.",
			input: map[string]any{"canvas_id": mcpText("The canvas's ID (F…)."), "sections": mcpMany("The changes, up to 100, in their order.", mcpThing(map[string]any{
				"edit_type": mcpOneOf("What is done.", "append", "prepend", "replace", "delete"), "section_id": mcpText("The section; left out, the canvas's end (append), its start (prepend) or all of it (replace)."),
				"content": mcpText("The Markdown to put in; none to delete.")}, "edit_type")),
				"action":  mcpOneOf("One change alone, without sections: append (the default), prepend or replace.", "append", "prepend", "replace"),
				"content": mcpText("That change's Markdown."), "section_id": mcpText("That change's section.")}},
		{name: "slack_get_file_upload_url", title: "Get file upload URL", needs: []string{"filename", "content_length"}, run: mcpUploadURL, scopes: []string{"files:write"},
			about: "Gives an address to send a file's bytes to, and the file's ID; the file shows once slack_complete_file_upload finishes it.",
			input: map[string]any{"filename": mcpText("The file's name."), "content_length": mcpNumber("Its size in bytes."), "alt_txt": mcpText("What a picture shows, in words.")}},
		{name: "slack_complete_file_upload", title: "Complete file upload", needs: []string{"file_id"}, run: mcpCompleteUpload, scopes: []string{"files:write"},
			about: "Finishes an upload, and shares the file in a conversation with a message when one is named.",
			input: map[string]any{"file_id": mcpText("The file's ID from slack_get_file_upload_url."), "title": mcpText("The file's title."),
				"channel_id": mcpChannel, "initial_comment": mcpText("A message to share it with."), "thread_ts": mcpText("A thread to share it in.")}},
	}
}

func slackMCPListTools() []slackMCPTool {
	list, record, lists := mcpText("The list's ID (F…)."), mcpText("The record's ID (Rec…), as slack_read_list gives it."), []string{"lists:write"}
	kinds := "text, rich_text, number, rating, select, multi_select, date, user, checkbox, email, phone, channel, attachment, link or message"
	options := map[string]any{"description": "A select's choices: words, or each as an object with a label and, if you like, a value and a color (blue, green, yellow, red, purple, orange, cyan, pink, indigo, brown, gray)."}
	columns := func(about string, more map[string]any, needs ...string) map[string]any {
		column := map[string]any{"name": mcpText("The column's name."), "type": mcpText(kinds + "."), "options": options}
		for name, said := range more {
			column[name] = said
		}
		return mcpMany(about, mcpThing(column, needs...))
	}
	key := map[string]any{"key": mcpText("The column's key, as slack_read_list with schema_only gives it.")}
	values := func(about string) map[string]any {
		return map[string]any{"type": "object", "description": about + " Each value by its column's name or key: words in Markdown, a number, true or false, a day (2026-09-10), a choice by its label, a user's or channel's ID, or an array of them; null empties a cell."}
	}
	return []slackMCPTool{
		{name: "slack_read_list", title: "Read a list", reads: true, run: mcpReadList, scopes: []string{"lists:read"},
			about: "Reads a list by its ID or its title: its columns, and its records as a table or CSV, each by its record ID.",
			input: map[string]any{"list_id": list, "list_title": mcpText("The list's title, where its ID isn't known."), "format": mcpOneOf("markdown (the default) or csv.", "markdown", "csv"),
				"schema_only": mcpFlag("Only the columns: their names, types, keys and choices."), "cursor": mcpCursor, "limit": mcpNumber("The most records on a page (100 when not said).")}},
		{name: "slack_create_list", title: "Create a list", needs: []string{"name"}, run: mcpCreateList, scopes: lists,
			about: "Makes a list, for things that share the same fields, with its columns in their order; the first text column names its records.",
			input: map[string]any{"name": mcpText("The list's name."), "description": mcpText("What it is for."), "columns": columns("Its columns; a name alone when not said.", nil, "name", "type"),
				"todo_mode": mcpFlag("Track tasks: the list gets Completed, Assignee and Due Date columns of its own.")}},
		{name: "slack_update_list", title: "Update a list", overwrites: true, needs: []string{"list_id"}, run: mcpUpdateList, scopes: lists,
			about: "Changes a list itself: its name, its description, whether it tracks tasks, and its columns, each change to one said to be done or why not. A deleted column's values go with it.",
			input: map[string]any{"list_id": list, "name": mcpText("Its new name."), "description": mcpText("Its new description."), "todo_mode": mcpFlag("Track tasks, or stop."),
				"columns_to_add": columns("Columns to add.", nil, "name", "type"), "columns_to_update": columns("Columns to rename or give other choices (all of them, with the values they have).", key, "key"),
				"columns_to_delete": mcpMany("Columns to delete.", mcpThing(key, "key"))}},
		{name: "slack_add_list_record", title: "Add a list record", needs: []string{"list_id", "columns"}, run: mcpAddRecord, scopes: lists,
			about: "Adds a record to a list, or a subtask to a record. slack_read_list with schema_only says its columns.",
			input: map[string]any{"list_id": list, "columns": values("What it holds."), "parent_record_id": mcpText("The record it is a subtask of.")}},
		{name: "slack_update_list_record", title: "Update a list record", overwrites: true, again: true, needs: []string{"list_id", "record_id", "updated_columns"}, run: mcpUpdateRecord, scopes: lists,
			about: "Changes what a record holds: only the columns given.", input: map[string]any{"list_id": list, "record_id": record, "updated_columns": values("What changes.")}},
		{name: "slack_read_list_comments", title: "Read list comments", reads: true, needs: []string{"list_id", "record_id"}, run: mcpReadComments, scopes: []string{"lists:read"},
			about: "Reads what was said of a record, the oldest first; of a long talk its latest, and with the cursor what was before.",
			input: map[string]any{"list_id": list, "record_id": record, "cursor": mcpCursor}},
		{name: "slack_add_list_comment", title: "Add list comment", needs: []string{"list_id", "record_id", "comment_text"}, run: mcpAddComment, scopes: lists,
			about: "Comments on a record as the person; what the record holds stays.", input: map[string]any{"list_id": list, "record_id": record, "comment_text": mcpText("The comment, in Markdown, up to 4000 characters.")}},
		{name: "slack_update_list_comment", title: "Update list comment", overwrites: true, again: true, needs: []string{"list_id", "record_id", "comment_ts", "comment_text"}, run: mcpUpdateComment, scopes: lists,
			about: "Changes the words of a comment of the person's.", input: map[string]any{"list_id": list, "record_id": record,
				"comment_ts": mcpText("The comment's comment_ts, as slack_read_list_comments gives it."), "comment_text": mcpText("What it says now.")}},
	}
}
