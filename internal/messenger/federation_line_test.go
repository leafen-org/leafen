package messenger

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// sharing is two servers and a channel of A's, which B's people are invited
// to.
type sharing struct {
	t          *testing.T
	a, b       *Service
	atA, atB   string
	channel    string
	adaA, ada  string
	mo, second string
}

const (
	lineAdmin  = "admin00000000001"
	lineMember = "member0000000002"
	lineThird  = "third00000000003"
)

func newSharing(t *testing.T, name string) *sharing {
	t.Helper()
	s := &sharing{t: t}
	s.a, s.b, s.atA, s.atB = twoServers(t)
	for _, at := range []string{s.atA, s.atB} {
		ok(t, callAt(t, at, lineAdmin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		for _, who := range []string{lineAdmin, lineMember, lineThird} {
			ok(t, callAt(t, at, who, who+"@x.test", "team.info", nil), "team.info")
		}
	}
	s.channel = s.onA("conversations.create", map[string]string{"name": name})["channel"].(map[string]any)["id"].(string)
	return s
}

// onA calls A as its administrator, onB calls B as its member.
func (s *sharing) onA(method string, args map[string]string) map[string]any {
	s.t.Helper()
	return ok(s.t, callAt(s.t, s.atA, lineAdmin, "ada@a.test", method, args), method+" on A")
}

func (s *sharing) onB(method string, args map[string]string) map[string]any {
	s.t.Helper()
	return ok(s.t, callAt(s.t, s.atB, lineMember, "mo@b.test", method, args), method+" on B")
}

func (s *sharing) refusedOnB(method string, args map[string]string) any {
	s.t.Helper()
	return callAt(s.t, s.atB, lineMember, "mo@b.test", method, args)["error"]
}

func (s *sharing) post(text string) string {
	s.t.Helper()
	return s.onA("chat.postMessage", map[string]string{"channel": s.channel, "text": text})["ts"].(string)
}

func (s *sharing) invite(email string) string {
	s.t.Helper()
	return s.onA("conversations.inviteShared", map[string]string{"channel": s.channel, "emails": email, "external_limited": "false"})["url"].(string)
}

func (s *sharing) share() {
	s.t.Helper()
	s.onB("conversations.acceptSharedInvite", map[string]string{"link": s.invite("mo@b.test")})
}

// found is a message at one of the servers, by its time, nil for none.
func (s *sharing) found(onB bool, ts string) map[string]any {
	s.t.Helper()
	call := s.onA
	if onB {
		call = s.onB
	}
	for _, one := range call("conversations.history", map[string]string{"channel": s.channel, "latest": ts, "oldest": ts, "inclusive": "true", "limit": "5"})["messages"].([]any) {
		if message := one.(map[string]any); message["ts"] == ts {
			return message
		}
	}
	return nil
}

func (s *sharing) replies(onB bool, thread string) []any {
	at, who, email := s.atA, lineAdmin, "ada@a.test"
	if onB {
		at, who, email = s.atB, lineMember, "mo@b.test"
	}
	list, _ := callAt(s.t, at, who, email, "conversations.replies", map[string]string{"channel": s.channel, "ts": thread})["messages"].([]any)
	return list
}

func (s *sharing) waiting() int {
	kept, err := s.a.Data().OutgoingTargets(context.Background(), serverTarget)
	if err != nil {
		s.t.Fatal(err)
	}
	return len(kept)
}

// All that was said in a channel before it was shared is in its copy,
// threads and reactions with it, however much it is; and what its host tells
// of old messages never stands in the way of what comes after.
func TestCopyHasItAll(t *testing.T) {
	s := newSharing(t, "long-running")
	first := s.post("Synthetic first of many")
	s.onA("reactions.add", map[string]string{"channel": s.channel, "timestamp": first, "name": "eyes"})
	thread := s.post("Synthetic thread's first")
	s.onA("chat.postMessage", map[string]string{"channel": s.channel, "thread_ts": thread, "text": "Synthetic old answer"})
	s.onA("pins.add", map[string]string{"channel": s.channel, "timestamp": thread})
	for i := range 250 {
		s.post(fmt.Sprintf("Synthetic line %d %s", i, strings.Repeat("x", 20_000)))
	}
	s.share()
	eventually(t, "the first message on B", func() bool { return s.found(true, first) != nil })
	if got := s.found(true, first); got["text"] != "Synthetic first of many" || got["reactions"] == nil {
		t.Fatalf("the first on B: %v", got)
	}
	eventually(t, "the old thread on B", func() bool { return len(s.replies(true, thread)) == 2 })
	if got := s.replies(true, thread); got[0].(map[string]any)["text"] != "Synthetic thread's first" || got[0].(map[string]any)["reply_count"] != 1.0 {
		t.Fatalf("the old thread on B: %v", got)
	}
	if pins := s.onB("pins.list", map[string]string{"channel": s.channel})["items"].([]any); len(pins) != 1 {
		t.Fatalf("the pins on B: %v", pins)
	}
	// Nothing of before is unread there.
	for _, one := range s.onB("client.counts", nil)["channels"].([]any) {
		if counted := one.(map[string]any); counted["id"] == s.channel && counted["unread_count"] != 0.0 {
			t.Fatalf("unread on B: %v", counted)
		}
	}
	s.onA("chat.postMessage", map[string]string{"channel": s.channel, "thread_ts": thread, "text": "Synthetic new answer"})
	eventually(t, "the new answer on B", func() bool { return len(s.replies(true, thread)) == 3 })
	s.onA("reactions.add", map[string]string{"channel": s.channel, "timestamp": first, "name": "tada"})
	s.onA("chat.delete", map[string]string{"channel": s.channel, "ts": first})
	after := s.post("Synthetic after the old one went")
	eventually(t, "what came after on B", func() bool { return s.found(true, after) != nil && s.found(true, first) == nil })
}

// What a copy hasn't got is nothing it can't take: an event of an old
// message is done as far as it goes, an answer brings its thread's first
// message, and one thing refused is let go for the rest.
func TestCopyTakesWhatItLacks(t *testing.T) {
	s := newSharing(t, "lacking")
	old, thread := s.post("Synthetic old"), s.post("Synthetic old thread")
	s.share()
	ctx := context.Background()
	for _, ts := range []string{old, thread} {
		at, _ := store.ParseTS(ts)
		pk, err := s.b.Data().ConversationPK(ctx, s.channel)
		if err != nil {
			t.Fatal(err)
		}
		// As a copy keeping messages for less time has it.
		if err := s.b.Data().Write(ctx, func(writer *store.Writer) error {
			if err := writer.Delete(pk, at, time.Now()); err != nil {
				return err
			}
			return writer.ForgetTimes(pk, []int64{at})
		}); err != nil {
			t.Fatal(err)
		}
	}
	s.onA("reactions.add", map[string]string{"channel": s.channel, "timestamp": old, "name": "eyes"})
	s.onA("chat.delete", map[string]string{"channel": s.channel, "ts": old})
	s.onA("chat.postMessage", map[string]string{"channel": s.channel, "thread_ts": thread, "text": "Synthetic answer"})
	eventually(t, "the thread on B", func() bool { return len(s.replies(true, thread)) == 2 })
	if got := s.replies(true, thread)[0].(map[string]any); got["text"] != "Synthetic old thread" {
		t.Fatalf("the thread's first on B: %v", got)
	}
	servers, err := s.a.Data().OutgoingTargets(ctx, serverTarget)
	if err != nil {
		t.Fatal(err)
	}
	known, err := s.a.Data().TrustedServers(ctx)
	if err != nil || len(known) != 1 {
		t.Fatalf("known: %v %v %v", known, servers, err)
	}
	s.a.web.outbox.put(serverTarget+known[0].ID, map[string]any{"channel": "CNOSUCHCHANNEL", "event": map[string]any{"type": "message", "ts": "1.000001", "text": "x"}})
	after := s.post("Synthetic after one refused")
	eventually(t, "what came after on B", func() bool { return s.found(true, after) != nil })
}

// What waited to go as a server stopped goes once it starts, nothing new
// needed.
func TestSharedChannelResumes(t *testing.T) {
	s := newSharing(t, "resumed")
	s.share()
	known, err := s.a.Data().TrustedServers(context.Background())
	if err != nil || len(known) != 1 {
		t.Fatalf("known: %v %v", known, err)
	}
	eventually(t, "all sent", func() bool { return s.waiting() == 0 })
	// A sender of before is gone with the server it was of.
	s.a.web.federation = newFederation(s.a.web)
	s.a.web.outbox.put(serverTarget+known[0].ID, map[string]any{"channel": s.channel, "event": map[string]any{"type": "message", "ts": "1790000000.000100", "text": "Synthetic, waiting since"}})
	time.Sleep(200 * time.Millisecond)
	if s.found(true, "1790000000.000100") != nil {
		t.Fatal("sent by nobody")
	}
	s.a.web.federation.run()
	eventually(t, "what waited on B", func() bool { return s.found(true, "1790000000.000100") != nil })
}

// A message bigger than most goes, its change too, and the next after it;
// what is too big for one request is said to be.
func TestSharedChannelBig(t *testing.T) {
	s := newSharing(t, "big")
	s.share()
	blocks := func(letter string) string {
		one := `{"type":"section","text":{"type":"plain_text","text":"` + strings.Repeat(letter, 2900) + `"}}`
		return "[" + strings.TrimSuffix(strings.Repeat(one+",", 35), ",") + "]"
	}
	ts := s.onA("chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic big", "blocks": blocks("가")})["ts"].(string)
	eventually(t, "the big message on B", func() bool { got := s.found(true, ts); return got != nil && got["blocks"] != nil })
	s.onA("chat.update", map[string]string{"channel": s.channel, "ts": ts, "text": "Synthetic big, changed", "blocks": blocks("나")})
	after := s.post("Synthetic after the big one")
	eventually(t, "what came after on B", func() bool { return s.found(true, after) != nil })
	if got := s.found(true, ts); got["text"] != "Synthetic big, changed" || len(got["blocks"].([]any)) != 35 {
		t.Fatalf("the big message's change on B: %v", got["text"])
	}
	data := s.a.Data()
	known, _ := data.TrustedServers(context.Background())
	if _, err := s.a.web.federate(context.Background(), data, known[0].Address, "channel.event", map[string]any{"x": strings.Repeat("x", federationMost)}); err == nil || !strings.Contains(err.Error(), "too_large") {
		t.Fatalf("too large: %v", err)
	}
	request, err := s.a.web.signedRequest(context.Background(), data, http.MethodPost, known[0].Address, "hello", []byte(strings.Repeat("x", federationMost+1)))
	if err != nil {
		t.Fatal(err)
	}
	answered, err := http.DefaultClient.Do(request)
	if err != nil || answered.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("too large there: %v %v", answered, err)
	}
	answered.Body.Close()
}
