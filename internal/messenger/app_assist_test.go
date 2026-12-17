package messenger

import (
	"strings"
	"testing"
	"time"
)

const talkerManifest = `{
	"display_information": {"name": "Helper"},
	"features": {"bot_user": {"display_name": "Helper"}, "app_home": {"messages_tab_enabled": true},
		"assistant_view": {"assistant_description": "Answers"}, "unfurl_domains": ["tracker.test"]},
	"oauth_config": {"scopes": {"bot": ["assistant:write", "chat:write", "im:history", "links:read", "links:write", "channels:read", "channels:history"]}},
	"settings": {"socket_mode_enabled": true, "event_subscriptions": {"bot_events": ["assistant_thread_started", "message.im", "link_shared"]}}}`

// TestAssistant talks with an app as Slack's AI apps: it hears of the
// conversation begun, offers things to ask, says what it is at, and writes
// its answer as it thinks; and it says what a link of its own is.
func TestAssistant(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": talkerManifest}), "create")["app_id"].(string)
	given := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")
	bot := given["bot_token"].(string)
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app}), "own token")["app_token"].(string)
	helper := connect(t, routes, own, func(map[string]any) any { return nil })

	started := ok(t, call(t, routes, admin, "apps.threads.start", map[string]string{"app_id": app}), "start")
	told := helper.next(t, "events_api")["event"].(map[string]any)
	thread := told["assistant_thread"].(map[string]any)
	if told["type"] != "assistant_thread_started" || thread["channel_id"] != started["channel"] || thread["thread_ts"] != started["thread_ts"] {
		t.Fatalf("what it was told: %v", told)
	}
	at := map[string]any{"channel_id": thread["channel_id"], "thread_ts": thread["thread_ts"]}
	with := func(more map[string]any) map[string]any {
		all := map[string]any{"channel": at["channel_id"]}
		for name, value := range at {
			all[name] = value
		}
		for name, value := range more {
			all[name] = value
		}
		return all
	}
	ok(t, asToken(t, routes, bot, "assistant.threads.setSuggestedPrompts", with(map[string]any{"title": "Ask", "prompts": []map[string]any{{"title": "Weather", "message": "How is the weather?"}}})), "prompts")
	ok(t, asToken(t, routes, bot, "assistant.threads.setTitle", with(map[string]any{"title": "The weather"})), "title")
	ok(t, asToken(t, routes, bot, "assistant.threads.setStatus", with(map[string]any{"status": "is looking out of the window"})), "status")
	channel, ts := thread["channel_id"].(string), thread["thread_ts"].(string)
	parent := ok(t, call(t, routes, admin, "conversations.replies", map[string]string{"channel": channel, "ts": ts}), "replies")["messages"].([]any)[0].(map[string]any)
	if about := parent["assistant_app_thread"].(map[string]any); about["title"] != "The weather" || len(about["prompts"].([]any)) != 1 {
		t.Fatalf("the conversation: %v", parent)
	}
	// One nothing was said in is gone on with; one that was talked in isn't.
	if again := ok(t, call(t, routes, admin, "apps.threads.start", map[string]string{"app_id": app}), "start again"); again["thread_ts"] != ts {
		t.Fatalf("a second empty conversation: %v", again)
	}
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "thread_ts": ts, "text": "How is it?"}), "ask")

	stream := ok(t, asToken(t, routes, bot, "chat.startStream", with(map[string]any{"markdown_text": "It is **"})), "startStream")["ts"].(string)
	here := map[string]any{"channel": channel, "ts": stream}
	ok(t, asToken(t, routes, bot, "chat.appendStream", map[string]any{"channel": channel, "ts": stream, "markdown_text": "sunny** today"}), "appendStream")
	ok(t, asToken(t, routes, bot, "chat.appendStream", map[string]any{"channel": channel, "ts": stream, "chunks": []map[string]any{{"type": "task_update", "id": "a", "title": "Look outside", "status": "in_progress"}}}), "a task")
	if got := call(t, routes, admin, "chat.appendStream", map[string]string{"channel": channel, "ts": stream, "markdown_text": "no"}); got["error"] != "not_allowed_token_type" {
		t.Fatalf("a person goes on with an app's message: %v", got)
	}
	whole := ok(t, asToken(t, routes, bot, "chat.stopStream", map[string]any{"channel": channel, "ts": stream, "chunks": []map[string]any{{"type": "task_update", "id": "a", "status": "complete"}, {"type": "markdown_text", "text": "Take a hat."}}}), "stopStream")["message"].(map[string]any)
	blocks := whole["blocks"].([]any)
	if len(blocks) != 3 || blocks[0].(map[string]any)["text"] != "It is **sunny** today" || blocks[1].(map[string]any)["status"] != "complete" || blocks[1].(map[string]any)["title"] != "Look outside" || whole["streaming_state"] != "completed" {
		t.Fatalf("the whole answer: %v", whole)
	}
	if got := asToken(t, routes, bot, "chat.appendStream", with(here)); got["error"] != "no_text" && got["error"] != "message_not_in_streaming_state" {
		t.Fatalf("one finished goes on: %v", got)
	}
	if list := ok(t, call(t, routes, admin, "apps.threads.list", map[string]string{"app_id": app}), "list")["threads"].([]any); len(list) != 1 || list[0].(map[string]any)["title"] != "The weather" {
		t.Fatalf("the conversations had: %v", list)
	}
	if again := ok(t, call(t, routes, admin, "apps.threads.start", map[string]string{"app_id": app}), "a new one"); again["thread_ts"] == ts {
		t.Fatalf("the new one is the old: %v", again)
	}

	plans := channelOf(t, routes, admin, "plans")
	link := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "See <https://tracker.test/7> and <https://other.test/>"}), "a link")["ts"].(string)
	for {
		if told = helper.next(t, "events_api")["event"].(map[string]any); told["type"] == "link_shared" {
			break
		}
	}
	if links := told["links"].([]any); len(links) != 1 || told["message_ts"] != link {
		t.Fatalf("the links it was told of: %v", told)
	}
	if got := asToken(t, routes, bot, "chat.unfurl", map[string]any{"channel": plans, "ts": link, "unfurls": map[string]any{"https://other.test/": map[string]any{"title": "Not theirs"}}}); got["error"] != "cannot_unfurl_url" {
		t.Fatalf("a link at another's domain: %v", got)
	}
	ok(t, asToken(t, routes, bot, "chat.unfurl", map[string]any{"channel": plans, "ts": link, "unfurls": map[string]any{"https://tracker.test/7": map[string]any{"title": "Ticket 7", "text": "It is *open*"}}}), "unfurl")
	for _, one := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}), "history")["messages"].([]any) {
		if message := one.(map[string]any); message["ts"] == link {
			if cards, _ := message["attachments"].([]any); len(cards) != 1 || cards[0].(map[string]any)["title"] != "Ticket 7" || !strings.Contains(cards[0].(map[string]any)["from_url"].(string), "tracker") {
				t.Fatalf("what the link shows: %v", message)
			}
		}
	}
}

