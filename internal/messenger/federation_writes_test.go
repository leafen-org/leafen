package messenger

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// An invitation is used only once what it makes can be: a name taken here is
// said first, and the same link works under another; a second person of the
// same organization comes into the copy there is; shared again after it was
// cut, the same copy goes on.
func TestInvitationNotSpent(t *testing.T) {
	s := newSharing(t, "general-talk")
	before := s.post("Synthetic before")
	s.onB("conversations.create", map[string]string{"name": "general-talk"})
	link := s.invite("mo@b.test")
	if got := s.refusedOnB("conversations.acceptSharedInvite", map[string]string{"link": link}); got != "name_taken" {
		t.Fatalf("a name taken here: %v", got)
	}
	if people := s.onA("conversations.members", map[string]string{"channel": s.channel})["members"].([]any); len(people) != 1 {
		t.Fatalf("let in before they could come: %v", people)
	}
	if got := s.onB("conversations.acceptSharedInvite", map[string]string{"link": link, "channel_name": "talk-with-a"}); got["channel_id"] != s.channel {
		t.Fatalf("under another name: %v", got)
	}
	if s.found(true, before) == nil {
		t.Fatal("not there as it opened")
	}
	// One more of B's.
	second := s.invite("ada@b.test")
	if got := ok(t, callAt(t, s.atB, lineAdmin, "ada@b.test", "conversations.acceptSharedInvite", map[string]string{"link": second}), "a second person"); got["channel_id"] != s.channel {
		t.Fatalf("the second person's: %v", got)
	}
	ts := ok(t, callAt(t, s.atB, lineAdmin, "ada@b.test", "chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic from the second"}), "the second posts")["ts"].(string)
	if s.found(false, ts) == nil {
		t.Fatal("the second's message isn't on A")
	}
	// Cut, and shared again.
	s.onA("admin.conversations.disconnectShared", map[string]string{"channel_id": s.channel})
	eventually(t, "the copy put away", func() bool {
		return s.onB("conversations.info", map[string]string{"channel": s.channel})["channel"].(map[string]any)["is_archived"] == true
	})
	between := s.post("Synthetic while cut")
	s.share()
	eventually(t, "what was said between", func() bool { return s.found(true, between) != nil })
	after := s.post("Synthetic once more")
	eventually(t, "what is said since", func() bool { return s.found(true, after) != nil })
	count := 0
	for _, one := range s.onB("conversations.list", map[string]string{"limit": "100"})["channels"].([]any) {
		if strings.HasPrefix(one.(map[string]any)["name"].(string), "talk-with") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("%d copies", count)
	}
}

