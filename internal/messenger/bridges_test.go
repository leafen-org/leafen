package messenger

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestBridge joins a channel of one messenger to a channel of another that
// stands in for Slack, whose API it speaks: what is said, answered, changed,
// reacted to and taken back in either is so in both, once.
func TestBridge(t *testing.T) {
	there, slack, thereIDs := listServer(t)
	here, service, _ := listServer(t)
	filesFor(slack)
	filesFor(service)
	// Slack, which can be made to turn deletions away for a while, and whose
	// answer to a message posted comes a while after the message is there:
	// an answer to it there is heard of before.
	var refusing atomic.Bool
	line := httptest.NewServer(http.HandlerFunc(func(answer http.ResponseWriter, asked *http.Request) {
		if refusing.Load() && strings.HasSuffix(asked.URL.Path, "/chat.delete") {
			http.Error(answer, "down", http.StatusServiceUnavailable)
			return
		}
		if !strings.HasSuffix(asked.URL.Path, "/chat.postMessage") {
			there.ServeHTTP(answer, asked)
			return
		}
		posted := httptest.NewRecorder()
		there.ServeHTTP(posted, asked)
		time.Sleep(400 * time.Millisecond)
		maps.Copy(answer.Header(), posted.Header())
		answer.WriteHeader(posted.Code)
		_, _ = answer.Write(posted.Body.Bytes())
	}))
	t.Cleanup(line.Close)
	service.web.bridges.base = line.URL + "/messenger/api/"
	const admin, member = "admin00000000001", "member0000000002"
	app := ok(t, call(t, there, admin, "apps.manifest.create", map[string]string{"manifest": manifestText(bridgeApp)}), "make the app")["app_id"].(string)
	bot := ok(t, call(t, there, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	own := ok(t, call(t, there, admin, "apps.tokens.create", map[string]string{"app_id": app}), "its own token")["app_token"].(string)
	plans := channelOf(t, there, admin, "plans")
	ok(t, call(t, there, member, "conversations.join", map[string]string{"channel": plans}), "join there")

	if got := call(t, here, member, "bridges.info", nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member reads the connection: %v", got)
	}
	if got := call(t, here, admin, "bridges.connect", map[string]string{"bot_token": "xoxb-none", "app_token": own}); got["error"] != "invalid_bot_token" {
		t.Fatalf("a token that is none: %v", got)
	}
	ok(t, call(t, here, admin, "bridges.connect", map[string]string{"bot_token": bot, "app_token": own}), "connect")
	listed := ok(t, call(t, here, admin, "bridges.channels", nil), "channels there")["channels"].([]any)
	if len(listed) == 0 {
		t.Fatal("no channels there")
	}
	added := ok(t, call(t, here, admin, "bridges.add", map[string]string{"slack_channel": plans}), "add")["bridges"].([]any)[0].(map[string]any)
	channel := added["channel"].(string)
	if added["name"] != "plans" || added["slack_channel"] != plans {
		t.Fatalf("the channel it made: %v", added)
	}
	// An app writes as its person here, read on Slack too, as Slack's apps.
	if got := call(t, here, admin+"@app:test.notes", "chat.postMessage", map[string]string{"channel": channel, "text": "Out"}); got["ok"] != true {
		t.Fatalf("an app says it where Slack reads: %v", got)
	}
	ok(t, call(t, here, member, "conversations.join", map[string]string{"channel": channel}), "join here")
	// The line has to stand before anything there is heard of.
	until(t, "the app's connection", func() bool {
		service.web.bridges.mu.Lock()
		defer service.web.bridges.mu.Unlock()
		return len(service.web.bridges.joined) == 1
	})
	time.Sleep(500 * time.Millisecond)

	history := func(routes http.Handler, channel string) []map[string]any {
		found := []map[string]any{}
		for _, one := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
			if message := one.(map[string]any); message["subtype"] == nil || message["subtype"] == "bot_message" || message["subtype"] == "file_share" {
				found = append(found, message)
			}
		}
		return found
	}
	says := func(routes http.Handler, channel, text string) map[string]any {
		t.Helper()
		var found map[string]any
		until(t, text, func() bool {
			for _, one := range history(routes, channel) {
				if said, _ := one["text"].(string); strings.Contains(said, text) {
					found = one
				}
			}
			return found != nil
		})
		return found
	}

	// From here to there: under its writer's name, whom it names by name.
	first := ok(t, call(t, here, member, "chat.postMessage", map[string]string{"channel": channel, "text": "from here"}), "post here")["ts"].(string)
	sent := says(there, plans, "from here")
	if sent["username"] != "Mo Member" || sent["bot_id"] == nil {
		t.Fatalf("the message there: %v", sent)
	}
	// From there to here, as its writer, answering it.
	ok(t, call(t, there, member, "chat.postMessage", map[string]string{"channel": plans, "text": "hello <@" + thereIDs[admin] + ">"}), "post there")
	came := says(here, channel, "hello")
	if came["bot_id"] != nil || !strings.HasPrefix(came["text"].(string), "hello <@") {
		t.Fatalf("the message here: %v", came)
	}
	ok(t, call(t, there, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "an answer", "thread_ts": sent["ts"].(string)}), "answer there")
	until(t, "the answer", func() bool {
		replies := ok(t, call(t, here, admin, "conversations.replies", map[string]string{"channel": channel, "ts": first}), "replies")["messages"].([]any)
		return len(replies) == 2 && replies[1].(map[string]any)["text"] == "an answer"
	})

	// Changes and reactions, both ways.
	ok(t, call(t, here, member, "chat.update", map[string]string{"channel": channel, "ts": first, "text": "from here, better"}), "change here")
	says(there, plans, "from here, better")
	ok(t, call(t, here, member, "reactions.add", map[string]string{"channel": channel, "timestamp": first, "name": "tada"}), "react here")
	ok(t, call(t, there, member, "reactions.add", map[string]string{"channel": plans, "timestamp": sent["ts"].(string), "name": "eyes"}), "react there")
	for _, at := range []struct {
		routes  http.Handler
		channel string
	}{{here, channel}, {there, plans}} {
		until(t, "the reactions", func() bool {
			reactions, _ := says(at.routes, at.channel, "from here")["reactions"].([]any)
			return len(reactions) == 2
		})
	}

	// A file from here opens there.
	const picture = "not much of a picture"
	place := ok(t, call(t, here, member, "files.getUploadURLExternal", map[string]string{"filename": "notes.txt", "length": strconv.Itoa(len(picture))}), "a place for a file")
	if status, _, _ := raw(t, here, http.MethodPost, place["upload_url"].(string), picture); status != http.StatusOK {
		t.Fatalf("upload: %d", status)
	}
	ok(t, call(t, here, member, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + place["file_id"].(string) + `"}]`, "channel_id": channel, "initial_comment": "a file"}), "share here")
	says(there, plans, "a file")

	// What is taken back in one goes in the other, and nothing came twice.
	ok(t, call(t, here, member, "chat.delete", map[string]string{"channel": channel, "ts": first}), "delete here")
	until(t, "its deletion", func() bool {
		for _, one := range history(there, plans) {
			if said, _ := one["text"].(string); strings.Contains(said, "from here") {
				return false
			}
		}
		return true
	})
	// A deletion while Slack can't take it stays written down, and goes once
	// it can.
	later := ok(t, call(t, here, member, "chat.postMessage", map[string]string{"channel": channel, "text": "deleted while down"}), "post here again")["ts"].(string)
	says(there, plans, "deleted while down")
	refusing.Store(true)
	ok(t, call(t, here, member, "chat.delete", map[string]string{"channel": channel, "ts": later}), "delete while down")
	until(t, "the deletion written down", func() bool {
		for _, line := range service.web.bridges.lines {
			if kept, err := service.Data().OutgoingTo(t.Context(), line.target(), 10); err == nil && len(kept) > 0 && kept[0].Tries > 0 {
				return true
			}
		}
		return false
	})
	refusing.Store(false)
	until(t, "the deletion once Slack takes it", func() bool {
		for _, one := range history(there, plans) {
			if said, _ := one["text"].(string); strings.Contains(said, "deleted while down") {
				return false
			}
		}
		return true
	})
	// The two left of those said here and there, and the app's.
	if here, there := len(history(here, channel)), len(history(there, plans)); here != 3 || there != 3 {
		t.Fatalf("%d messages here and %d there, not the 3 that are left", here, there)
	}
	if kept := ok(t, call(t, here, admin, "bridges.info", nil), "info"); kept["trouble"] != "" || strings.Contains(strings.ToLower(manifestText(kept)), "xoxb-") {
		t.Fatalf("the connection: %v", kept)
	}
	ok(t, call(t, here, admin, "bridges.remove", map[string]string{"id": added["id"].(string)}), "remove")
	ok(t, call(t, here, admin, "bridges.disconnect", nil), "disconnect")
}

// manifestText is anything as the JSON a method takes.
func manifestText(value any) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