// TestOlderMethods calls what apps written for Slack call by its older
// names: a reminder is a to-do, and an app's search reads as its person.
func TestOlderMethods(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	added := ok(t, call(t, routes, admin, "reminders.add", map[string]string{"text": "Water the plants", "time": "in 20 minutes"}), "reminders.add")["reminder"].(map[string]any)
	if list := ok(t, call(t, routes, admin, "reminders.list", nil), "reminders.list")["reminders"].([]any); len(list) != 1 || list[0].(map[string]any)["text"] != "Water the plants" || list[0].(map[string]any)["time"].(float64) == 0 {
		t.Fatalf("the reminders: %v", list)
	}
	if got := call(t, routes, admin, "reminders.add", map[string]string{"text": "x", "time": "when the moon is full"}); got["error"] != "cannot_parse" {
		t.Fatalf("a time no one can tell: %v", got)
	}
	ok(t, call(t, routes, admin, "reminders.complete", map[string]string{"reminder": added["id"].(string)}), "complete")
	ok(t, call(t, routes, admin, "reminders.delete", map[string]string{"reminder": added["id"].(string)}), "delete")
	if got := call(t, routes, admin, "reminders.info", map[string]string{"reminder": added["id"].(string)}); got["error"] != "not_found" {
		t.Fatalf("one deleted: %v", got)
	}
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "The warehouse opens on Monday"}), "post")
	results := ok(t, asToken(t, routes, mcpPersonToken(t, routes, admin), "assistant.search.context", map[string]any{"query": "warehouse"}), "search")["results"].(map[string]any)["messages"].([]any)
	if len(results) != 1 || results[0].(map[string]any)["content"] != "The warehouse opens on Monday" || results[0].(map[string]any)["channel_id"] != plans {
		t.Fatalf("what is found: %v", results)
	}
}

