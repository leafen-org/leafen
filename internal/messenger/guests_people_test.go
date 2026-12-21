package messenger

import (
	"slices"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// TestGuestSeesThePeopleOfTheirConversations holds a guest to whom Slack's
// guests see: the people and apps of the channels and direct messages they
// are in, and whoever wrote in one — in the people list, a profile, presence,
// an address looked up —; a member who writes to them first is seen from
// then, and the direct message opens again. A guest calls no @everyone; a
// member adds no guest to a public channel, an administrator does; a guest
// deletes no message, a member their own and no bot's; an invitation to
// someone's address shows on their list and lets them join. A member sees
// everyone, as before.
func TestGuestSeesThePeopleOfTheirConversations(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans := channelOf(t, routes, admin, "plans")
	ok(t, call(t, routes, third, "conversations.join", map[string]string{"channel": plans}), "join")
	ok(t, call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": ids[third], "channel_ids": plans}), "a guest of some channels")

	seen := func(who string) []string {
		t.Helper()
		listed := []string{}
		for _, one := range ok(t, call(t, routes, who, "users.list", nil), "users.list")["members"].([]any) {
			listed = append(listed, one.(map[string]any)["id"].(string))
		}
		return listed
	}
	if got := seen(third); !slices.Contains(got, ids[admin]) || !slices.Contains(got, ids[third]) || slices.Contains(got, ids[member]) {
		t.Fatalf("whom a guest sees: %v", got)
	}
	if got := seen(member); !slices.Contains(got, ids[third]) || !slices.Contains(got, ids[admin]) {
		t.Fatalf("whom a member sees: %v", got)
	}
	for method, want := range map[string]string{"users.info": "user_not_visible", "users.profile.get": "user_not_found", "users.getPresence": "user_not_found"} {
		if got := call(t, routes, third, method, map[string]string{"user": ids[member]}); got["error"] != want {
			t.Fatalf("%s of one a guest doesn't see: %v", method, got)
		}
	}
	if got := call(t, routes, third, "conversations.open", map[string]string{"users": ids[member]}); got["error"] != "user_not_visible" {
		t.Fatalf("a guest writes first to one in no channel of theirs: %v", got)
	}
	// A member may write to any guest; then they see each other.
	direct := ok(t, call(t, routes, member, "conversations.open", map[string]string{"users": ids[third]}), "a member to a guest")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": direct, "text": "Hello"}), "write")
	if got := seen(third); !slices.Contains(got, ids[member]) {
		t.Fatalf("a guest doesn't see who wrote to them: %v", got)
	}
	ok(t, call(t, routes, third, "users.info", map[string]string{"user": ids[member]}), "their profile")
	ok(t, call(t, routes, third, "conversations.open", map[string]string{"users": ids[member]}), "the direct message again")

	// @everyone is no guest's — it goes as its words —; @channel is.
	if said := ok(t, call(t, routes, third, "chat.postMessage", map[string]string{"channel": plans, "text": "<!everyone> look"}), "@everyone")["message"].(map[string]any); said["text"] != "@everyone look" {
		t.Fatalf("a guest calls everyone: %v", said["text"])
	}
	ok(t, call(t, routes, third, "chat.postMessage", map[string]string{"channel": plans, "text": "<!channel> look"}), "@channel")

	// Into a public channel an administrator adds a guest, a member doesn't.
	open := channelOf(t, routes, member, "open-plans")
	if got := call(t, routes, member, "conversations.invite", map[string]string{"channel": open, "users": ids[third]}); got["error"] != "cant_invite" {
		t.Fatalf("a member adds a guest to a public channel: %v", got)
	}
	ok(t, call(t, routes, admin, "conversations.join", map[string]string{"channel": open}), "join")
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": open, "users": ids[third]}), "an administrator adds a guest")

	// Deleting, as Slack's account types have it: a guest none, their own
	// neither; a member their own and no bot's; an administrator a bot's.
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{
		"manifest": `{"display_information":{"name":"Notes"},"features":{"bot_user":{"display_name":"notes"}},"oauth_config":{"scopes":{"bot":["chat:write"]}}}`,
	}), "app")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	botUser := ok(t, asToken(t, routes, bot, "auth.test", nil), "the bot")["user_id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": botUser}), "the bot in")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	said := ok(t, asToken(t, routes, bot, "chat.postMessage", map[string]any{"channel": plans, "text": "Built"}), "the bot writes")["ts"].(string)
	if got := call(t, routes, member, "chat.delete", map[string]string{"channel": plans, "ts": said}); got["error"] != "cant_delete_message" {
		t.Fatalf("a member deletes a bot's message: %v", got)
	}
	ok(t, call(t, routes, admin, "chat.delete", map[string]string{"channel": plans, "ts": said}), "an administrator deletes a bot's message")
	own := ok(t, call(t, routes, third, "chat.postMessage", map[string]string{"channel": plans, "text": "Mine"}), "a guest writes")["ts"].(string)
	if got := call(t, routes, third, "chat.delete", map[string]string{"channel": plans, "ts": own}); got["error"] != "cant_delete_message" {
		t.Fatalf("a guest deletes their own message: %v", got)
	}
	mine := ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": plans, "text": "Mine"}), "a member writes")["ts"].(string)
	ok(t, call(t, routes, member, "chat.delete", map[string]string{"channel": plans, "ts": mine}), "a member deletes their own")
}

// TestInvitationShowsToItsAddress lets someone the server knows, invited by
// their address, find the workspace and join it as the invitation says,
// without its link — as Slack shows an invitation to someone signed in.
func TestInvitationShowsToItsAddress(t *testing.T) {
	routes, service := inviting(t)
	service.web.people.joinsByItself = service.web.checks.Administrator
	const admin, member = "admin00000000001", "member0000000002"
	team := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "create")["team"].(string)
	// The address the server knows the member by (inviting).
	const address = "membe@example.com"
	listed := func() map[string]any {
		t.Helper()
		return ok(t, call(t, routes, member, "workspaces.list", nil), "list")["teams"].([]any)[0].(map[string]any)
	}
	if one := listed(); one["can_join"] != false {
		t.Fatalf("one by invitation alone, uninvited: %v", one)
	}
	if got := call(t, routes, member, "workspaces.join", map[string]string{"team_id": team}); got["error"] != "restricted_action" {
		t.Fatalf("joined one by invitation alone, uninvited: %v", got)
	}
	// An invitation to their address, as users.invites.send keeps it where the server mails.
	by, _, err := service.Data().UserPK(t.Context(), ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["user_id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Data().Write(t.Context(), func(writer *store.Writer) error {
		return writer.KeepInvite(store.Invite{ID: "Iaddress01", Workspace: team, Email: address, Role: "member", Channels: []int64{}, InvitedBy: by,
			CreatedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Hour).Unix()})
	}); err != nil {
		t.Fatal(err)
	}
	if one := listed(); one["can_join"] != true {
		t.Fatalf("one an invitation to their address waits in: %v", one)
	}
	ok(t, call(t, routes, member, "workspaces.join", map[string]string{"team_id": team}), "join by the invitation")
	ok(t, call(t, routes, member, "conversations.list", nil), "in")
}
