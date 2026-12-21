package messenger

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// A connected server speaks for its own people and its own channel: what
// it says someone here said, changed, reacted or joined is not theirs unless
// this server sent it there for them, and what is another server's — an
// organization, a canvas — stays that one's.
func TestHostSpeaksForItsOwn(t *testing.T) {
	serviceA, serviceB, atA, atB := twoServers(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	for _, at := range []string{atA, atB} {
		ok(t, callAt(t, at, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		for _, who := range []string{member, third} {
			ok(t, callAt(t, at, who, who+"@b.test", "team.info", nil), "team.info")
		}
	}
	onB := func(who, method string, args map[string]string) map[string]any {
		return callAt(t, atB, who, map[string]string{admin: "ada@a.test", member: "mo@b.test"}[who], method, args)
	}
	channel := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.create", map[string]string{"name": "shared-plans"}), "create")["channel"].(map[string]any)["id"].(string)
	link := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test"}), "invite")["url"].(string)
	ok(t, onB(member, "conversations.acceptSharedInvite", map[string]string{"link": link}), "accept")
	boss := ok(t, onB(admin, "auth.test", nil), "who")["user_id"].(string)
	mo := ok(t, onB(member, "auth.test", nil), "who")["user_id"].(string)
	// A says things of its own making to B, as its sender would.
	tell := func(op string, job map[string]any) error {
		t.Helper()
		_, err := serviceA.web.federate(t.Context(), serviceA.Data(), atB, op, job)
		return err
	}
	event := func(event map[string]any, yours ...string) {
		t.Helper()
		if err := tell("channel.event", map[string]any{"channel": channel, "event": event, "names": map[string]string{boss: "The boss"}, "yours": yours}); err != nil {
			t.Fatalf("%v: %v", event["type"], err)
		}
	}
	history := func() []any {
		return ok(t, onB(member, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any)
	}
	message := func(ts string) map[string]any {
		for _, one := range history() {
			if one := one.(map[string]any); one["ts"] == ts {
				return one
			}
		}
		return nil
	}
	const first, second = "1900000000.000100", "1900000000.000200"
	event(map[string]any{"type": "message", "channel": channel, "user": boss, "text": "Synthetic: I resign", "ts": first}, boss)
	if got := message(first); got == nil || got["user"] == boss || got["user"] == nil {
		t.Fatalf("what the host says the boss here said: %v", got)
	}
	event(map[string]any{"type": "member_joined_channel", "channel": channel, "user": boss}, boss)
	if members := asJSON(t, ok(t, onB(member, "conversations.members", map[string]string{"channel": channel}), "members")["members"]); strings.Contains(members, boss) {
		t.Fatalf("the host brought someone here in: %s", members)
	}
	mine := ok(t, onB(member, "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic, mine"}), "post")["ts"].(string)
	if got := message(mine); got["user"] != mo {
		t.Fatalf("one's own message: %v", got)
	}
	event(map[string]any{"type": "message", "subtype": "message_changed", "channel": channel, "message": map[string]any{"ts": mine, "user": mo, "text": "Synthetic, theirs"}}, mo)
	if got := message(mine); got["text"] != "Synthetic, mine" {
		t.Fatalf("the host changed what someone here said: %v", got)
	}
	ok(t, onB(member, "chat.update", map[string]string{"channel": channel, "ts": mine, "text": "Synthetic, mine again"}), "change")
	eventually(t, "one's own change", func() bool { return message(mine)["text"] == "Synthetic, mine again" })

	// A reaction said to be elsewhere is told of this channel alone, and is
	// not someone's here.
	event(map[string]any{"type": "reaction_added", "user": mo, "reaction": "tada", "item": map[string]any{"type": "message", "channel": "COTHER00001", "ts": mine}}, mo)
	if got := asJSON(t, message(mine)["reactions"]); strings.Contains(got, mo) {
		t.Fatalf("the host reacted as someone here: %s", got)
	}

	// IDs and names of no such form, and what is another server's.
	long := "U" + strings.Repeat("A", 10_000)
	event(map[string]any{"type": "message", "channel": channel, "user": long, "text": "Synthetic, by a long name", "ts": second})
	if got := message(second); got == nil || strings.Contains(asJSON(t, got), "AAAAAAAAAA") {
		t.Fatalf("an ID of ten thousand letters: %.200v", got)
	}
	third3 := store.RemoteServer{ID: "S" + strings.Repeat("C", 20), Name: "Third", Address: "http://third.test/messenger", Trust: "trusted", CreatedAt: 1}
	if err := serviceB.Data().Write(t.Context(), func(w *store.Writer) error {
		if err := w.KnowServer(third3); err != nil {
			return err
		}
		if err := w.KnowTeam("TTHIRD00001", third3.ID, "Third company", serviceB.web.now()); err != nil {
			return err
		}
		return w.KeepRemoteCanvas("FTHIRD00001", third3.ID)
	}); err != nil {
		t.Fatal(err)
	}
	if err := tell("dm.open", map[string]any{"channel": "DTAKEN00001", "user": mo, "from": map[string]any{"id": "UTHEIRS0001", "name": "Synthetic"},
		"team": map[string]any{"id": "TTHIRD00001", "name": "Mine now"}}); err == nil {
		t.Fatal("a server took a third one's organization")
	}
	event(map[string]any{"type": "conversation_tabs_changed", "channel": channel, "tabs": []any{map[string]any{"data": map[string]any{"file_id": "FTHIRD00001"}}}})
	if keeper, err := serviceB.Data().RemoteCanvas(t.Context(), "FTHIRD00001"); err != nil || keeper != third3.ID {
		t.Fatalf("a third server's canvas is kept by %s: %v", keeper, err)
	}

	// Nobody is made of the IDs a server asks with.
	people := func() int {
		return len(ok(t, callAt(t, atA, admin, "ada@a.test", "users.list", nil), "users")["members"].([]any))
	}
	before := people()
	for _, id := range []string{"UNEVER00001", "UNEVER00002", "UNEVER00003"} {
		if _, err := serviceB.web.federate(t.Context(), serviceB.Data(), atA, "message.post", map[string]any{"channel": channel, "text": "x", "user": map[string]any{"id": id, "name": "Nobody"}}); err == nil {
			t.Fatalf("%s, in no channel, posted", id)
		}
	}
	if after := people(); after != before {
		t.Fatalf("%d people on A, %d before strangers asked", after, before)
	}
}

// An organization an administrator cut off is cut off: its people open no
// direct messages here, invite nobody, ask for nobody, and nothing more of
// the channels it keeps comes in — until an invitation is sent or taken
// anew.
func TestCutOffStaysCutOff(t *testing.T) {
	serviceA, serviceB, atA, atB := twoServers(t)
	const admin, member = "admin00000000001", "member0000000002"
	for _, at := range []string{atA, atB} {
		ok(t, callAt(t, at, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		ok(t, callAt(t, at, member, "mo@b.test", "team.info", nil), "team.info")
	}
	onA := func(method string, args map[string]string) map[string]any {
		return callAt(t, atA, admin, "ada@a.test", method, args)
	}
	onB := func(who, method string, args map[string]string) map[string]any {
		return callAt(t, atB, who, map[string]string{admin: "ada@a.test", member: "mo@b.test"}[who], method, args)
	}
	share := func(name string) string {
		channel := ok(t, onA("conversations.create", map[string]string{"name": name}), "create")["channel"].(map[string]any)["id"].(string)
		link := ok(t, onA("conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test"}), "invite")["url"].(string)
		ok(t, onB(member, "conversations.acceptSharedInvite", map[string]string{"link": link}), "accept")
		return channel
	}
	channel := share("shared-plans")
	teams := ok(t, onB(admin, "team.externalTeams.list", nil), "teams")["organizations"].([]any)
	team := teams[0].(map[string]any)["team_id"].(string)
	ok(t, onB(admin, "team.externalTeams.disconnect", map[string]string{"target_team": team}), "cut off")

	mo := ok(t, onB(member, "auth.test", nil), "who")["user_id"].(string)
	for op, job := range map[string]map[string]any{
		"dm.open": {"channel": "DNEW0000001", "user": mo, "from": map[string]any{"id": "UTHEIRS0001", "name": "Synthetic"}, "team": map[string]any{"id": team, "name": "Team"}},
		"invite.direct": {"invite_id": "Iabc12345", "secret": "abc", "user": mo, "channel": map[string]any{"id": "CNEW0000001", "name": "again"},
			"inviting_team": map[string]any{"id": team, "name": "Team"}, "inviting_user": map[string]any{"id": "UTHEIRS0001", "name": "Synthetic"}},
		"people.lookup":  {"email": "mo@b.test"},
		"people.profile": {"user": mo},
		"channel.event":  {"channel": channel, "event": map[string]any{"type": "message", "channel": channel, "user": "UTHEIRS0001", "text": "Synthetic, after", "ts": "1900000000.000100"}},
	} {
		if answer, err := serviceA.web.federate(t.Context(), serviceA.Data(), atB, op, job); err == nil || answer["error"] != "not_connected" {
			t.Errorf("%s of one cut off: %v %v", op, answer, err)
		}
	}
	if known, err := serviceB.Data().RemoteServerByID(t.Context(), serverOf(t, serviceA)); err != nil || known.Connected() {
		t.Fatalf("connected again by its own asking: %v %v", known, err)
	}
	// Its host sends nothing more, and has their people out.
	eventually(t, "the channel shared no more", func() bool {
		pk, err := serviceA.Data().ConversationPK(t.Context(), channel)
		if err != nil {
			t.Fatal(err)
		}
		servers, err := serviceA.Data().SharedServers(t.Context(), pk)
		return err == nil && len(servers) == 0
	})
	// An invitation made since connects it again.
	later := func() time.Time { return time.Now().Add(5 * time.Second) }
	serviceA.web.now, serviceB.web.now = later, later
	again := share("shared-again")
	if known, err := serviceB.Data().RemoteServerByID(t.Context(), serverOf(t, serviceA)); err != nil || !known.Connected() {
		t.Fatalf("not connected once an invitation was taken: %v %v", known, err)
	}
	posted := ok(t, onA("chat.postMessage", map[string]string{"channel": again, "text": "Synthetic, connected again"}), "post")["ts"].(string)
	eventually(t, "its words on B", func() bool {
		return strings.Contains(asJSON(t, onB(member, "conversations.history", map[string]string{"channel": again})["messages"]), posted)
	})
}

// serverOf is a server's ID as others know it.
func serverOf(t *testing.T, service *Service) string {
	t.Helper()
	tag := httptest.NewRecorder()
	service.web.serveIdentity(tag, httptest.NewRequest(http.MethodGet, "/messenger/.well-known/leafen-messenger", nil))
	var told struct {
		Fingerprint string `json:"fingerprint"`
	}
	if err := json.Unmarshal(tag.Body.Bytes(), &told); err != nil {
		t.Fatal(err)
	}
	return "S" + strings.ToUpper(told.Fingerprint)
}

// A canvas passed to its host goes to the address its host is known by,
// through the same door as every request to it.
func TestCanvasPassAddress(t *testing.T) {
	_, service := serverWith(t)
	service.web.seenOrigin.Store("https://here.test")
	var asked []string
	service.web.appClient = newAppClient(func(address netip.Addr) bool {
		asked = append(asked, address.String())
		return false
	})
	service.web.tailnetClient = service.web.appClient
	host := store.RemoteServer{ID: "S" + strings.Repeat("A", 20), Name: "Host", Address: "http://127.0.0.2:9/messenger", Trust: "trusted", CreatedAt: 1}
	if err := service.Data().Write(t.Context(), func(w *store.Writer) error { return w.KnowServer(host) }); err != nil {
		t.Fatal(err)
	}
	me := caller{data: service.Data()}
	if _, err := service.web.canvases.passThrough(me, host, map[string]any{"url": "ws://127.0.0.1:1/admin/restart?x=", "room": "r/../..", "ticket": "t"}); err == nil {
		t.Fatal("a room that is no canvas's ID was taken")
	}
	answer, err := service.web.canvases.passThrough(me, host, map[string]any{"url": "ws://127.0.0.1:1/admin/restart?x=", "room": "F0000000001", "ticket": "t"})
	if err != nil {
		t.Fatal(err)
	}
	pass, found := service.web.canvases.takePass(answer["ticket"].(string), "F0000000001")
	if !found || pass.upstream != "ws://127.0.0.2:9/messenger/canvases/F0000000001?ticket=t" {
		t.Fatalf("where it goes: %v", pass.upstream)
	}
	if _, _, err := service.web.dialerTo(t.Context(), service.Data(), host.Address).DialContext(t.Context(), pass.upstream, nil); err == nil || len(asked) == 0 || asked[0] != "127.0.0.2" {
		t.Fatalf("an address within: %v, asked of %v", err, asked)
	}
}