// Everything said in a copy is said at its host: now or later, forwarded
// with its files, by whoever came into it here; what only this server could
// keep is refused rather than kept alone.
func TestCopySaysItThere(t *testing.T) {
	s := newSharing(t, "said-there")
	s.share()
	there := func(what, ts string) map[string]any {
		t.Helper()
		got := s.found(false, ts)
		if got == nil {
			t.Fatalf("%s isn't on A", what)
		}
		return got
	}
	s.onB("chat.scheduleMessage", map[string]string{"channel": s.channel, "text": "Synthetic, scheduled", "post_at": strconv.FormatInt(time.Now().Unix()+1, 10)})
	time.Sleep(1200 * time.Millisecond)
	s.b.web.sendDue(context.Background())
	latest := func(onB bool, text string) string {
		call := s.onA
		if onB {
			call = s.onB
		}
		for _, one := range call("conversations.history", map[string]string{"channel": s.channel, "limit": "20"})["messages"].([]any) {
			if message := one.(map[string]any); message["text"] == text {
				return message["ts"].(string)
			}
		}
		return ""
	}
	eventually(t, "the scheduled message on both", func() bool {
		return latest(false, "Synthetic, scheduled") != "" && latest(false, "Synthetic, scheduled") == latest(true, "Synthetic, scheduled")
	})
	eventually(t, "it waits no more", func() bool { return len(s.onB("chat.scheduledMessages.list", nil)["scheduled_messages"].([]any)) == 0 })
	// A message with a file, forwarded from a channel of B's own.
	own := s.onB("conversations.create", map[string]string{"name": "b-own"})["channel"].(map[string]any)["id"].(string)
	upload := s.onB("files.getUploadURLExternal", map[string]string{"filename": "own.txt", "length": "9"})
	address := upload["upload_url"].(string)
	if strings.HasPrefix(address, "/") {
		address = strings.TrimSuffix(s.atB, "/messenger") + address
	}
	if answered, err := http.Post(address, "text/plain", strings.NewReader("synthetic")); err != nil || answered.StatusCode != http.StatusOK {
		t.Fatalf("upload: %v %v", answered, err)
	}
	s.onB("files.completeUploadExternal", map[string]string{"files": `[{"id":"` + upload["file_id"].(string) + `"}]`, "channel_id": own, "initial_comment": "Synthetic with a file"})
	original := s.onB("conversations.history", map[string]string{"channel": own})["messages"].([]any)[0].(map[string]any)["ts"].(string)
	shared := s.onB("chat.shareMessage", map[string]string{"channel": own, "timestamp": original, "share_channel": s.channel, "text": "Synthetic, look at this"})["ts"].(string)
	got := there("the forwarded message", shared)
	cards, _ := got["attachments"].([]any)
	files, _ := got["files"].([]any)
	if len(cards) != 1 || cards[0].(map[string]any)["text"] != "Synthetic with a file" || len(files) != 1 {
		t.Fatalf("forwarded on A: %v", got)
	}
	if cards[0].(map[string]any)["files"].([]any)[0].(map[string]any)["id"] != files[0].(map[string]any)["id"] {
		t.Fatalf("its card names another file: %v", got)
	}
	if there("a /me", s.onB("chat.meMessage", map[string]string{"channel": s.channel, "text": "Synthetic waves"})["ts"].(string))["subtype"] != "me_message" {
		t.Fatal("a /me isn't one on A")
	}
	// Someone of B's added to the copy is in the channel, and may write.
	third := ok(t, callAt(t, s.atB, lineThird, "tess@b.test", "auth.test", nil), "who")["user_id"].(string)
	s.onB("conversations.invite", map[string]string{"channel": s.channel, "users": third})
	there("one added there", ok(t, callAt(t, s.atB, lineThird, "tess@b.test", "chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic from one added"}), "third posts")["ts"].(string))
	if people := s.onA("conversations.members", map[string]string{"channel": s.channel})["members"].([]any); len(people) != 3 {
		t.Fatalf("people on A: %v", people)
	}
	lines := 0
	eventually(t, "the line of who came on B", func() bool {
		lines = 0
		for _, one := range s.onB("conversations.history", map[string]string{"channel": s.channel, "limit": "50"})["messages"].([]any) {
			if message := one.(map[string]any); message["subtype"] == "channel_join" && message["user"] == third {
				lines++
			}
		}
		return lines > 0
	})
	if lines != 1 {
		t.Fatalf("%d lines of who came", lines)
	}
	ok(t, callAt(t, s.atB, lineThird, "tess@b.test", "conversations.leave", map[string]string{"channel": s.channel}), "leave")
	eventually(t, "gone on A too", func() bool {
		return len(s.onA("conversations.members", map[string]string{"channel": s.channel})["members"].([]any)) == 2
	})
	// Its topic and pins are the channel's on both.
	s.onB("conversations.setTopic", map[string]string{"channel": s.channel, "topic": "Synthetic topic"})
	for _, at := range []bool{false, true} {
		eventually(t, "the topic", func() bool {
			call := s.onA
			if at {
				call = s.onB
			}
			return call("conversations.info", map[string]string{"channel": s.channel})["channel"].(map[string]any)["topic"].(map[string]any)["value"] == "Synthetic topic"
		})
	}
	s.onB("pins.add", map[string]string{"channel": s.channel, "timestamp": shared})
	if pins := s.onA("pins.list", map[string]string{"channel": s.channel})["items"].([]any); len(pins) != 1 {
		t.Fatalf("pins on A: %v", pins)
	}
	eventually(t, "the pin on B", func() bool {
		return len(s.onB("pins.list", map[string]string{"channel": s.channel})["items"].([]any)) == 1
	})
	// This server's Slackbot says nothing in another's channel.
	if got := s.refusedOnB("reminders.add", map[string]string{"channel": s.channel, "text": "Synthetic", "time": strconv.FormatInt(time.Now().Unix()+60, 10)}); got != "channel_kept_elsewhere" {
		t.Fatalf("a reminder in the copy: %v", got)
	}
}

// An invitation limited to posting brings in who was invited alone.
func TestLimitedSharing(t *testing.T) {
	s := newSharing(t, "limited")
	link := s.onA("conversations.inviteShared", map[string]string{"channel": s.channel, "emails": "mo@b.test"})["url"].(string)
	s.onB("conversations.acceptSharedInvite", map[string]string{"link": link})
	third := ok(t, callAt(t, s.atB, lineThird, "tess@b.test", "auth.test", nil), "who")["user_id"].(string)
	if got := s.refusedOnB("conversations.invite", map[string]string{"channel": s.channel, "users": third}); got != "restricted_action" {
		t.Fatalf("one more: %v", got)
	}
	if got := callAt(t, s.atB, lineThird, "tess@b.test", "conversations.join", map[string]string{"channel": s.channel}); got["error"] != "restricted_action" {
		t.Fatalf("joining it: %v", got)
	}
	if people := s.onB("conversations.members", map[string]string{"channel": s.channel})["members"].([]any); len(people) != 2 {
		t.Fatalf("in the copy all the same: %v", people)
	}
}

