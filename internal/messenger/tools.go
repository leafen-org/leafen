package messenger

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"leafen.org/leafen/internal/agenttools"
)

// What the messenger offers a person's agent on their connection to the
// server (MCP): each tool a call of the messenger's own Web API, under that
// API's names for its arguments, so an agent that knows Slack's API knows
// these, and the messenger decides on its methods who may do what, for an agent
// as for its person. What an agent sends is its person's.

// apiTool is a tool as the method it calls: its arguments are the method's
// own, and always are what the call always says.
type apiTool struct {
	name, title, about string
	method             string
	input              map[string]any
	needs              []string
	always             map[string]any
	reads, top         bool
}

// ToolGroups are the messenger's tools, in the groups leafen_operations
// lists them by; the fifteen of the first list are a person's common work.
func ToolGroups() []agenttools.Group {
	return []agenttools.Group{
		{Name: Name, Tools: made(messageTools()),
			About: "Leafen Messenger (as Slack): find channels and people, read and search messages and threads, send, schedule, edit and react, notices, to-dos, reminders, status, files, " +
				"and the workspaces they may join, by an invitation too."},
		{Name: Name + "-channels", Tools: made(channelTools()),
			About: "Leafen Messenger's channels: make, rename, archive and join them, their topic and bookmarks, who is in them, user groups, and pins."},
		{Name: Name + "-documents", Tools: made(documentTools()),
			About: "Leafen Messenger's canvases, lists and workflows: read and write them, share them, comment on them, and start a workflow."},
		{Name: Name + "-admin", Tools: made(adminTools()),
			About: "Leafen Messenger for its administrators: members and guests, invitations, the workspace's rules, its audit log and importing a Slack workspace (its owners'), custom emoji, " +
				"every workflow, and apps: approving and making them."},
		{Name: Name + "-analytics", Tools: made(analyticsTools()),
			About: "Leafen Messenger's analytics and security advisor, for those who look after it: how a workspace or the whole organization uses it, day by day and by member, channel, huddle, workflow and agent."},
		{Name: Name + "-compliance", Tools: made(complianceTools()),
			About: "Leafen Messenger's every channel and what is kept, for its administrators: who may post, retention, frontline access, invitation requests, channels joined to Slack; " +
				"for its owners alone: legal holds, compliance exports, DLP, barriers."},
	}
}

// NoticesTool is the tool that reads a person's own notices.
const NoticesTool = Name + "-notices"

func made(tools []apiTool) []agenttools.Tool {
	list := make([]agenttools.Tool, 0, len(tools))
	for _, tool := range tools {
		shape := map[string]any{"type": "object", "properties": tool.input, "additionalProperties": false}
		if tool.input == nil {
			shape["properties"] = map[string]any{}
		}
		if len(tool.needs) > 0 {
			shape["required"] = tool.needs
		}
		input, _ := json.Marshal(shape)
		one := agenttools.Tool{Name: Name + "-" + tool.name, Title: tool.title, Description: tool.about, Input: input, Reads: tool.reads, Top: tool.top,
			Request: tool.request, Refused: refusedIn}
		// What its person is asked about is asked by the route, in the words of
		// what this very call does (AgentAsks).
		one.RouteAsks = asksAgents(tool.method)
		list = append(list, one)
	}
	return list
}

// refusedIn says whether a method's answer refuses the call: under 200, as
// every answer of the Web API's.
func refusedIn(answer any) bool {
	said, _ := answer.(map[string]any)
	return said["ok"] == false
}

func (tool apiTool) request(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
	args := map[string]any{}
	if len(arguments) > 0 {
		if err := json.Unmarshal(arguments, &args); err != nil {
			return nil, fmt.Errorf("the arguments don't fit the tool's input: %w", err)
		}
	}
	for name := range args {
		if _, ok := tool.input[name]; !ok {
			return nil, fmt.Errorf("no argument %q: give %v", name, slices.Sorted(maps.Keys(tool.input)))
		}
	}
	for _, name := range tool.needs {
		if args[name] == nil || args[name] == "" {
			return nil, fmt.Errorf("give %s", name)
		}
	}
	maps.Copy(args, tool.always)
	return methodRequest(ctx, tool.method, args)
}

func methodRequest(ctx context.Context, method string, args map[string]any) (*http.Request, error) {
	body, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, Prefix+"api/"+method, bytes.NewReader(body))
	if err == nil {
		request.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	return request, err
}

func text(about string) map[string]any { return map[string]any{"type": "string", "description": about} }
func count(about string) map[string]any {
	return map[string]any{"type": "integer", "description": about}
}
func yes(about string) map[string]any {
	return map[string]any{"type": "boolean", "description": about}
}
func listOf(about string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": about}
}
func things(about string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "object"}, "description": about}
}
func object(about string) map[string]any {
	return map[string]any{"type": "object", "description": about}
}

// Words several tools say the same way.
const (
	aChannel = "The conversation's ID: a channel (C…), a direct message (D…) or a group message (G…); messenger-list-channels and messenger-open-conversation give it."
	aTime    = "The message's ts, such as 1700000000.123456."
	aCursor  = "The next_cursor of the answer before, for its next page."
	inWords  = "Slack's format: *bold*, _italic_, ~struck~, `code`, <https://example.com|a link>, <@U…> for a person, <#C…> for a channel, <!channel> and <!here> for everyone there; lines are lines."
)

