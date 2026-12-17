package messenger

import (
	"strings"
	"testing"
	"time"
)

// A message an app writes piece by piece keeps each piece as it comes: the
// server started anew goes on from all of them. One its app leaves waiting
// is ended as it stands; and the whole message keeps any message's limits.
func TestStreamKept(t *testing.T) {
	routes, service, _ := listServer(t)
	const admin = "admin00000000001"
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": talkerManifest}), "create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	started := ok(t, call(t, routes, admin, "apps.threads.start", map[string]string{"app_id": app}), "the app's conversation")
	channel, thread := started["channel"].(string), started["thread_ts"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "thread_ts": thread, "text": "Count"}), "ask")
	start := func() string {
		return ok(t, asToken(t, routes, bot, "chat.startStream", map[string]any{"channel": channel, "thread_ts": thread, "markdown_text": "One"}), "startStream")["ts"].(string)
	}
	forget := func() {
		service.web.apps.mu.Lock()
		clear(service.web.apps.streams)
		service.web.apps.mu.Unlock()
	}
	read := func(ts string) map[string]any {
		for _, raw := range ok(t, call(t, routes, admin, "conversations.replies", map[string]string{"channel": channel, "ts": thread}), "replies")["messages"].([]any) {
			if one := raw.(map[string]any); one["ts"] == ts {
				return one
			}
		}
		t.Fatalf("no message %s", ts)
		return nil
	}

	// Pieces within a second of each other, then the server forgets.
	stream := start()
	ok(t, asToken(t, routes, bot, "chat.appendStream", map[string]any{"channel": channel, "ts": stream, "markdown_text": " two"}), "two")
	ok(t, asToken(t, routes, bot, "chat.appendStream", map[string]any{"channel": channel, "ts": stream, "markdown_text": " three"}), "three")
	forget()
	ok(t, asToken(t, routes, bot, "chat.appendStream", map[string]any{"channel": channel, "ts": stream, "markdown_text": " four"}), "four")
	forget()
	whole := ok(t, asToken(t, routes, bot, "chat.stopStream", map[string]any{"channel": channel, "ts": stream}), "stop")["message"].(map[string]any)
	if words := whole["blocks"].([]any)[0].(map[string]any)["text"]; words != "One two three four" {
		t.Fatalf("after starting anew: %q", words)
	}

	// The whole message keeps fifty blocks.
	stream = start()
	section := map[string]any{"type": "section", "text": map[string]any{"type": "mrkdwn", "text": "x"}}
	many := []any{}
	for range 30 {
		many = append(many, section)
	}
	ok(t, asToken(t, routes, bot, "chat.appendStream", map[string]any{"channel": channel, "ts": stream, "chunks": []map[string]any{{"type": "blocks", "blocks": many}}}), "thirty blocks")
	if got := asToken(t, routes, bot, "chat.appendStream", map[string]any{"channel": channel, "ts": stream, "chunks": []map[string]any{{"type": "blocks", "blocks": many}}}); got["error"] != "invalid_blocks" {
		t.Fatalf("sixty-one blocks: %v", got)
	}
	ok(t, asToken(t, routes, bot, "chat.appendStream", map[string]any{"channel": channel, "ts": stream, "markdown_text": " still"}), "words after a refusal")

	// Left waiting, it ends as it stands, and is no longer held.
	ok(t, asToken(t, routes, bot, "chat.appendStream", map[string]any{"channel": channel, "ts": stream, "markdown_text": " last"}), "last")
	service.web.now = func() time.Time { return time.Now().Add(streamWaits + time.Minute) }
	service.web.closeStale(t.Context())
	if left := read(stream); left["streaming_state"] != "completed" || !strings.Contains(left["text"].(string), "last") {
		t.Fatalf("left waiting: %v", left)
	}
	service.web.apps.mu.Lock()
	held := len(service.web.apps.streams)
	service.web.apps.mu.Unlock()
	if held != 0 {
		t.Fatalf("%d still held", held)
	}
}