// What comes into a copy is heard of there as any message is: one calling on
// someone, a direct message — and nobody hears of their own.
func TestCopyNotifies(t *testing.T) {
	s := newSharing(t, "heard")
	s.share()
	kinds := func(who, email string) []string {
		found := []string{}
		items, _ := ok(t, callAt(t, s.atB, who, email, "activity.feed", nil), "activity")["items"].([]any)
		for _, one := range items {
			item := one.(map[string]any)
			kind, _ := item["type"].(string)
			if inner, ok := item["item"].(map[string]any); ok && kind == "" {
				kind, _ = inner["type"].(string)
			}
			found = append(found, kind)
		}
		return found
	}
	mo := s.onB("auth.test", nil)["user_id"].(string)
	before := len(kinds(lineMember, "mo@b.test"))
	s.post("Synthetic for <@" + mo + ">")
	eventually(t, "the mention heard of", func() bool { return len(kinds(lineMember, "mo@b.test")) == before+1 })
	s.onB("chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic to myself <@" + mo + ">"})
	time.Sleep(300 * time.Millisecond)
	if got := kinds(lineMember, "mo@b.test"); len(got) != before+1 {
		t.Fatalf("one's own heard of: %v", got)
	}
}

// A copy's own rules look over what is said in it before it goes, and the
// host's what comes: each server's rules hold for its people and its channel.
func TestRulesAcross(t *testing.T) {
	s := newSharing(t, "ruled")
	s.share()
	onB := func(method string, args map[string]string) map[string]any {
		return ok(t, callAt(t, s.atB, lineAdmin, "ada@b.test", method, args), method)
	}
	onB("admin.dlp.rules.set", map[string]string{"name": "Secrets", "action": "tombstone", "conditions": `{"words":["zzsecret"]}`})
	if got := s.refusedOnB("chat.postMessage", map[string]string{"channel": s.channel, "text": "the zzsecret goes"}); got != "message_caught" {
		t.Fatalf("a secret sent: %v", got)
	}
	if alerts := onB("admin.dlp.alerts.list", nil)["alerts"].([]any); len(alerts) != 1 || alerts[0].(map[string]any)["action"] != "alert" {
		t.Fatalf("its alert: %v", alerts)
	}
	ts := s.onB("chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic, plain"})["ts"].(string)
	if got := s.refusedOnB("chat.update", map[string]string{"channel": s.channel, "ts": ts, "text": "now the zzsecret"}); got != "message_caught" {
		t.Fatalf("a secret put in: %v", got)
	}
	for _, one := range s.onA("conversations.history", map[string]string{"channel": s.channel})["messages"].([]any) {
		if strings.Contains(one.(map[string]any)["text"].(string), "zzsecret") {
			t.Fatalf("on A: %v", one)
		}
	}
	// A hides it by a rule of its own: hidden on both.
	s.onA("admin.dlp.rules.set", map[string]string{"name": "Plans", "action": "tombstone", "conditions": `{"words":["zzplan"]}`})
	hidden := s.onB("chat.postMessage", map[string]string{"channel": s.channel, "text": "the zzplan goes"})["ts"].(string)
	for _, onB := range []bool{false, true} {
		if got := s.found(onB, hidden); got == nil || got["text"] != "" || got["hidden_by"] != "dlp" {
			t.Fatalf("hidden by A (on B %v): %v", onB, got)
		}
	}
	// What the sharing server says past its own checks.
	ctx, data := context.Background(), s.b.Data()
	known, err := data.TrustedServers(ctx)
	if err != nil || len(known) != 1 {
		t.Fatal(known, err)
	}
	mo := map[string]any{"id": s.onB("auth.test", nil)["user_id"], "name": "Mo"}
	asked := func(op string, job map[string]any) string {
		job["channel"], job["user"] = s.channel, mo
		if _, err := s.b.web.federate(ctx, data, known[0].Address, op, job); err != nil {
			return err.Error()
		}
		return ""
	}
	if got := asked("message.post", map[string]any{"text": strings.Repeat("x", maxText+1)}); !strings.Contains(got, "msg_too_long") {
		t.Fatalf("too long: %q", got)
	}
	if got := asked("message.update", map[string]any{"ts": ts, "text": " "}); !strings.Contains(got, "no_text") {
		t.Fatalf("an empty change: %q", got)
	}
	if got := asked("message.post", map[string]any{"text": "x", "attachments": []map[string]any{{"is_share": true, "text": "y", "files": []map[string]any{{"id": "FNOTMINE"}}, "title_link": "javascript:x"}}}); got != "" {
		t.Fatalf("a card: %q", got)
	}
	s.onA("admin.conversations.setConversationPrefs", map[string]string{"channel_id": s.channel, "prefs": `{"who_can_post":"type:admin"}`})
	if got := s.refusedOnB("chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic in a read-only one"}); got != "restricted_action_thread_only_channel" {
		t.Fatalf("a channel some may post in: %v", got)
	}
}