func messageTools() []apiTool {
	page := map[string]any{"limit": count("How many to answer, 1 to 200 (100 by default)."), "cursor": text(aCursor)}
	with := func(more map[string]any) map[string]any {
		all := maps.Clone(page)
		maps.Copy(all, more)
		return all
	}
	return []apiTool{
		{name: "list-channels", title: "List channels and conversations", method: "conversations.list", reads: true, top: true, always: map[string]any{"brief": true},
			about: "Lists the conversations the person may read, a page at a time: channels with their name, topic, purpose and whether they are in them (is_member), and with types also private channels, direct messages and group messages with the people in them. latest_ts is when each was last written in. There are more while response_metadata has a next_cursor: give it as cursor.",
			input: map[string]any{"types": text("Comma-separated: public_channel, private_channel, im, mpim. public_channel by default."), "exclude_archived": yes("Leave archived channels out."),
				"limit": count("How many to answer, 1 to 1000 (100 by default)."), "cursor": text(aCursor)}},
		{name: "find-people", title: "List the workspace's people", method: "users.list", reads: true, top: true, always: map[string]any{"brief": true},
			about: "Lists the workspace's people: ID (U…), names, title, email, status, and whether they have left, a page at a time. Give query for those whose name, title or email holds it. There are more while response_metadata has a next_cursor: give it as cursor.",
			input: map[string]any{"query": text("Part of a name, title or email."), "limit": count("How many to answer, 1 to 1000 (100 by default)."), "cursor": text(aCursor)}},
		{name: "read-channel", title: "Read a conversation's messages", method: "conversations.history", reads: true, top: true, always: map[string]any{"brief": true},
			about: "Reads a conversation's messages, the newest first, each with who wrote it, its time (ts), text, reactions, files and how many replies its thread has (messenger-read-thread reads those). oldest and latest bound the time.",
			input: with(map[string]any{"channel": text(aChannel), "oldest": text("Only messages after this ts (or Unix seconds)."), "latest": text("Only messages before this ts (or Unix seconds).")}), needs: []string{"channel"}},
		{name: "read-thread", title: "Read a thread", method: "conversations.replies", reads: true, top: true, always: map[string]any{"brief": true},
			about: "Reads a message and the replies in its thread, the oldest first.",
			input: with(map[string]any{"channel": text(aChannel), "ts": text("The ts of the thread's first message.")}), needs: []string{"channel", "ts"}},
		{name: "search", title: "Search messages", method: "search.messages", reads: true, top: true, always: map[string]any{"brief": true},
			about: "Searches the messages the person may read, the best first. Takes Slack's search words: from:@name, to:@name, in:#channel, with:@name, before:2026-01-31, after:, on:, has:link, has:file, has::eyes:, is:thread, \"exact words\", -word.",
			input: map[string]any{"query": text("What to look for."), "sort": text("score (the default) or timestamp for the newest first."), "count": count("How many, 1 to 100 (20 by default)."), "page": count("Which page, from 1.")}, needs: []string{"query"}},
		{name: "send-message", title: "Send a message", method: "chat.postMessage", top: true,
			about: "Sends a message as the person, in a channel they are in or a direct message; with thread_ts as a reply in a thread. To write to someone for the first time, get the conversation from messenger-open-conversation.",
			input: map[string]any{"channel": text(aChannel + " Or a channel's name with its #."), "text": text("The message. " + inWords), "thread_ts": text("The ts of the message to reply under."), "reply_broadcast": yes("Show the reply in the channel too.")}, needs: []string{"channel", "text"}},
		{name: "open-conversation", title: "Open a direct message", method: "conversations.open", top: true,
			about: "Opens the person's direct message with someone, or a group message with several, and answers its ID; there is one for the same people always.",
			input: map[string]any{"users": text("Comma-separated user IDs (U…), without the person themselves.")}, needs: []string{"users"}},
		{name: "notices", title: "Read the person's notices", method: "activity.feed", reads: true, top: true,
			about: "Reads what the person was told of in the messenger, the newest first: mentions, replies in their threads, direct messages, reactions, invitations, reminders, keywords, comments, and the newest post of each channel they hear every post of. unread_only true for what they haven't read.",
			input: map[string]any{"unread_only": yes("Only what they haven't read."), "types": text("Comma-separated kinds: at_user, at_channel, at_everyone, thread_v2, dm, app (what apps say directly), message_reaction, internal_channel_invite, reminder, keyword, channel_post, list_record_assigned, list_record_updated, file_comment, canvas_mention."), "limit": count("How many, 1 to 50."), "cursor": text(aCursor)}},
		{name: "unread", title: "See what is unread", method: "client.counts", reads: true, top: true,
			about: "Says which channels, direct messages and threads have messages the person hasn't read, and how many name them."},
		{name: "react", title: "React to a message", method: "reactions.add", top: true,
			about: "Adds the person's emoji reaction to a message.",
			input: map[string]any{"channel": text(aChannel), "timestamp": text(aTime), "name": text("The emoji's name, such as thumbsup or white_check_mark.")}, needs: []string{"channel", "timestamp", "name"}},
		{name: "schedule-message", title: "Send a message later", method: "chat.scheduleMessage", top: true,
			about: "Has a message of the person's sent at a time, up to 120 days ahead.",
			input: map[string]any{"channel": text(aChannel), "text": text("The message. " + inWords), "post_at": count("When, in Unix seconds."), "thread_ts": text("The ts of the message to reply under."),
				"files": things("Files the person can open that go with it, up to 10, each as {\"id\": \"F…\"}; messenger-list-files gives their IDs.")}, needs: []string{"channel", "text", "post_at"}},
		{name: "update-message", title: "Edit a message", method: "chat.update", top: true,
			about: "Changes the words of a message the person sent.",
			input: map[string]any{"channel": text(aChannel), "ts": text(aTime), "text": text("The new words. " + inWords)}, needs: []string{"channel", "ts", "text"}},
		{name: "delete-message", title: "Delete a message", method: "chat.delete",
			about: "Deletes a message the person sent, for everyone; it can't be undone.",
			input: map[string]any{"channel": text(aChannel), "ts": text(aTime)}, needs: []string{"channel", "ts"}},
		{name: "unreact", title: "Take a reaction off", method: "reactions.remove",
			about: "Takes the person's emoji reaction off a message.",
			input: map[string]any{"channel": text(aChannel), "timestamp": text(aTime), "name": text("The emoji's name.")}, needs: []string{"channel", "timestamp", "name"}},
		{name: "mark-read", title: "Mark a conversation read", method: "conversations.mark",
			about: "Marks a conversation read up to a message.",
			input: map[string]any{"channel": text(aChannel), "ts": text(aTime)}, needs: []string{"channel", "ts"}},
		{name: "message-link", title: "Get a message's link", method: "chat.getPermalink", reads: true,
			about: "Gets the address that opens a message.",
			input: map[string]any{"channel": text(aChannel), "message_ts": text(aTime)}, needs: []string{"channel", "message_ts"}},
		{name: "list-scheduled", title: "List messages to be sent", method: "chat.scheduledMessages.list", reads: true,
			about: "Lists the person's messages that wait to be sent, with the ID messenger-unschedule takes.",
			input: map[string]any{"channel": text("Only those for this conversation.")}},
		{name: "unschedule", title: "Don't send a scheduled message", method: "chat.deleteScheduledMessage",
			about: "Cancels a message that waits to be sent.",
			input: map[string]any{"channel": text(aChannel), "scheduled_message_id": text("Its ID (Q…).")}, needs: []string{"channel", "scheduled_message_id"}},
		{name: "find-workspaces", title: "Find workspaces to join", method: "workspaces.list", reads: true,
			about: "Lists the organization's workspaces the person may find: those they are in (is_member), those they may join (can_join) — one an invitation to their address waits in, an open one, " +
				"one their email's domain lets them into —, and those they may ask to join. Someone invited to the messenger and in no workspace yet finds the invitation here.",
			input: map[string]any{"query": text("Words in a workspace's name or description, or a coworker's name or email.")}},
		{name: "join-workspace", title: "Join a workspace", method: "workspaces.join",
			about: "Joins a workspace the person may join (messenger-find-workspaces lists them): by the invitation to their address that waits there, as opening its link does, or an open one.",
			input: map[string]any{"team_id": text("The workspace's ID (T…).")}, needs: []string{"team_id"}},
		{name: "person", title: "Get someone's profile", method: "users.info", reads: true, top: true,
			about: "Gets a person's profile: names, title, email, phone, time zone, status.",
			input: map[string]any{"user": text("Their ID (U…).")}, needs: []string{"user"}},
		{name: "set-status", title: "Set the person's status", method: "users.profile.set",
			about: "Sets the person's status: profile holds status_text, status_emoji (:spiral_calendar_pad:) and status_expiration (Unix seconds, 0 for good). Empty words and emoji clear it.",
			input: map[string]any{"profile": object("status_text, status_emoji, status_expiration.")}, needs: []string{"profile"}},
		{name: "pause-notifications", title: "Pause notifications", method: "dnd.setSnooze",
			about: "Pauses the person's notifications for some minutes.",
			input: map[string]any{"num_minutes": count("For how many minutes.")}, needs: []string{"num_minutes"}},
		{name: "list-todos", title: "List the person's to-dos", method: "todos.list", reads: true, top: true,
			about: "Lists the person's to-dos in the messenger — messages to come back to and things to do, with their due times —, the pending ones unless asked for others, 20 at a time (cursor for more).",
			input: map[string]any{"status": text("pending (the default), completed, snoozed or all."), "sort_by": text("date_due (the default) or date_created."),
				"limit": count("How many, 1 to 50."), "cursor": text("The next_cursor of the page before.")}},
		{name: "add-todo", title: "Add a to-do", method: "todos.create",
			about: "Adds a to-do for the person: words of its own (title), or a message to come back to (channel_id and message_ts — titled by the message), with a due time to be reminded at.",
			input: map[string]any{"title": text("What to do, 1 to 500 characters."), "channel_id": text("The message's conversation."), "message_ts": text("The message's ts."),
				"date_due": count("When it is due, in Unix seconds.")}},
		{name: "finish-todo", title: "Finish a to-do", method: "todos.update",
			about: "Marks a to-do done.",
			input: map[string]any{"todo_id": text("Its ID.")}, needs: []string{"todo_id"}, always: map[string]any{"status": "completed"}},
		{name: "set-reminder", title: "Set a reminder", method: "reminders.add",
			about: "Reminds the person, or a whole channel they are in (channel — everyone there sees it), of something at a time: once, or again and again (recurrence, or words that say so).",
			input: map[string]any{"text": text("What to be reminded of."), "time": text("When: Unix seconds, or in English words — in 15 minutes, tomorrow at 9am, on Tuesday, every weekday at 9am, every Thursday."),
				"channel":    text("The channel's ID, for one there; the person's own without it."),
				"recurrence": object("How it comes again: frequency (daily, weekly, monthly or yearly), weekdays for weekly ([\"monday\"]), interval 2 for every other week, day of the month, month.")},
			needs: []string{"text", "time"}},
		{name: "list-reminders", title: "List reminders", method: "reminders.list", reads: true,
			about: "Lists the person's own reminders to come, those that come again and again among them, or a channel's.",
			input: map[string]any{"channel": text("The channel's ID, for the reminders set there.")}},
		{name: "delete-reminder", title: "Delete a reminder", method: "reminders.delete",
			about: "Lets one of the person's own reminders go, or a channel's they are in.",
			input: map[string]any{"reminder": text("Its ID; messenger-list-reminders gives it.")}, needs: []string{"reminder"}},
		{name: "list-files", title: "Find files", method: "files.list", reads: true,
			about: "Lists the files the person may see, the newest first: in a conversation, of a person, of some kinds, or whose names hold some words. Each has an address to read it from (url_private).",
			input: map[string]any{"channel": text("Only those shared there."), "user": text("Only this person's."), "types": text("Comma-separated: images, pdfs, spaces, snippets, zips, gdocs, all."), "query": text("Words in their names."), "count": count("How many, 1 to 100."), "page": count("Which page, from 1.")}},
		{name: "delete-file", title: "Delete a file", method: "files.delete",
			about: "Deletes a file the person shared, for everyone; it can't be undone.",
			input: map[string]any{"file": text("The file's ID (F…).")}, needs: []string{"file"}},
		{name: "share-file-publicly", title: "Make a file's link for anyone", method: "files.sharedPublicURL",
			about: "Makes a link anyone may open a file at, logged in or not (permalink_public) — the person's own file, or one in a public channel — or answers the one it has; the person is asked first.",
			input: map[string]any{"file": text("The file's ID (F…).")}, needs: []string{"file"}},
		{name: "revoke-file-link", title: "Take a file's link for anyone away", method: "files.revokePublicURL",
			about: "Takes away the link for anyone of a file the person uploaded; it stops opening, and a link made again is a new one.",
			input: map[string]any{"file": text("The file's ID (F…).")}, needs: []string{"file"}},
	}
}

