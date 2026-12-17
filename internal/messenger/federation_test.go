package messenger

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

// twoServers are two messengers on addresses of their own, each reaching
// the other.
func twoServers(t *testing.T) (a, b *Service, atA, atB string) {
	t.Helper()
	routesA, serviceA := serverWith(t)
	routesB, serviceB := serverWith(t)
	listenA, listenB := httptest.NewServer(routesA), httptest.NewServer(routesB)
	t.Cleanup(listenA.Close)
	t.Cleanup(listenB.Close)
	for _, one := range []*Service{serviceA, serviceB} {
		one.web.appClient = newAppClient(func(netip.Addr) bool { return true })
		one.web.tailnetClient = one.web.appClient
		filesFor(one)
	}
	// Each learns its own address as requests name it.
	for _, at := range []string{listenA.URL, listenB.URL} {
		response, err := http.Get(at + "/messenger/.well-known/leafen-messenger")
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
	}
	return serviceA, serviceB, listenA.URL + "/messenger", listenB.URL + "/messenger"
}

// callAt calls a server at its own address as someone with an email, so it
// names itself as other servers reach it.
func callAt(t *testing.T, at, who, email, method string, args map[string]string) map[string]any {
	t.Helper()
	form := url.Values{}
	for name, value := range args {
		form.Set(name, value)
	}
	request, _ := http.NewRequest(http.MethodPost, at+"/api/"+method, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("X-Test-Account", who)
	request.Header.Set("X-Test-Email", email)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	answer := map[string]any{}
	if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	return answer
}

// A channel shared with another Leafen server: invited by email, the link
// accepted on the other server makes the channel there by its own ID, with
// its people and messages; the one who accepted is a member on its host.
func TestConnectInvite(t *testing.T) {
	_, _, atA, atB := twoServers(t)
	const admin, member = "admin00000000001", "member0000000002"
	for _, at := range []string{atA, atB} {
		ok(t, callAt(t, at, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		for _, who := range []string{admin, member} {
			ok(t, callAt(t, at, who, who+"@x.test", "team.info", nil), "team.info")
		}
	}
	channel := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.create", map[string]string{"name": "partners"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, callAt(t, atA, admin, "ada@a.test", "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic welcome"}), "post")
	if got := callAt(t, atA, admin, "ada@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "a,b"}); got["error"] != "too_many_emails" {
		t.Fatalf("two at once: %v", got)
	}
	invited := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test"}), "invite")
	link := invited["url"].(string)
	if !strings.HasPrefix(link, atA+"/connect/") {
		t.Fatalf("the link: %v", invited)
	}
	if got := callAt(t, atB, member, "someone@else.test", "conversations.acceptSharedInvite", map[string]string{"link": link}); got["error"] != "email_does_not_match" {
		t.Fatalf("another's email: %v", got)
	}
	taken := ok(t, callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": link}), "accept")
	if taken["channel_id"] != channel || taken["implicit_approval"] != true {
		t.Fatalf("accepted: %v", taken)
	}
	// Taken again by the same person, it is the same channel; nobody else's.
	if got := ok(t, callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": link}), "again"); got["channel_id"] != channel {
		t.Fatalf("taken twice: %v", got)
	}
	if got := callAt(t, atB, admin, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": link}); got["error"] != "invite_used" {
		t.Fatalf("taken by another: %v", got)
	}
	there := ok(t, callAt(t, atB, member, "mo@b.test", "conversations.history", map[string]string{"channel": channel}), "history on B")["messages"].([]any)
	if len(there) == 0 || there[len(there)-1].(map[string]any)["text"] == nil {
		t.Fatalf("the channel on B: %v", there)
	}
	found := false
	for _, one := range there {
		found = found || one.(map[string]any)["text"] == "Synthetic welcome"
	}
	if !found {
		t.Fatalf("its message on B: %v", there)
	}
	members := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.members", map[string]string{"channel": channel}), "members on A")["members"].([]any)
	if len(members) != 2 {
		t.Fatalf("its people on A: %v", members)
	}
}

// sharedPair is a channel of A shared with B's member through an accepted
// invitation: A's and B's addresses, and the channel.
func sharedPair(t *testing.T) (atA, atB, channel string) {
	t.Helper()
	_, _, atA, atB = twoServers(t)
	const admin, member = "admin00000000001", "member0000000002"
	for _, at := range []string{atA, atB} {
		ok(t, callAt(t, at, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		for _, who := range []string{admin, member} {
			ok(t, callAt(t, at, who, who+"@x.test", "team.info", nil), "team.info")
		}
	}
	channel = ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.create", map[string]string{"name": "partners"}), "create")["channel"].(map[string]any)["id"].(string)
	link := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test"}), "invite")["url"].(string)
	ok(t, callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": link}), "accept")
	return atA, atB, channel
}

// eventually waits a moment for what another server is sent.
func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for range 100 {
		if done() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("never: %s", what)
}

// What happens in a shared channel on its host reaches the other server's
// copy: a message, its change, a reaction, its deletion.
func TestSharedChannelFromHost(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	history := func() []any {
		return ok(t, callAt(t, atB, member, "mo@b.test", "conversations.history", map[string]string{"channel": channel}), "history on B")["messages"].([]any)
	}
	find := func(ts string) map[string]any {
		for _, one := range history() {
			if message := one.(map[string]any); message["ts"] == ts {
				return message
			}
		}
		return nil
	}
	for _, at := range [][3]string{{atA, admin, "ada@a.test"}, {atB, member, "mo@b.test"}} {
		if info := ok(t, callAt(t, at[0], at[1], at[2], "conversations.info", map[string]string{"channel": channel}), "info")["channel"].(map[string]any); info["is_ext_shared"] != true {
			t.Fatalf("not marked shared at %s: %v", at[0], info)
		}
	}
	ts := ok(t, callAt(t, atA, admin, "ada@a.test", "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic from the host"}), "post")["ts"].(string)
	eventually(t, "the message on B", func() bool { return find(ts) != nil })
	if got := find(ts); got["text"] != "Synthetic from the host" || got["user"] == nil {
		t.Fatalf("on B: %v", got)
	}
	ok(t, callAt(t, atA, admin, "ada@a.test", "chat.update", map[string]string{"channel": channel, "ts": ts, "text": "Synthetic, changed"}), "change")
	eventually(t, "the change on B", func() bool { return find(ts)["text"] == "Synthetic, changed" })
	ok(t, callAt(t, atA, admin, "ada@a.test", "reactions.add", map[string]string{"channel": channel, "timestamp": ts, "name": "eyes"}), "react")
	eventually(t, "the reaction on B", func() bool { return find(ts)["reactions"] != nil })
	ok(t, callAt(t, atA, admin, "ada@a.test", "chat.delete", map[string]string{"channel": channel, "ts": ts}), "delete")
	eventually(t, "the deletion on B", func() bool { return find(ts) == nil })
	// One of A's who comes later is named on B, and marked external there.
	const third = "third00000000003"
	ok(t, callAt(t, atA, third, "tess@a.test", "team.info", nil), "third")
	ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.invite", map[string]string{"channel": channel,
		"users": ok(t, callAt(t, atA, third, "tess@a.test", "auth.test", nil), "who")["user_id"].(string)}), "invite third")
	later := ok(t, callAt(t, atA, third, "tess@a.test", "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic hello from Tess"}), "third posts")["ts"].(string)
	eventually(t, "Tess's message on B", func() bool { return find(later) != nil })
	named := map[string]any{}
	for _, one := range ok(t, callAt(t, atB, member, "mo@b.test", "users.list", map[string]string{"include_external": "true"}), "users on B")["members"].([]any) {
		if person := one.(map[string]any); person["id"] == find(later)["user"] {
			named = person
		}
	}
	if named["real_name"] != "Tess Third" || named["is_external"] != true {
		t.Fatalf("Tess on B: %v", named)
	}
}

// A copy's person writes through the host: their message is the host's, by
// their name, and comes back to the copy once; their change, reaction and
// deletion too.
func TestSharedChannelFromCopy(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	historyAt := func(at, who, email string) []any {
		return ok(t, callAt(t, at, who, email, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any)
	}
	find := func(list []any, ts string) map[string]any {
		for _, one := range list {
			if message := one.(map[string]any); message["ts"] == ts {
				return message
			}
		}
		return nil
	}
	posted := ok(t, callAt(t, atB, member, "mo@b.test", "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic from the copy"}), "post on B")
	ts := posted["ts"].(string)
	if find(historyAt(atB, member, "mo@b.test"), ts) == nil {
		t.Fatalf("not on B at once")
	}
	// Both servers' test people have the same IDs: B's member is another ID
	// on A, and theirs again on B.
	onA := find(historyAt(atA, admin, "ada@a.test"), ts)
	if onA == nil || onA["text"] != "Synthetic from the copy" || onA["user"] == nil {
		t.Fatalf("on A: %v / %v", onA, posted)
	}
	time.Sleep(300 * time.Millisecond)
	count := 0
	for _, one := range historyAt(atB, member, "mo@b.test") {
		if message := one.(map[string]any); message["ts"] == ts {
			count++
			if message["user"] != posted["message"].(map[string]any)["user"] {
				t.Fatalf("on B by another: %v", message)
			}
		}
	}
	if count != 1 {
		t.Fatalf("on B %d times", count)
	}
	ok(t, callAt(t, atB, member, "mo@b.test", "chat.update", map[string]string{"channel": channel, "ts": ts, "text": "Synthetic, changed on B"}), "change on B")
	if got := find(historyAt(atA, admin, "ada@a.test"), ts); got["text"] != "Synthetic, changed on B" {
		t.Fatalf("the change on A: %v", got)
	}
	eventually(t, "the change back on B", func() bool { return find(historyAt(atB, member, "mo@b.test"), ts)["text"] == "Synthetic, changed on B" })
	ok(t, callAt(t, atB, member, "mo@b.test", "reactions.add", map[string]string{"channel": channel, "timestamp": ts, "name": "tada"}), "react on B")
	eventually(t, "the reaction on B", func() bool { return find(historyAt(atB, member, "mo@b.test"), ts)["reactions"] != nil })
	if got := find(historyAt(atA, admin, "ada@a.test"), ts); got["reactions"] == nil {
		t.Fatalf("the reaction on A: %v", got)
	}
	if got := callAt(t, atB, member, "mo@b.test", "chat.update", map[string]string{"channel": channel, "ts": ts, "text": ""}); got["ok"] == true {
		t.Fatalf("an empty change: %v", got)
	}
	ok(t, callAt(t, atB, member, "mo@b.test", "chat.delete", map[string]string{"channel": channel, "ts": ts}), "delete on B")
	if find(historyAt(atA, admin, "ada@a.test"), ts) != nil {
		t.Fatalf("still on A")
	}
	eventually(t, "gone on B", func() bool { return find(historyAt(atB, member, "mo@b.test"), ts) == nil })
}

// With its administrators approving shared channels, an accepted invitation
// waits: the other server's copy is empty until approval fills it; one
// declined has its copy archived.
func TestSharedChannelApproval(t *testing.T) {
	_, _, atA, atB := twoServers(t)
	const admin, member = "admin00000000001", "member0000000002"
	for _, at := range []string{atA, atB} {
		ok(t, callAt(t, at, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		for _, who := range []string{admin, member} {
			ok(t, callAt(t, at, who, who+"@x.test", "team.info", nil), "team.info")
		}
	}
	ok(t, callAt(t, atA, admin, "ada@a.test", "admin.settings.set", map[string]string{"settings": `{"slack_connect_approval_required":true}`}), "settings")
	share := func(name string) (string, string) {
		channel := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.create", map[string]string{"name": name}), "create")["channel"].(map[string]any)["id"].(string)
		ok(t, callAt(t, atA, admin, "ada@a.test", "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic before approval"}), "post")
		invited := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test"}), "invite")
		taken := ok(t, callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": invited["url"].(string)}), "accept")
		if taken["implicit_approval"] != false {
			t.Fatalf("approved at once: %v", taken)
		}
		return channel, invited["invite_id"].(string)
	}
	channel, invite := share("approved-one")
	if got := ok(t, callAt(t, atB, member, "mo@b.test", "conversations.history", map[string]string{"channel": channel}), "empty")["messages"].([]any); len(got) != 0 {
		t.Fatalf("filled before approval: %v", got)
	}
	pending := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.listConnectInvites", nil), "list")["invites"].([]any)
	if len(pending) == 0 || pending[0].(map[string]any)["acceptances"].([]any)[0].(map[string]any)["approval_status"] != "pending_approval" {
		t.Fatalf("pending: %v", pending)
	}
	if got := callAt(t, atA, member, "mo@a.test", "conversations.approveSharedInvite", map[string]string{"invite_id": invite}); got["ok"] == true {
		t.Fatalf("a member approved: %v", got)
	}
	ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.approveSharedInvite", map[string]string{"invite_id": invite}), "approve")
	eventually(t, "the copy filled", func() bool {
		return len(ok(t, callAt(t, atB, member, "mo@b.test", "conversations.history", map[string]string{"channel": channel}), "filled")["messages"].([]any)) > 0
	})
	other, declined := share("declined-one")
	ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.declineSharedInvite", map[string]string{"invite_id": declined}), "decline")
	eventually(t, "the copy archived", func() bool {
		return ok(t, callAt(t, atB, member, "mo@b.test", "conversations.info", map[string]string{"channel": other}), "info")["channel"].(map[string]any)["is_archived"] == true
	})
}

// Starting a private channel over for another organization's person alone
// makes the new one, and they are let into that one: their server is sent
// nothing of what was said before, and an invitation to the old one that was
// still waiting lets nobody in once it is archived.
func TestStartedOverForAnotherOrganization(t *testing.T) {
	_, _, atA, atB := twoServers(t)
	const admin, member = "admin00000000001", "member0000000002"
	for _, at := range []string{atA, atB} {
		ok(t, callAt(t, at, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		ok(t, callAt(t, at, member, "mo@b.test", "team.info", nil), "team.info")
	}
	onA := func(method string, args map[string]string) map[string]any {
		return callAt(t, atA, admin, "ada@a.test", method, args)
	}
	old := ok(t, onA("conversations.create", map[string]string{"name": "hush", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, onA("chat.postMessage", map[string]string{"channel": old, "text": "Synthetic secret"}), "post")
	waiting := ok(t, onA("conversations.inviteShared", map[string]string{"channel": old, "emails": "mo@b.test"}), "an invitation to the old one")["url"].(string)
	fresh := ok(t, onA("conversations.startOver", map[string]string{"channel": old, "users": ""}), "start over")["channel"].(map[string]any)["id"].(string)
	if got := onA("conversations.inviteShared", map[string]string{"channel": old, "emails": "mo@b.test"}); got["error"] != "channel_archived" {
		t.Fatalf("an invitation to the archived one: %v", got)
	}
	if got := callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": waiting}); got["error"] != "is_archived" {
		t.Fatalf("the waiting invitation to the old one: %v", got)
	}
	ok(t, onA("chat.postMessage", map[string]string{"channel": fresh, "text": "Synthetic hello"}), "post in the new one")
	link := ok(t, onA("conversations.inviteShared", map[string]string{"channel": fresh, "emails": "mo@b.test"}), "invite")["url"].(string)
	ok(t, callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": link}), "accept")
	said := func() string {
		answer := callAt(t, atB, member, "mo@b.test", "conversations.history", map[string]string{"channel": fresh})
		return asJSON(t, answer["messages"])
	}
	eventually(t, "the new one's words on B", func() bool { return strings.Contains(said(), "Synthetic hello") })
	if strings.Contains(said(), "Synthetic secret") {
		t.Fatalf("B was sent what was said before: %s", said())
	}
}

// The organizations a server shares with: listed, found by email, and cut
// from a channel — the other server's copy archived, its people out.
func TestSharedChannelDisconnect(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	teams := ok(t, callAt(t, atA, admin, "ada@a.test", "team.externalTeams.list", nil), "teams")["organizations"].([]any)
	if len(teams) != 1 || teams[0].(map[string]any)["public_channel_count"].(float64) != 1 || teams[0].(map[string]any)["connection_status"] != "CONNECTED" {
		t.Fatalf("teams: %v", teams)
	}
	if found := ok(t, callAt(t, atA, admin, "ada@a.test", "users.discoverableContacts.lookup", map[string]string{"email": "MO@b.test"}), "lookup"); found["is_discoverable"] != true {
		t.Fatalf("lookup: %v", found)
	}
	if got := callAt(t, atB, admin, "ada@b.test", "admin.conversations.disconnectShared", map[string]string{"channel_id": channel}); got["error"] != "cannot_kick_home_team" {
		t.Fatalf("the copy's server cutting: %v", got)
	}
	ok(t, callAt(t, atA, admin, "ada@a.test", "admin.conversations.disconnectShared", map[string]string{"channel_id": channel}), "disconnect")
	eventually(t, "the copy archived", func() bool {
		return ok(t, callAt(t, atB, member, "mo@b.test", "conversations.info", map[string]string{"channel": channel}), "info")["channel"].(map[string]any)["is_archived"] == true
	})
	if members := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.members", map[string]string{"channel": channel}), "members")["members"].([]any); len(members) != 1 {
		t.Fatalf("still in on A: %v", members)
	}
	if got := callAt(t, atA, admin, "ada@a.test", "admin.conversations.disconnectShared", map[string]string{"channel_id": channel}); got["error"] != "no_teams_to_disconnect" {
		t.Fatalf("cut twice: %v", got)
	}
}

// With invitations looked at first, a member's waits without a link; the
// administrator approves it and the member has its link, which the other
// server takes; one denied never goes.
func TestInviteRequests(t *testing.T) {
	_, _, atA, atB := twoServers(t)
	const admin, member = "admin00000000001", "member0000000002"
	for _, at := range []string{atA, atB} {
		ok(t, callAt(t, at, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		for _, who := range []string{admin, member} {
			ok(t, callAt(t, at, who, who+"@x.test", "team.info", nil), "team.info")
		}
	}
	ok(t, callAt(t, atA, admin, "ada@a.test", "admin.settings.set", map[string]string{"settings": `{"slack_connect_invite_requests":true}`}), "settings")
	channel := ok(t, callAt(t, atA, member, "mo@a.test", "conversations.create", map[string]string{"name": "vendors"}), "create")["channel"].(map[string]any)["id"].(string)
	asked := ok(t, callAt(t, atA, member, "mo@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test"}), "invite")
	if asked["requested"] != true || asked["url"] != nil {
		t.Fatalf("a member's invitation: %v", asked)
	}
	requests := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.requestSharedInvite.list", nil), "requests")["invite_requests"].([]any)
	if len(requests) != 1 || requests[0].(map[string]any)["recipient_email"] != "mo@b.test" {
		t.Fatalf("requests: %v", requests)
	}
	ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.requestSharedInvite.approve", map[string]string{"invite_id": asked["invite_id"].(string)}), "approve")
	if got := callAt(t, atA, admin, "ada@a.test", "conversations.requestSharedInvite.approve", map[string]string{"invite_id": asked["invite_id"].(string)}); got["error"] != "invite_already_approved" {
		t.Fatalf("approved twice: %v", got)
	}
	mine := ok(t, callAt(t, atA, member, "mo@a.test", "conversations.listConnectInvites", nil), "mine")["invites"].([]any)
	link, _ := mine[0].(map[string]any)["invite"].(map[string]any)["link"].(string)
	if !strings.Contains(link, "/connect/") {
		t.Fatalf("the member's invitations: %v", mine)
	}
	ok(t, callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": link}), "accept")
	other := ok(t, callAt(t, atA, member, "mo@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "tess@b.test"}), "another")
	ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.requestSharedInvite.deny", map[string]string{"invite_id": other["invite_id"].(string)}), "deny")
	denied := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.requestSharedInvite.list", map[string]string{"include_denied": "true"}), "denied")["invite_requests"].([]any)
	if len(denied) != 1 || denied[0].(map[string]any)["date_denied"] == nil {
		t.Fatalf("denied: %v", denied)
	}
}

// Replies in a shared channel's thread go both ways, in their thread.
func TestSharedChannelThreads(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	parent := ok(t, callAt(t, atA, admin, "ada@a.test", "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic question"}), "parent")["ts"].(string)
	replies := func(at, who, email string) []any {
		answer := callAt(t, at, who, email, "conversations.replies", map[string]string{"channel": channel, "ts": parent})
		list, _ := answer["messages"].([]any)
		return list
	}
	eventually(t, "the parent on B", func() bool { return len(replies(atB, member, "mo@b.test")) == 1 })
	ok(t, callAt(t, atB, member, "mo@b.test", "chat.postMessage", map[string]string{"channel": channel, "thread_ts": parent, "text": "Synthetic answer from B"}), "reply on B")
	if got := replies(atA, admin, "ada@a.test"); len(got) != 2 || got[1].(map[string]any)["text"] != "Synthetic answer from B" {
		t.Fatalf("the thread on A: %v", got)
	}
	ok(t, callAt(t, atA, admin, "ada@a.test", "chat.postMessage", map[string]string{"channel": channel, "thread_ts": parent, "text": "Synthetic thanks from A"}), "reply on A")
	eventually(t, "both replies on B", func() bool { return len(replies(atB, member, "mo@b.test")) == 3 })
}

// Someone of an organization already connected is invited by name: their
// server lists the invitation for them, and they accept it by its ID.
func TestInviteByName(t *testing.T) {
	atA, atB, _ := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	remote := ""
	for _, one := range ok(t, callAt(t, atA, admin, "ada@a.test", "users.list", map[string]string{"include_external": "true"}), "users on A")["members"].([]any) {
		if person := one.(map[string]any); person["is_external"] == true {
			remote = person["id"].(string)
		}
	}
	if remote == "" {
		t.Fatalf("no one external on A")
	}
	second := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.create", map[string]string{"name": "second-project"}), "create")["channel"].(map[string]any)["id"].(string)
	invited := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.inviteShared", map[string]string{"channel": second, "user_ids": remote}), "invite by name")
	if invited["url"] != nil {
		t.Fatalf("a link for one by name: %v", invited)
	}
	var waiting map[string]any
	eventually(t, "the invitation on B", func() bool {
		for _, one := range ok(t, callAt(t, atB, member, "mo@b.test", "conversations.listConnectInvites", nil), "invites on B")["invites"].([]any) {
			if invite := one.(map[string]any); invite["direction"] == "incoming" {
				waiting = invite
			}
		}
		return waiting != nil
	})
	id := waiting["invite"].(map[string]any)["id"].(string)
	taken := ok(t, callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"invite_id": id}), "accept by ID")
	if taken["channel_id"] != second {
		t.Fatalf("taken: %v", taken)
	}
	if got := callAt(t, atB, admin, "ada@b.test", "conversations.acceptSharedInvite", map[string]string{"invite_id": id}); got["error"] != "invite_not_found" {
		t.Fatalf("another taking it: %v", got)
	}
}

// A file shared in a shared channel on its host is on the copy too, and
// its bytes come from the host when opened there.
func TestSharedChannelFiles(t *testing.T) {
	atA, atB, channel := sharedPair(t)
	const admin, member = "admin00000000001", "member0000000002"
	origin := func(at string) string { return strings.TrimSuffix(at, "/messenger") }
	got := ok(t, callAt(t, atA, admin, "ada@a.test", "files.getUploadURLExternal", map[string]string{"filename": "plan.txt", "length": "14"}), "url")
	address := got["upload_url"].(string)
	if strings.HasPrefix(address, "/") {
		address = origin(atA) + address
	}
	response, err := http.Post(address, "text/plain", strings.NewReader("synthetic plan"))
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("upload: %v %v", response, err)
	}
	response.Body.Close()
	ok(t, callAt(t, atA, admin, "ada@a.test", "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + got["file_id"].(string) + `"}]`, "channel_id": channel}), "share")
	var link string
	eventually(t, "the file on B", func() bool {
		for _, one := range ok(t, callAt(t, atB, member, "mo@b.test", "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
			if files, _ := one.(map[string]any)["files"].([]any); len(files) > 0 {
				link, _ = files[0].(map[string]any)["url_private"].(string)
			}
		}
		return link != ""
	})
	if strings.HasPrefix(link, "/") {
		link = origin(atB) + link
	}
	opened, err := http.Get(link)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Body.Close()
	body, _ := io.ReadAll(opened.Body)
	if opened.StatusCode != http.StatusOK || string(body) != "synthetic plan" {
		t.Fatalf("opened on B: %d %q", opened.StatusCode, body)
	}
	// B's person shares a file: it goes to A, and comes back as A's.
	fromB := ok(t, callAt(t, atB, member, "mo@b.test", "files.getUploadURLExternal", map[string]string{"filename": "reply.txt", "length": "13"}), "url on B")
	address = fromB["upload_url"].(string)
	if strings.HasPrefix(address, "/") {
		address = origin(atB) + address
	}
	response, err = http.Post(address, "text/plain", strings.NewReader("synthetic rep"))
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("upload on B: %v %v", response, err)
	}
	response.Body.Close()
	ok(t, callAt(t, atB, member, "mo@b.test", "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + fromB["file_id"].(string) + `"}]`, "channel_id": channel,
		"initial_comment": "Synthetic reply file"}), "share on B")
	names := func(at, who, email string) []string {
		found := []string{}
		for _, one := range ok(t, callAt(t, at, who, email, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
			if files, _ := one.(map[string]any)["files"].([]any); len(files) > 0 {
				found = append(found, files[0].(map[string]any)["name"].(string))
			}
		}
		return found
	}
	if got := names(atA, admin, "ada@a.test"); len(got) != 2 {
		t.Fatalf("files on A: %v", got)
	}
	eventually(t, "B's file back on B", func() bool { return len(names(atB, member, "mo@b.test")) == 2 })
}
