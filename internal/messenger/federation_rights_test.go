package messenger

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// fileAt puts a file of someone's in a channel of one of the servers and
// answers its ID and its message's time.
func (s *sharing) fileAt(at, who, email, channel, name string) (string, string) {
	s.t.Helper()
	got := ok(s.t, callAt(s.t, at, who, email, "files.getUploadURLExternal", map[string]string{"filename": name, "length": "9"}), "upload url")
	address := got["upload_url"].(string)
	if strings.HasPrefix(address, "/") {
		address = strings.TrimSuffix(at, "/messenger") + address
	}
	if answered, err := http.Post(address, "text/plain", strings.NewReader("synthetic")); err != nil || answered.StatusCode != http.StatusOK {
		s.t.Fatalf("upload: %v %v", answered, err)
	}
	id := got["file_id"].(string)
	ok(s.t, callAt(s.t, at, who, email, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + id + `"}]`, "channel_id": channel, "initial_comment": "Synthetic with " + name}), "complete")
	return id, ok(s.t, callAt(s.t, at, who, email, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any)[0].(map[string]any)["ts"].(string)
}

// Naming a file in a card is no right to it: one its sender can't read goes
// nowhere with it — not into a conversation here, not to another server —,
// whoever wrote the card, an app, a link's preview or another server.
func TestCardsNameNoFileUnread(t *testing.T) {
	s := newSharing(t, "cards-outside")
	s.share()
	// A file of B's administrator, where B's member isn't.
	hush := ok(t, callAt(t, s.atB, lineAdmin, "ada@b.test", "conversations.create", map[string]string{"name": "hush", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	secret, _ := s.fileAt(s.atB, lineAdmin, "ada@b.test", hush, "secret.txt")
	if got := s.refusedOnB("files.info", map[string]string{"file": secret}); got != "file_not_found" {
		t.Fatalf("read by someone outside it: %v", got)
	}
	named := []map[string]any{{"id": secret, "name": "secret.txt"}}
	own := s.onB("conversations.create", map[string]string{"name": "b-own"})["channel"].(map[string]any)["id"].(string)
	pk, err := s.b.Data().ConversationPK(t.Context(), own)
	if err != nil {
		t.Fatal(err)
	}
	// unread says the file went nowhere: neither where the message stands on
	// B nor on A, where nothing of its name came.
	unread := func(what, channel, ts string) {
		t.Helper()
		for _, one := range s.onB("conversations.history", map[string]string{"channel": channel, "latest": ts, "oldest": ts, "inclusive": "true"})["messages"].([]any) {
			if message := one.(map[string]any); strings.Contains(asJSON(t, message), secret) || message["files"] != nil {
				t.Fatalf("%s, on B: %v", what, message)
			}
		}
		if got := s.refusedOnB("files.info", map[string]string{"file": secret}); got != "file_not_found" {
			t.Fatalf("%s gave it to its writer: %v", what, got)
		}
		if channel != s.channel {
			return
		}
		there := s.found(false, ts)
		if there == nil || strings.Contains(asJSON(t, there), "secret.txt") || there["files"] != nil {
			t.Fatalf("%s, on A: %v", what, there)
		}
	}
	// An app's card, its card's card naming it as a forwarded message would.
	cards, _ := json.Marshal([]map[string]any{{"text": "outer", "is_share": true, "files": named,
		"attachments": []map[string]any{{"text": "inner", "is_share": true, "files": named, "attachments": []map[string]any{{"text": "deeper", "files": named}}}}}})
	for _, channel := range []string{own, s.channel} {
		ts := s.onB("chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic card", "attachments": string(cards)})["ts"].(string)
		unread("an app's card", channel, ts)
	}
	// One that stands on a message already — whatever put it there — and is
	// forwarded, now or at its time.
	planted := func(where int64, channel string) string {
		ts := s.onB("chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic planted"})["ts"].(string)
		at, _ := store.ParseTS(ts)
		raw, _ := json.Marshal([]map[string]any{{"id": 1, "is_share": true, "is_msg_unfurl": true, "text": "a forwarded one", "files": named}})
		if err := s.b.Data().Write(t.Context(), func(w *store.Writer) error { return w.SetAttachments(where, at, string(raw)) }); err != nil {
			t.Fatal(err)
		}
		return ts
	}
	source := planted(pk, own)
	for _, channel := range []string{own, s.channel} {
		unread("one forwarded", channel, s.onB("chat.shareMessage", map[string]string{"channel": own, "timestamp": source, "share_channel": channel, "text": "Synthetic look"})["ts"].(string))
	}
	s.onB("chat.shareMessage", map[string]string{"channel": own, "timestamp": source, "share_channel": s.channel, "text": "Synthetic later", "post_at": strconv.FormatInt(time.Now().Unix()+1, 10)})
	time.Sleep(1200 * time.Millisecond)
	s.b.web.sendDue(t.Context())
	later := ""
	eventually(t, "the scheduled one", func() bool {
		for _, one := range s.onB("conversations.history", map[string]string{"channel": s.channel})["messages"].([]any) {
			if message := one.(map[string]any); message["text"] == "Synthetic later" {
				later = message["ts"].(string)
			}
		}
		return later != ""
	})
	unread("one forwarded at its time", s.channel, later)
	// Another server's card naming a file kept here: not even who reads it
	// takes it along.
	host, err := s.b.web.hostOf(t.Context(), s.b.Data(), func() int64 { pk, _ := s.b.Data().ConversationPK(t.Context(), s.channel); return pk }(), serverOf(t, s.a))
	if err != nil {
		t.Fatal(err)
	}
	theirs := []any{map[string]any{"text": "from A", "is_share": true, "files": []any{map[string]any{"id": secret, "name": "secret.txt"}, map[string]any{"id": "FTHEIRS00001", "name": "theirs.txt"}}}}
	if _, attachments, _ := host.dress(t.Context(), map[string]any{"attachments": theirs}); strings.Contains(attachments, secret) || !strings.Contains(attachments, "FTHEIRS00001") {
		t.Fatalf("another server's card: %s", attachments)
	}
	// What its sender reads goes along as ever: another's file where both are.
	plain, ts := s.fileAt(s.atB, lineMember, "mo@b.test", own, "plain.txt")
	shared := s.onB("chat.shareMessage", map[string]string{"channel": own, "timestamp": ts, "share_channel": s.channel, "text": "Synthetic, this one"})["ts"].(string)
	if there := s.found(false, shared); there == nil || len(there["files"].([]any)) != 1 || !strings.Contains(asJSON(t, there["attachments"]), "plain.txt") {
		t.Fatalf("one they read: %v", there)
	}
	if here := s.found(true, shared); !strings.Contains(asJSON(t, here["files"]), plain) {
		t.Fatalf("one they read, on B: %v", here)
	}
}

// A link's preview is an app's card too: what it says of files and of
// forwarded messages is left out.
func TestPreviewsNameNoFile(t *testing.T) {
	card := map[string]any{"title": "x", "is_share": true, "files": []any{map[string]any{"id": "F1"}}, "attachments": []any{map[string]any{"text": "y", "is_msg_unfurl": true, "message_blocks": []any{}, "files": []any{}}}}
	ownCard(card)
	if raw, _ := json.Marshal(card); string(raw) != `{"attachments":[{"text":"y"}],"title":"x"}` {
		t.Fatalf("left: %s", raw)
	}
}

// An organization cut off comes back by nothing sent before: not an
// invitation to a channel or to direct messages that was waiting, not one
// waiting on an approval, not one its own people kept; by one made since, it
// does.
func TestOldInvitationsConnectNothing(t *testing.T) {
	s := newSharing(t, "kept-apart")
	ahead := time.Duration(0)
	clock := func() time.Time { return time.Now().Add(ahead) }
	s.a.web.now, s.b.web.now = clock, clock
	connected := func(of *Service, who *Service) bool {
		t.Helper()
		known, err := of.Data().RemoteServerByID(t.Context(), serverOf(t, who))
		return err == nil && known.Connected()
	}
	cut := func(at string, email string) {
		t.Helper()
		ahead += 61 * time.Second
		for _, one := range ok(t, callAt(t, at, lineAdmin, email, "team.externalTeams.list", nil), "teams")["organizations"].([]any) {
			ok(t, callAt(t, at, lineAdmin, email, "team.externalTeams.disconnect", map[string]string{"target_team": one.(map[string]any)["team_id"].(string)}), "cut off")
		}
		ahead += 61 * time.Second
	}
	direct := func() string {
		return s.onA("conversations.inviteSharedDM", map[string]string{"email": "mo@b.test"})["url"].(string)
	}
	channel := func(name string) string {
		id := s.onA("conversations.create", map[string]string{"name": name})["channel"].(map[string]any)["id"].(string)
		return s.onA("conversations.inviteShared", map[string]string{"channel": id, "emails": "mo@b.test"})["url"].(string)
	}
	refused := func(what, link string) {
		t.Helper()
		if got := s.refusedOnB("conversations.acceptSharedInvite", map[string]string{"link": link}); got != "invite_before_cutoff" {
			t.Fatalf("%s: %v", what, got)
		}
	}
	s.share()
	old, oldDirect := channel("second"), direct()
	if !connected(s.a, s.b) {
		t.Fatal("not connected to begin with")
	}
	cut(s.atA, "ada@a.test")
	refused("an old invitation to a channel", old)
	refused("an old invitation to direct messages", oldDirect)
	// Asked for straight, without a look first.
	for _, link := range []string{old, oldDirect} {
		at, _ := url.Parse(link)
		asked := accepted{Invite: at.Path[strings.LastIndex(at.Path, "/")+1:], Secret: at.Query().Get("s")}
		asked.Team.ID, asked.Team.Name, asked.User.ID, asked.User.Name, asked.User.Email = "TNEWNAME001", "Another name", "UTHEIRS0001", "Synthetic", "mo@b.test"
		if answer, err := s.b.web.federate(t.Context(), s.b.Data(), s.atA, "invite.accept", asked); err == nil || answer["error"] != "invite_before_cutoff" {
			t.Fatalf("taken straight: %v %v", answer, err)
		}
	}
	if connected(s.a, s.b) {
		t.Fatal("connected again by an old invitation")
	}
	// One sent since connects them; the old ones stay of no use.
	s.onB("conversations.acceptSharedInvite", map[string]string{"link": channel("third")})
	if !connected(s.a, s.b) {
		t.Fatal("not connected by a new invitation")
	}
	refused("an old invitation, once connected again", old)
	s.onB("conversations.acceptSharedInvite", map[string]string{"link": direct()})

	// The side that takes them: cut off there, an old one is refused there.
	kept := channel("fourth")
	ahead += 61 * time.Second
	cut(s.atB, "ada@b.test")
	refused("an old invitation from one cut off here", kept)
	if connected(s.b, s.a) {
		t.Fatal("B connected again by an old invitation")
	}
	s.onB("conversations.acceptSharedInvite", map[string]string{"link": channel("fifth")})
	if !connected(s.b, s.a) {
		t.Fatal("B not connected by a new invitation")
	}

	// Waiting on an administrator's approval, it is connected only then; cut
	// off while it waits, nothing is left to approve.
	s.onA("admin.settings.set", map[string]string{"settings": `{"slack_connect_approval_required":true}`})
	cut(s.atA, "ada@a.test")
	waiting := func(name string) string {
		t.Helper()
		id := s.onA("conversations.create", map[string]string{"name": name})["channel"].(map[string]any)["id"].(string)
		invited := s.onA("conversations.inviteShared", map[string]string{"channel": id, "emails": "mo@b.test"})
		if got := s.onB("conversations.acceptSharedInvite", map[string]string{"link": invited["url"].(string)}); got["implicit_approval"] != false {
			t.Fatalf("approved at once: %v", got)
		}
		return invited["invite_id"].(string)
	}
	first := waiting("sixth")
	if connected(s.a, s.b) {
		t.Fatal("connected before an administrator approved")
	}
	s.onA("conversations.approveSharedInvite", map[string]string{"invite_id": first})
	if !connected(s.a, s.b) {
		t.Fatal("not connected once approved")
	}
	second := waiting("seventh")
	cut(s.atA, "ada@a.test")
	if got := callAt(t, s.atA, lineAdmin, "ada@a.test", "conversations.approveSharedInvite", map[string]string{"invite_id": second}); got["error"] != "approval_not_found" {
		t.Fatalf("approved after it was cut off: %v", got)
	}
	if connected(s.a, s.b) {
		t.Fatal("connected again by approving an old one")
	}
}