func channelTools() []apiTool {
	group := text("The user group's ID (S…); messenger-list-user-groups gives it.")
	return []apiTool{
		{name: "channel", title: "Get a channel's details", method: "conversations.info", reads: true,
			about: "Gets a conversation's details: name, topic, purpose, how many are in it, whether it is archived or private.",
			input: map[string]any{"channel": text(aChannel)}, needs: []string{"channel"}},
		{name: "channel-members", title: "List who is in a channel", method: "conversations.members", reads: true,
			about: "Lists the user IDs of those in a conversation.", input: map[string]any{"channel": text(aChannel)}, needs: []string{"channel"}},
		{name: "create-channel", title: "Make a channel", method: "conversations.create",
			about: "Makes a channel, public unless is_private, with the person in it.",
			input: map[string]any{"name": text("Lowercase words joined by dashes, 80 characters at most, without #."), "is_private": yes("Only those invited see it.")}, needs: []string{"name"}},
		{name: "join-channel", title: "Join a channel", method: "conversations.join", about: "Has the person join a public channel.", input: map[string]any{"channel": text(aChannel)}, needs: []string{"channel"}},
		{name: "leave-channel", title: "Leave a channel", method: "conversations.leave", about: "Has the person leave a channel.", input: map[string]any{"channel": text(aChannel)}, needs: []string{"channel"}},
		{name: "rename-channel", title: "Rename a channel", method: "conversations.rename", about: "Gives a channel another name.", input: map[string]any{"channel": text(aChannel), "name": text("The new name, without #.")}, needs: []string{"channel", "name"}},
		{name: "set-topic", title: "Set a channel's topic", method: "conversations.setTopic", about: "Sets the topic shown at a channel's top.", input: map[string]any{"channel": text(aChannel), "topic": text("The topic; empty clears it.")}, needs: []string{"channel"}},
		{name: "set-purpose", title: "Set a channel's description", method: "conversations.setPurpose", about: "Sets what a channel is for.", input: map[string]any{"channel": text(aChannel), "purpose": text("The description; empty clears it.")}, needs: []string{"channel"}},
		{name: "archive-channel", title: "Archive a channel", method: "conversations.archive", about: "Closes a channel to new messages; its history stays and it can be brought back with messenger-unarchive-channel.", input: map[string]any{"channel": text(aChannel)}, needs: []string{"channel"}},
		{name: "unarchive-channel", title: "Bring a channel back", method: "conversations.unarchive", about: "Opens an archived channel again.", input: map[string]any{"channel": text(aChannel)}, needs: []string{"channel"}},
		{name: "invite-to-channel", title: "Add people to a channel", method: "conversations.invite",
			about: "Adds people of the workspace to a channel the person is in.", input: map[string]any{"channel": text(aChannel), "users": text("Comma-separated user IDs (U…).")}, needs: []string{"channel", "users"}},
		{name: "remove-from-channel", title: "Take someone out of a channel", method: "conversations.kick",
			about: "Takes someone out of a channel.", input: map[string]any{"channel": text(aChannel), "user": text("Their ID (U…).")}, needs: []string{"channel", "user"}},
		{name: "list-pins", title: "List a channel's pins", method: "pins.list", reads: true, about: "Lists what is pinned in a conversation.", input: map[string]any{"channel": text(aChannel)}, needs: []string{"channel"}},
		{name: "pin", title: "Pin a message", method: "pins.add", about: "Pins a message for everyone in its conversation.", input: map[string]any{"channel": text(aChannel), "timestamp": text(aTime)}, needs: []string{"channel", "timestamp"}},
		{name: "unpin", title: "Unpin a message", method: "pins.remove", about: "Takes a message's pin away.", input: map[string]any{"channel": text(aChannel), "timestamp": text(aTime)}, needs: []string{"channel", "timestamp"}},
		{name: "list-bookmarks", title: "List a channel's bookmarks", method: "bookmarks.list", reads: true, about: "Lists the links kept at a channel's top.", input: map[string]any{"channel_id": text(aChannel)}, needs: []string{"channel_id"}},
		{name: "add-bookmark", title: "Add a bookmark to a channel", method: "bookmarks.add", always: map[string]any{"type": "link"},
			about: "Keeps a link at a channel's top.", input: map[string]any{"channel_id": text(aChannel), "title": text("What it is called."), "link": text("Its address."), "emoji": text("An emoji's name, :link:.")}, needs: []string{"channel_id", "title", "link"}},
		{name: "remove-bookmark", title: "Remove a channel's bookmark", method: "bookmarks.remove", about: "Takes a link off a channel's top.", input: map[string]any{"channel_id": text(aChannel), "bookmark_id": text("Its ID (Bk…).")}, needs: []string{"channel_id", "bookmark_id"}},
		{name: "list-user-groups", title: "List user groups", method: "usergroups.list", reads: true, about: "Lists the groups of people named with one @handle, with who is in each.", always: map[string]any{"include_users": true}},
		{name: "create-user-group", title: "Make a user group", method: "usergroups.create",
			about: "Makes a group of people that one @handle names.", input: map[string]any{"name": text("Its name."), "handle": text("Its handle, without @."), "description": text("What it is for."), "users": text("Comma-separated user IDs (U…).")}, needs: []string{"name", "handle"}},
		{name: "set-user-group-members", title: "Set who is in a user group", method: "usergroups.users.update",
			about: "Sets the whole list of who is in a user group.", input: map[string]any{"usergroup": group, "users": text("Comma-separated user IDs (U…), all of them.")}, needs: []string{"usergroup", "users"}},
	}
}

