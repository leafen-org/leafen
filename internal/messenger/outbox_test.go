package messenger

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
)

// What is put in the outbox, however much at once, is all written down,
// in its order.
func TestOutboxKeepsAll(t *testing.T) {
	_, service, _ := listServer(t)
	box := service.web.outbox
	// Written as it is put, nothing left in memory: a server stopped right
	// then still sends it.
	box.put("test", map[string]string{"n": "first"})
	if kept, err := service.Data().OutgoingTo(t.Context(), "test", 2); err != nil || len(kept) != 1 {
		t.Fatalf("put not written at once: %v %v", kept, err)
	}
	var done sync.WaitGroup
	for side := range 4 {
		done.Go(func() {
			for at := range 1250 {
				box.put("test", map[string]string{"n": strconv.Itoa(side*1250 + at)})
			}
		})
	}
	done.Wait()
	kept, err := service.Data().OutgoingTo(t.Context(), "test", 6000)
	if err != nil || len(kept) != 5001 || kept[0].Job != `{"n":"first"}` {
		t.Fatalf("written down: %d %v", len(kept), err)
	}
	// Each one's own come in their order.
	last := map[int]int{}
	for _, one := range kept[1:] {
		n, _ := strconv.Atoi(strings.Trim(strings.TrimPrefix(one.Job, `{"n":`), `"}`))
		if n < last[n/1250] {
			t.Fatalf("out of order: %d after %d", n, last[n/1250])
		}
		last[n/1250] = n
	}
}

// The server's stop lets a request under way end, and what it put out with
// it be written, before the messenger is done; a live connection isn't
// waited for.
func TestShutdownWaitsForRequests(t *testing.T) {
	_, service, _ := listServer(t)
	if err := service.Shutdown(t.Context()); err != nil {
		t.Fatalf("nothing under way: %v", err)
	}
	release := make(chan struct{})
	under := service.counted(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-release
		service.web.outbox.put("test", map[string]string{"n": "last"})
	}))
	go under.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, Prefix+"api/chat.postMessage", nil))
	live := httptest.NewRequest(http.MethodGet, Prefix+"rtm", nil)
	live.Header.Set("Upgrade", "websocket")
	go service.counted(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { select {} })).ServeHTTP(httptest.NewRecorder(), live)
	until(t, "under way", func() bool { return service.inFlight.Load() == 1 })
	short, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := service.Shutdown(short); err == nil {
		t.Fatal("ended with a request under way")
	}
	close(release)
	if err := service.Shutdown(t.Context()); err != nil {
		t.Fatalf("once it ended: %v", err)
	}
	if kept, err := service.Data().OutgoingTo(t.Context(), "test", 10); err != nil || len(kept) != 1 {
		t.Fatalf("what it put out: %v %v", kept, err)
	}
}

// Where no app hears of something, nothing is written down for the apps;
// where one does, all of it reaches it, each once and in its order.
func TestOutboxOnlyForApps(t *testing.T) {
	routes, service, _ := listServer(t)
	const admin = "admin00000000001"
	channel := channelOf(t, routes, admin, "plans")
	said := func(n int) realtime.Event {
		return realtime.Event{"type": "message", "channel": channel, "channel_type": "channel", "user": "U0", "text": "n" + strconv.Itoa(n), "ts": strconv.Itoa(n)}
	}
	for n := range 50 {
		service.web.apps.hear(said(n))
		if kept, err := service.Data().OutgoingTo(t.Context(), appsHear, 1); err != nil || len(kept) != 0 {
			t.Fatalf("written down with no app to hear it: %v %v", kept, err)
		}
	}
	_, token, own := installedBot(t, routes, admin)
	bot := ok(t, asToken(t, routes, token, "auth.test", nil), "auth.test as the bot")["user_id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": bot}), "invite the bot")
	listening := connect(t, routes, own, func(map[string]any) any { return nil })
	const many = 40
	for n := range many {
		ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": "<@" + bot + "> n" + strconv.Itoa(n)}), "post")
	}
	for n := 0; n < many; {
		payload := listening.next(t, "events_api")
		event, _ := payload["event"].(map[string]any)
		text, _ := event["text"].(string)
		if event["type"] != "app_mention" {
			continue
		}
		if !strings.HasSuffix(text, " n"+strconv.Itoa(n)) {
			t.Fatalf("told %q where n%d was next", text, n)
		}
		n++
	}
	until(t, "all let go", func() bool {
		kept, err := service.Data().OutgoingTo(t.Context(), appsHear, 1)
		return err == nil && len(kept) == 0
	})
}