// TestCalls has an app say of a meeting it holds elsewhere, and who is in it.
func TestCalls(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Meet"},"features":{"bot_user":{"display_name":"Meet"}},"oauth_config":{"scopes":{"bot":["calls:write","calls:read"]}}}`}), "create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	made := map[string]any{"external_unique_id": "m-1", "join_url": "https://meet.test/1", "title": "Stand-up", "users": []map[string]any{{"external_id": "x", "display_name": "Guest"}}}
	id := ok(t, asToken(t, routes, bot, "calls.add", made), "add")["call"].(map[string]any)["id"].(string)
	if got := asToken(t, routes, bot, "calls.add", made); got["error"] != "call_already_exists" {
		t.Fatalf("the same twice: %v", got)
	}
	ok(t, asToken(t, routes, bot, "calls.participants.add", map[string]any{"id": id, "users": []map[string]any{{"slack_id": ids[member]}}}), "someone comes")
	ok(t, asToken(t, routes, bot, "calls.participants.remove", map[string]any{"id": id, "users": []map[string]any{{"external_id": "x"}}}), "someone goes")
	ok(t, asToken(t, routes, bot, "calls.end", map[string]any{"id": id, "duration": 600}), "end")
	info := ok(t, call(t, routes, member, "calls.info", map[string]string{"id": id}), "info")["call"].(map[string]any)
	if users := info["users"].([]any); len(users) != 1 || users[0].(map[string]any)["slack_id"] != ids[member] || info["date_end"].(float64)-info["date_start"].(float64) != 600 {
		t.Fatalf("the meeting: %v", info)
	}
}

// Someone a call is shared with in a direct message declines it: the app
// that holds it hears call_rejected; its maker, a closed call or a channel
// can't.
func TestCallRejected(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	manifest := `{"display_information":{"name":"Meet"},"features":{"bot_user":{"display_name":"Meet"}},"oauth_config":{"scopes":{"bot":["calls:write","calls:read"]}},` +
		`"settings":{"socket_mode_enabled":true,"event_subscriptions":{"bot_events":["call_rejected"]}}}`
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app}), "apps.tokens.create")["app_token"].(string)
	listening := connect(t, routes, own, func(map[string]any) any { return nil })
	id := ok(t, asToken(t, routes, bot, "calls.add", map[string]any{"external_unique_id": "m-2", "join_url": "https://meet.test/2"}), "add")["call"].(map[string]any)["id"].(string)
	dm := ok(t, call(t, routes, member, "conversations.open", map[string]string{"users": ids[admin]}), "open")["channel"].(map[string]any)["id"].(string)
	plans := channelOf(t, routes, member, "plans")
	if got := call(t, routes, member, "calls.reject", map[string]string{"id": id, "channel": plans}); got["error"] != "channel_not_found" {
		t.Fatalf("declined in a channel: %v", got)
	}
	ok(t, call(t, routes, member, "calls.reject", map[string]string{"id": id, "channel": dm}), "decline")
	deadline := time.After(5 * time.Second)
	for heard := false; !heard; {
		select {
		case told := <-listening.told:
			payload, _ := told["payload"].(map[string]any)
			if event, _ := payload["event"].(map[string]any); event["type"] == "call_rejected" {
				if event["call_id"] != id || event["user_id"] != ids[member] || event["channel_id"] != dm || event["external_unique_id"] != "m-2" {
					t.Fatalf("call_rejected: %v", event)
				}
				heard = true
			}
		case <-deadline:
			t.Fatal("never heard call_rejected")
		}
	}
	ok(t, asToken(t, routes, bot, "calls.end", map[string]any{"id": id}), "end")
	if got := call(t, routes, member, "calls.reject", map[string]string{"id": id, "channel": dm}); got["error"] != "cannot_reject" {
		t.Fatalf("declined once over: %v", got)
	}
}

// files.upload is retired, answered as Slack answers it now.
func TestFilesUploadRetired(t *testing.T) {
	routes, _, _ := listServer(t)
	_, token, _ := installedBot(t, routes, "admin00000000001")
	if got := asToken(t, routes, token, "files.upload", map[string]any{"content": "synthetic", "filename": "a.txt"}); got["error"] != "method_deprecated" {
		t.Fatalf("files.upload: %v", got)
	}
}