func documentTools() []apiTool {
	canvas, list := text("The canvas's ID (F…)."), text("The list's ID (F…).")
	return []apiTool{
		{name: "read-canvas", title: "Read a canvas", method: "canvases.getContent", reads: true, about: "Reads a canvas — a document in the messenger — as Markdown.", input: map[string]any{"canvas_id": canvas}, needs: []string{"canvas_id"}},
		{name: "create-canvas", title: "Make a canvas", method: "canvases.create",
			about: "Makes a canvas of the person's; with channel_id, at that channel's top for everyone in it.",
			input: map[string]any{"title": text("Its title."), "document_content": object("{\"type\": \"markdown\", \"markdown\": \"# Heading\\nWords…\"}"), "channel_id": text("A channel to put it at the top of.")}},
		{name: "edit-canvas", title: "Edit a canvas", method: "canvases.edit",
			about: "Changes a canvas: changes holds operations — insert_at_end, insert_at_start, insert_after, insert_before, replace, delete, rename — each with its document_content (Markdown) and, where it needs one, section_id (messenger-find-in-canvas). ![title](canvas_placeholder:kind) in the Markdown keeps a place for the person to fill: profile, workflow, canvas, image, file, link, video, audio or list. Code is written as words: whom it names and its links stay where the same code is written over it, and nowhere else.",
			input: map[string]any{"canvas_id": canvas, "changes": things("[{\"operation\": \"insert_at_end\", \"document_content\": {\"type\": \"markdown\", \"markdown\": \"…\"}}]")}, needs: []string{"canvas_id", "changes"}},
		{name: "find-in-canvas", title: "Find a canvas's sections", method: "canvases.sections.lookup", reads: true, about: "Finds sections of a canvas by their words or kind, with the section_id messenger-edit-canvas takes.",
			input: map[string]any{"canvas_id": canvas, "criteria": object("{\"section_types\": [\"any_header\"], \"contains_text\": \"words\"}")}, needs: []string{"canvas_id", "criteria"}},
		{name: "share-canvas", title: "Share a canvas", method: "canvases.access.set",
			about: "Lets people or channels read or edit a canvas.", input: map[string]any{"canvas_id": canvas, "access_level": text("read or write."), "user_ids": listOf("People (U…)."), "channel_ids": listOf("Channels (C…).")}, needs: []string{"canvas_id", "access_level"}},
		{name: "delete-canvas", title: "Delete a canvas", method: "canvases.delete",
			about: "Deletes a canvas for everyone; it can't be undone.", input: map[string]any{"canvas_id": canvas}, needs: []string{"canvas_id"}},
		{name: "list", title: "Get a list's columns", method: "slackLists.info", reads: true, about: "Gets a list — a table of items with columns — with its columns' IDs and kinds and its views.", input: map[string]any{"list_id": list}, needs: []string{"list_id"}},
		{name: "list-items", title: "Read a list's items", method: "slackLists.items.list", reads: true, about: "Reads a list's items, each field under its column's ID (messenger-list says what they are).",
			input: map[string]any{"list_id": list, "limit": count("How many, 1 to 200."), "cursor": text(aCursor)}, needs: []string{"list_id"}},
		{name: "create-list", title: "Make a list", method: "slackLists.create", about: "Makes a list of the person's with columns.",
			input: map[string]any{"name": text("Its name."), "schema": things("Columns: [{\"key\": \"task\", \"name\": \"Task\", \"type\": \"text\", \"is_primary_column\": true}, {\"key\": \"due\", \"name\": \"Due\", \"type\": \"date\"}]; types: text, number, select, multi_select, date, user, checkbox, email, phone, link, rating, vote, attachment."), "todo_mode": yes("Add an assignee, a due date and a done box.")}, needs: []string{"name"}},
		{name: "add-list-item", title: "Add an item to a list", method: "slackLists.items.create", about: "Adds an item to a list.",
			input: map[string]any{"list_id": list, "initial_fields": things("[{\"column_id\": \"Col…\", \"text\": \"Write it\"}]: the value under its kind — text, number, select, date, user, checkbox, link.")}, needs: []string{"list_id"}},
		{name: "update-list-items", title: "Change a list's items", method: "slackLists.items.update", about: "Changes fields of a list's items.",
			input: map[string]any{"list_id": list, "cells": things("[{\"row_id\": \"Rec…\", \"column_id\": \"Col…\", \"checkbox\": true}]: the value under its kind.")}, needs: []string{"list_id", "cells"}},
		{name: "delete-list-item", title: "Delete a list's item", method: "slackLists.items.delete", about: "Deletes an item of a list.", input: map[string]any{"list_id": list, "id": text("The item's ID (Rec…).")}, needs: []string{"list_id", "id"}},
		{name: "share-list", title: "Share a list", method: "slackLists.access.set",
			about: "Lets people or channels read or edit a list.", input: map[string]any{"list_id": list, "access_level": text("read or write."), "user_ids": listOf("People (U…)."), "channel_ids": listOf("Channels (C…).")}, needs: []string{"list_id", "access_level"}},
		{name: "list-comments", title: "Read a canvas's or an item's comments", method: "files.comments.list", reads: true, about: "Reads the comments on a canvas, or on a list's items.", input: map[string]any{"file": text("The canvas's or list's ID (F…).")}, needs: []string{"file"}},
		{name: "list-workflows", title: "List workflows", method: "workflows.list", reads: true, about: "Lists the workflows the person may start or looks after, with what starts each."},
		{name: "start-workflow", title: "Start a workflow", method: "workflows.triggers.trip", about: "Starts a workflow that a link starts, as the person; one that begins with a form waits for them to fill it in on their screen.",
			input: map[string]any{"workflow_id": text("The workflow's ID (Wf…)."), "channel": text("The conversation it starts in.")}, needs: []string{"workflow_id"}},
	}
}

func adminTools() []apiTool {
	user := text("The member's ID (U…).")
	importID := text("The import's ID (Im…).")
	companyGroup := text("The group's ID (S…), from messenger-list-company-groups.")
	return []apiTool{
		{name: "create-workspace", title: "Make a workspace", method: "admin.teams.create",
			about: "Makes a workspace of the server's organization, with its #all- and #social channels; on a server whose messenger has none yet (other tools answer team_not_found), the first, which every account of the server then joins. For the server's administrators.",
			input: map[string]any{"team_name": text("Its name, up to 80 characters."), "team_domain": text("Its address /messenger/<domain>: lower-case letters, numbers and dashes."),
				"team_discoverability": text("Who of the organization finds it: open, invite_only (by default), closed or unlisted.")},
			needs: []string{"team_name", "team_domain"}},
		{name: "list-members", title: "List the workspace's members", method: "admin.users.list", reads: true, about: "Lists every member with their role, email, when they joined and whether they are active; for administrators."},
		{name: "make-admin", title: "Make a member an administrator", method: "admin.users.setAdmin", about: "Makes a member an administrator of the workspace.", input: map[string]any{"user_id": user}, needs: []string{"user_id"}},
		{name: "make-member", title: "Make someone a regular member", method: "admin.users.setRegular", about: "Makes an administrator or a guest a regular member.", input: map[string]any{"user_id": user}, needs: []string{"user_id"}},
		{name: "make-guest", title: "Make a member a guest", method: "admin.users.setGuest", about: "Makes a member a guest of some channels alone.",
			input: map[string]any{"user_id": user, "channel_ids": listOf("The channels (C…)."), "is_ultra_restricted": yes("A guest of one channel."), "expiration_ts": count("Until when, in Unix seconds.")}, needs: []string{"user_id", "channel_ids"}},
		{name: "deactivate-member", title: "Deactivate a member", method: "admin.users.remove", about: "Takes a member out of the workspace; what they wrote stays, and messenger-activate-member has them back.", input: map[string]any{"user_id": user}, needs: []string{"user_id"}},
		{name: "transfer-ownership", title: "Transfer the workspace's ownership", method: "admin.workspace.transferOwnership",
			about: "Makes an active full member the workspace's primary owner; whoever is it now, who alone may ask for this, becomes one of its owners. Only the new one can transfer it again.", input: map[string]any{"user_id": user}, needs: []string{"user_id"}},
		{name: "activate-member", title: "Activate a member again", method: "admin.users.restore", about: "Has a deactivated member back as they were.", input: map[string]any{"user_id": user}, needs: []string{"user_id"}},
		{name: "invite-people", title: "Invite people by email", method: "users.invites.send", about: "Invites people to the workspace by email; where the server mails nothing, or mails no link as it has no public address, answers each one's link to pass on.",
			input: map[string]any{"emails": listOf("Their email addresses."), "type": text("member, multi_channel_guest or single_channel_guest."), "channel_ids": listOf("Channels to add them to."), "message": text("Words of the person's own.")}, needs: []string{"emails"}},
		{name: "list-invitations", title: "List invitations", method: "users.invites.list", reads: true,
			about: "Lists the invitations that wait and those taken up, the newest first, 100 at a time (cursor for more).", input: map[string]any{"cursor": text(aCursor)}},
		{name: "list-company-groups", title: "List the company's groups", method: "admin.idpGroups.list", reads: true,
			about: "Lists the company's groups (IdP groups) with people of this organization: how many are in each, the workspaces it is connected to (auto_provision: its people must be in), how many channels, and its @handle where it may be mentioned. Who is in one is set on the server, never here.",
			input: map[string]any{"query": text("Words in its name."), "cursor": text(aCursor)}},
		{name: "connect-company-group", title: "Connect a company group to workspaces", method: "admin.usergroups.addTeams",
			about: "Adds everyone in a company group to workspaces. With auto_provision true membership is required: later comers are added too, nobody leaves on their own, and whoever leaves the group leaves the workspace; given for one already connected, it changes that. For the organization's administrators.",
			input: map[string]any{"usergroup_id": companyGroup, "team_ids": listOf("The workspaces (T…)."), "auto_provision": yes("Membership is required.")}, needs: []string{"usergroup_id", "team_ids"}},
		{name: "disconnect-company-group", title: "Disconnect a company group from workspaces", method: "admin.usergroups.removeTeams",
			about: "Disconnects a company group from workspaces and takes its people out of them, but those another connected group has there. For the organization's administrators.",
			input: map[string]any{"usergroup_id": companyGroup, "team_ids": listOf("The workspaces (T…).")}, needs: []string{"usergroup_id", "team_ids"}},
		{name: "add-group-channels", title: "Connect a company group to channels", method: "admin.usergroups.addChannels",
			about: "Adds a company group's people to channels, now and as they join the group; each may leave. The channels are of a workspace where the group's membership is required, or the whole organization's.",
			input: map[string]any{"usergroup_id": companyGroup, "channel_ids": listOf("The channels (C…), up to 100.")}, needs: []string{"usergroup_id", "channel_ids"}},
		{name: "remove-group-channels", title: "Disconnect a company group from channels", method: "admin.usergroups.removeChannels",
			about: "No longer adds a company group's newcomers to channels; whoever is in one stays.",
			input: map[string]any{"usergroup_id": companyGroup, "channel_ids": listOf("The channels (C…).")}, needs: []string{"usergroup_id", "channel_ids"}},
		{name: "mention-company-group", title: "Let a company group be mentioned", method: "admin.usergroups.update",
			about: "Says whether messages may mention a company group (up to 5,000 people) as @handle, as any user group.",
			input: map[string]any{"id": companyGroup, "handle": text("Its handle: lower case, no spaces."), "is_visible": yes("It may be mentioned.")}, needs: []string{"id", "is_visible"}},
		{name: "get-rules", title: "Read the workspace's rules", method: "admin.rules.get", reads: true, about: "Reads who may invite, call everyone, delete, make groups, emoji and apps; how long messages may be edited; and how long messages and files are kept."},
		{name: "set-rules", title: "Change the workspace's rules", method: "admin.rules.set", about: "Changes the workspace's rules. keep_messages and keep_files delete what is older than that many days, for good; they are the owners' to change.",
			input: map[string]any{"rules": object("Any of: invites, everyone, deletes, groups, emoji, apps (\"all\" or \"admins\"); edits (minutes, -1 any time, 0 never); keep_messages, keep_files (days, 0 for good).")}, needs: []string{"rules"}},
		{name: "get-settings", title: "Read the workspace's settings", method: "admin.settings.get", reads: true,
			about: "Reads how names, email addresses and pronouns show, the display name guidelines, the default do-not-disturb hours, whether join and leave lines show, and the permissions beside the rules: automated messages, analytics, profile fields and workflows."},
		{name: "set-settings", title: "Change the workspace's settings", method: "admin.settings.set", about: "Changes the workspace's settings; those not given stay.",
			input: map[string]any{"settings": object("Any of: display_real_names, display_real_names_in_mentions, allow_display_pronouns, show_join_leave, dnd_enabled, " +
				"workflow_export_enabled, slackbot_responses_enabled, stats_only_admins, member_analytics, workflows_webhook_trigger_enabled, workflows_export_csv_enabled (true or false); " +
				"display_email_addresses (none, members or everyone); custom_username_policy (words, \"\" for the default); dnd_start_hour, dnd_end_hour (\"HH:MM\" on the half hour); " +
				"change_team_profile (admins or owners); workflow_publish (all, admins or chosen) with workflow_publishers (user and user group IDs); " +
				"workflow_messages_edit, workflow_messages_delete (managers or nobody).")}, needs: []string{"settings"}},
		{name: "set-workspace-url", title: "Change the workspace's URL", method: "admin.settings.setDomain", about: "Gives the workspace a new domain, its address /messenger/<domain>; the old one leads to it until another workspace takes it.",
			input: map[string]any{"domain": text("Lower-case letters, numbers and dashes, starting and ending with a letter or number.")}, needs: []string{"domain"}},
		{name: "audit-log", title: "Read the audit log", method: "admin.logs.list", reads: true, about: "Reads what administrators did, the latest first.", input: map[string]any{"action": text("Only this action, such as user_deactivated."), "cursor": text(aCursor)}},
		{name: "list-imports", title: "List imports from Slack", method: "imports.list", reads: true, about: "Lists the Slack exports given to the messenger and how far each has come: its people and who they are here, its channels and where they go."},
		{name: "start-import", title: "Start an import from Slack", method: "imports.start",
			about: "Brings a Slack export in. The person gives the ZIP on the messenger's page (workspace menu › Tools & settings › Import data); look it over with messenger-list-imports, then start: people matches Slack's user IDs to people here, channels says where each goes.",
			input: map[string]any{"import_id": importID, "people": object("{\"U01ABC\": \"U…\"}: who each is here, \"\" for a name alone."), "channels": object("{\"C01ABC\": \"new\"}: \"new\", \"skip\", or a channel's ID here."), "files": yes("Bring the files too.")}, needs: []string{"import_id"}},
		{name: "stop-import", title: "Stop an import", method: "imports.cancel", about: "Stops an import; what came stays, and messenger-start-import goes on with it.", input: map[string]any{"import_id": importID}, needs: []string{"import_id"}},
		{name: "reverse-import", title: "Reverse an import", method: "imports.remove",
			about: "Deletes for good what an import brought: its messages, its files, and the channels it made that nobody wrote in since; the people it named stay. It goes on apart; Slackbot tells the one who asked once it is done. It can't be undone.",
			input: map[string]any{"import_id": importID}, needs: []string{"import_id"}},
		{name: "list-unclaimed", title: "List imported people without an account", method: "imports.people.list", reads: true, about: "Lists the people an import named who have no account here, with how much each wrote."},
		{name: "claim-person", title: "Say who an imported person is", method: "imports.people.claim", about: "Gives what an imported person wrote, and their direct messages, to a person here; it can't be undone.",
			input: map[string]any{"imported": text("Their ID in messenger-list-unclaimed."), "user": text("Who they are here (U…).")}, needs: []string{"imported", "user"}},
		{name: "list-apps", title: "List apps", method: "apps.list", reads: true, about: "Lists the messenger's apps (bots), their commands and shortcuts."},
		{name: "check-manifest", title: "Check an app's manifest", method: "apps.manifest.validate", reads: true, about: "Checks an app's manifest — Slack's own, in JSON or YAML — and answers everything wrong in it.", input: map[string]any{"manifest": text("The manifest's text.")}, needs: []string{"manifest"}},
		{name: "create-app", title: "Make an app of a manifest", method: "apps.manifest.create", about: "Makes an app (a bot) of a manifest, as Slack's. Installing it and its tokens are the person's, on the app's page (Agents & tools › Apps).", input: map[string]any{"manifest": text("The manifest's text, JSON or YAML.")}, needs: []string{"manifest"}},
		{name: "update-app", title: "Change an app's manifest", method: "apps.manifest.update", about: "Changes what an app is and does.", input: map[string]any{"app_id": text("The app's ID (A…)."), "manifest": text("The whole manifest.")}, needs: []string{"app_id", "manifest"}},
		{name: "list-app-requests", title: "List requests to install apps", method: "admin.apps.requests.list", reads: true,
			about: "Lists the apps members ask the administrators to let them install, why, and what each app may do, 100 at a time (cursor for more).",
			input: map[string]any{"cursor": text(aCursor)}},
		{name: "approve-app", title: "Approve an app", method: "admin.apps.approve", about: "Lets every member install an app, as long as it asks for no more than it does now.",
			input: map[string]any{"app_id": text("The app's ID (A…), from messenger-list-app-requests.")}, needs: []string{"app_id"}},
		{name: "restrict-app", title: "Restrict an app", method: "admin.apps.restrict", about: "Keeps members from installing an app; messenger-approve-app lets them again. Where it is installed it stays.",
			input: map[string]any{"app_id": text("The app's ID (A…).")}, needs: []string{"app_id"}},
		{name: "find-any-workflow", title: "Find any workflow", method: "admin.workflows.search", reads: true, about: "Finds the workspace's workflows whoever made them, published or not, with who manages each; no_collaborators for those nobody does.",
			always: map[string]any{"publish_status": "all", "sort_dir": "asc"},
			input:  map[string]any{"query": text("Words in its title or description."), "no_collaborators": map[string]any{"type": "boolean"}, "cursor": text(aCursor)}},
		{name: "hand-on-workflow", title: "Have someone manage a workflow", method: "admin.workflows.collaborators.add", about: "Makes people managers of workflows, such as those of someone who left.",
			input: map[string]any{"workflow_ids": text("The workflows' IDs, comma-separated."), "collaborator_ids": text("The people's IDs, comma-separated.")}, needs: []string{"workflow_ids", "collaborator_ids"}},
		{name: "list-emoji", title: "List custom emoji", method: "emoji.list", reads: true, about: "Lists the emoji the workspace's people added."},
	}
}
