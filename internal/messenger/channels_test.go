package messenger

import (
	"context"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// The maker of a channel manages it. A channel's people leave it (not the
// general one), rename it under the rule a new name follows, and set its
// topic and description, each change saying so in the channel with the Web
// API's fields; the general channel is renamed by admins alone.
func TestLeaveRenameTopicAndPurpose(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "auth.test", nil), "auth.test")
	made := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "conversations.create")
	plans := made["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "conversations.join")
	ids := map[string]string{}
	for _, who := range []string{admin, member} {
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
	}
	managers := ok(t, call(t, routes, member, "conversations.info", map[string]string{"channel": plans}), "conversations.info")
	if got := managers["channel"].(map[string]any)["channel_managers"].([]any); len(got) != 1 || got[0] != ids[admin] {
		t.Fatalf("the maker should manage the channel: %v", got)
	}
	general := ""
	for _, raw := range ok(t, call(t, routes, member, "conversations.list", nil), "conversations.list")["channels"].([]any) {
		if channel := raw.(map[string]any); channel["is_general"] == true {
			general = channel["id"].(string)
		}
	}

	if got := call(t, routes, member, "conversations.leave", map[string]string{"channel": general}); got["error"] != "cant_leave_general" {
		t.Fatalf("left the general channel: %v", got)
	}
	if got := call(t, routes, member, "conversations.rename", map[string]string{"channel": general, "name": "all"}); got["error"] != "not_authorized" {
		t.Fatalf("a member renamed the general channel: %v", got)
	}
	for name, refusal := range map[string]string{"Plans 2": "invalid_name_specials", "": "invalid_name_required"} {
		if got := call(t, routes, member, "conversations.rename", map[string]string{"channel": plans, "name": name}); got["error"] != refusal {
			t.Fatalf("rename to %q: %v", name, got)
		}
	}
	renamed := ok(t, call(t, routes, member, "conversations.rename", map[string]string{"channel": plans, "name": "계획"}), "conversations.rename")
	if renamed["channel"].(map[string]any)["name"] != "계획" {
		t.Fatalf("rename answered %v", renamed)
	}
	ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "taken"}), "conversations.create")
	if got := call(t, routes, member, "conversations.rename", map[string]string{"channel": plans, "name": "taken"}); got["error"] != "name_taken" {
		t.Fatalf("renamed to a taken name: %v", got)
	}
	long := ""
	for len(long) < 251 {
		long += "x"
	}
	if got := call(t, routes, member, "conversations.setTopic", map[string]string{"channel": plans, "topic": long}); got["error"] != "too_long" {
		t.Fatalf("a 251-letter topic: %v", got)
	}
	topic := ok(t, call(t, routes, member, "conversations.setTopic", map[string]string{"channel": plans, "topic": "Q1 plans"}), "conversations.setTopic")
	if topic["channel"].(map[string]any)["topic"].(map[string]any)["value"] != "Q1 plans" {
		t.Fatalf("setTopic answered %v", topic)
	}
	ok(t, call(t, routes, member, "conversations.setPurpose", map[string]string{"channel": plans, "purpose": "Where plans are made"}), "conversations.setPurpose")
	history := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}), "conversations.history")
	said := map[string]map[string]any{}
	for _, raw := range history["messages"].([]any) {
		message := raw.(map[string]any)
		said[message["subtype"].(string)] = message
	}
	if said["channel_name"]["old_name"] != "plans" || said["channel_name"]["name"] != "계획" ||
		said["channel_topic"]["topic"] != "Q1 plans" || said["channel_purpose"]["purpose"] != "Where plans are made" {
		t.Fatalf("the channel's lines: %v", said)
	}

	ok(t, call(t, routes, member, "conversations.leave", map[string]string{"channel": plans}), "conversations.leave")
	info := ok(t, call(t, routes, member, "conversations.info", map[string]string{"channel": plans}), "conversations.info")
	if info["channel"].(map[string]any)["is_member"] != false {
		t.Fatalf("still a member after leaving: %v", info)
	}
	if got := ok(t, call(t, routes, member, "conversations.leave", map[string]string{"channel": plans}), "conversations.leave"); got["not_in_channel"] != true {
		t.Fatalf("leaving again: %v", got)
	}
	if got := call(t, routes, member, "conversations.setTopic", map[string]string{"channel": plans, "topic": "x"}); got["error"] != "not_in_channel" {
		t.Fatalf("set a topic from outside: %v", got)
	}
}

// Two or more people make a group direct message, the same one each time
// they are asked for together, whoever asks; one person a direct message.
func TestGroupDirectMessages(t *testing.T) {
	routes := server(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ids := map[string]string{}
	for _, who := range []string{admin, member, third} {
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
		ok(t, call(t, routes, who, "team.info", nil), "team.info") // the first visit joins the workspace
	}
	group := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": ids[member] + "," + ids[third]}), "conversations.open")
	id := group["channel"].(map[string]any)["id"].(string)
	again := ok(t, call(t, routes, third, "conversations.open", map[string]string{"users": ids[admin] + "," + ids[member]}), "conversations.open")
	if again["channel"].(map[string]any)["id"] != id || again["already_open"] != true {
		t.Fatalf("the same three opened %v, then %v", group, again)
	}
	info := ok(t, call(t, routes, member, "conversations.info", map[string]string{"channel": id}), "conversations.info")
	if channel := info["channel"].(map[string]any); channel["num_members"] != nil {
		t.Fatalf("how many are in it, not asked: %v", info)
	}
	info = ok(t, call(t, routes, member, "conversations.info", map[string]string{"channel": id, "include_num_members": "true"}), "conversations.info")
	if channel := info["channel"].(map[string]any); channel["is_mpim"] != true || channel["num_members"] != float64(3) {
		t.Fatalf("the group's info: %v", info)
	}
	// The group carries its people, the asker first, in the list and its
	// info alike; a channel carries none.
	people := func(channel map[string]any) []string {
		var ids []string
		for _, one := range channel["members"].([]any) {
			ids = append(ids, one.(string))
		}
		sort.Strings(ids[1:])
		return ids
	}
	others := []string{ids[admin], ids[third]}
	sort.Strings(others)
	if got := people(info["channel"].(map[string]any)); strings.Join(got, ",") != ids[member]+","+strings.Join(others, ",") {
		t.Fatalf("the group's people in its info: %v", got)
	}
	listed := ok(t, call(t, routes, member, "conversations.list", map[string]string{"types": "public_channel,mpim"}), "conversations.list")
	var sawGroup bool
	for _, raw := range listed["channels"].([]any) {
		channel := raw.(map[string]any)
		if channel["id"] == id {
			sawGroup = true
			if got := people(channel); len(got) != 3 || got[0] != ids[member] {
				t.Fatalf("the group's people in the list: %v", got)
			}
		} else if _, has := channel["members"]; has {
			t.Fatalf("a channel carries its people: %v", channel)
		}
	}
	if !sawGroup {
		t.Fatalf("the group isn't listed: %v", listed)
	}
	direct := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": ids[member]}), "conversations.open")
	if direct["channel"].(map[string]any)["id"] == id {
		t.Fatalf("one person opened the group: %v", direct)
	}
	if got := call(t, routes, admin, "conversations.open", map[string]string{"users": ""}); got["error"] != "channel_not_found" {
		t.Fatalf("no one: %v", got)
	}
}

// The same people have one conversation, however many of them open it at the
// same moment: none of them is refused, and all are in the same one.
func TestOpenedAtOnce(t *testing.T) {
	routes := server(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ids := map[string]string{}
	for _, who := range []string{admin, member, third} {
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
		ok(t, call(t, routes, who, "team.info", nil), "team.info") // the first visit joins the workspace
	}
	for what, users := range map[string]string{"with oneself": ids[admin], "with one": ids[member], "with two": ids[member] + "," + ids[third]} {
		answers := make([]map[string]any, 8)
		var all sync.WaitGroup
		for at := range answers {
			all.Go(func() { answers[at] = call(t, routes, admin, "conversations.open", map[string]string{"users": users}) })
		}
		all.Wait()
		opened := map[string]bool{}
		for _, answer := range answers {
			opened[ok(t, answer, "conversations.open")["channel"].(map[string]any)["id"].(string)] = true
		}
		if len(opened) != 1 {
			t.Errorf("%s: %d conversations", what, len(opened))
		}
	}
}

// Someone coming into a channel leaves a line there that nobody has to read:
// the channel isn't unread for it, and what is written next counts alone.
func TestJoinLinesAreNothingUnread(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	talk := channelOf(t, routes, admin, "talk")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": talk}), "conversations.join")
	unread := func() float64 {
		for _, one := range ok(t, call(t, routes, admin, "client.counts", nil), "client.counts")["channels"].([]any) {
			if one := one.(map[string]any); one["id"] == talk {
				return one["unread_count"].(float64)
			}
		}
		return 0
	}
	if n := unread(); n != 0 {
		t.Fatalf("someone came: %v unread", n)
	}
	first := ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": talk, "text": "hello"}), "chat.postMessage")["ts"].(string)
	if n := unread(); n != 1 {
		t.Fatalf("a message after the line: %v unread", n)
	}
	// Marked unread from before the line on, the same.
	ok(t, call(t, routes, admin, "conversations.mark", map[string]string{"channel": talk, "ts": first}), "conversations.mark")
	if n := unread(); n != 0 {
		t.Fatalf("read: %v unread", n)
	}
	ok(t, call(t, routes, admin, "conversations.mark", map[string]string{"channel": talk, "ts": "1.000000"}), "conversations.mark")
	if n := unread(); n != 1 {
		t.Fatalf("marked unread from the start: %v unread", n)
	}
}

// Who may manage a channel's people — a workspace admin, or one of its
// channel managers — makes and unmakes channel managers of people in it
// and takes others out of it; a member who manages nothing may not.
func TestKickAndChannelManagers(t *testing.T) {
	routes := server(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ids := map[string]string{}
	for _, who := range []string{admin, member, third} {
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
		ok(t, call(t, routes, who, "team.info", nil), "team.info")
	}
	made := ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "plans"}), "conversations.create")
	plans := made["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, third, "conversations.join", map[string]string{"channel": plans}), "conversations.join")
	ok(t, call(t, routes, admin, "conversations.join", map[string]string{"channel": plans}), "conversations.join")

	if got := call(t, routes, third, "conversations.kick", map[string]string{"channel": plans, "user": ids[admin]}); got["error"] != "restricted_action" {
		t.Fatalf("a member who manages nothing removed someone: %v", got)
	}
	assign := map[string]string{"role_id": "Rl0A", "entity_ids": plans, "user_ids": ids[third]}
	if got := call(t, routes, third, "admin.roles.addAssignments", assign); got["error"] != "not_allowed" {
		t.Fatalf("a member who manages nothing made a manager: %v", got)
	}
	ok(t, call(t, routes, member, "admin.roles.addAssignments", assign), "admin.roles.addAssignments")
	info := ok(t, call(t, routes, admin, "conversations.info", map[string]string{"channel": plans}), "conversations.info")
	if got := info["channel"].(map[string]any)["channel_managers"].([]any); len(got) != 2 {
		t.Fatalf("the channel's managers: %v", got)
	}
	// The administrator lists who manages which channel, the latest made
	// first, a page at a time; a member doesn't.
	if got := call(t, routes, third, "admin.roles.listAssignments", nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member listed the roles: %v", got)
	}
	page := ok(t, call(t, routes, admin, "admin.roles.listAssignments", map[string]string{"entity_ids": plans, "limit": "1"}), "admin.roles.listAssignments")
	first := page["role_assignments"].([]any)[0].(map[string]any)
	cursor := page["response_metadata"].(map[string]any)["next_cursor"].(string)
	rest := ok(t, call(t, routes, admin, "admin.roles.listAssignments", map[string]string{"entity_ids": plans, "limit": "1", "cursor": cursor}), "listAssignments again")
	second := rest["role_assignments"].([]any)
	if first["role_id"] != "Rl0A" || first["entity_id"] != plans || first["date_create"].(float64) == 0 || cursor == "" || len(second) != 1 ||
		second[0].(map[string]any)["user_id"] == first["user_id"] || rest["response_metadata"].(map[string]any)["next_cursor"] != "" {
		t.Fatalf("the channel's managers listed: %v then %v", page, rest)
	}
	if got := ok(t, call(t, routes, admin, "admin.roles.listAssignments", map[string]string{"role_ids": "Rl01"}), "other roles")["role_assignments"].([]any); len(got) != 0 {
		t.Fatalf("another role's: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.roles.removeAssignments", assign), "admin.roles.removeAssignments")
	if got := call(t, routes, third, "conversations.kick", map[string]string{"channel": plans, "user": ids[member]}); got["error"] != "restricted_action" {
		t.Fatalf("an unmade manager still removes people: %v", got)
	}
	if got := call(t, routes, member, "conversations.kick", map[string]string{"channel": plans, "user": ids[member]}); got["error"] != "cant_kick_self" {
		t.Fatalf("removed oneself: %v", got)
	}
	ok(t, call(t, routes, member, "conversations.kick", map[string]string{"channel": plans, "user": ids[third]}), "conversations.kick")
	if got := call(t, routes, member, "conversations.kick", map[string]string{"channel": plans, "user": ids[third]}); got["error"] != "not_in_channel" {
		t.Fatalf("removed someone twice: %v", got)
	}
	if got := call(t, routes, member, "admin.roles.addAssignments", assign); got["error"] != "failed_for_some_users" {
		t.Fatalf("made a manager of someone outside the channel: %v", got)
	}
	history := ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": plans}), "conversations.history")
	for _, raw := range history["messages"].([]any) {
		if subtype := raw.(map[string]any)["subtype"]; subtype != "channel_join" {
			t.Fatalf("a line besides the joins: %v", raw)
		}
	}
}

// A public channel of a workspace one isn't in is out of reach by its ID
// as it is out of the lists and search: its history, replies, info, pins,
// reactions and joining all answer channel_not_found; one's own
// workspace's public channels stay open.
func TestPublicChannelsStayInTheirWorkspace(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Sales", "team_domain": "sales"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Lab", "team_domain": "lab", "general_name": "lab-all", "social_name": "lab-social"}), "admin.teams.create")
	lab, sales := "", ""
	for _, raw := range ok(t, call(t, routes, admin, "conversations.list", nil), "conversations.list")["channels"].([]any) {
		switch channel := raw.(map[string]any); channel["name"] {
		case "lab-social":
			lab = channel["id"].(string)
		case "social":
			sales = channel["id"].(string)
		}
	}
	if lab == "" || sales == "" {
		t.Fatalf("the channels: lab %q, sales %q", lab, sales)
	}
	posted := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": lab, "text": "lab only"}), "chat.postMessage")
	for method, args := range map[string]map[string]string{
		"conversations.history": {"channel": lab},
		"conversations.replies": {"channel": lab, "ts": posted["ts"].(string)},
		"conversations.info":    {"channel": lab},
		"conversations.join":    {"channel": lab},
		"pins.list":             {"channel": lab},
		"reactions.add":         {"channel": lab, "timestamp": posted["ts"].(string), "name": "eyes"},
	} {
		if got := call(t, routes, member, method, args); got["error"] != "channel_not_found" {
			t.Fatalf("%s on another workspace's channel: %v", method, got)
		}
	}
	ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": sales}), "conversations.history")
	for _, raw := range ok(t, call(t, routes, member, "conversations.list", nil), "conversations.list")["channels"].([]any) {
		if raw.(map[string]any)["id"] == lab {
			t.Fatalf("another workspace's channel in the list")
		}
	}
}

// One who has left takes no new conversation: conversations.open answers
// user_disabled, as inviting them answers user_not_found.
func TestNoNewConversationWithOneWhoLeft(t *testing.T) {
	routes, service := serverWith(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	them := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	if err := service.Data().Depart(context.Background(), member, "Mo Member", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := call(t, routes, admin, "conversations.open", map[string]string{"users": them}); got["error"] != "user_disabled" {
		t.Fatalf("a direct message with one who left: %v", got)
	}
	general := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "after"}), "conversations.create")["channel"].(map[string]any)["id"].(string)
	if got := call(t, routes, admin, "conversations.invite", map[string]string{"channel": general, "users": them}); got["error"] != "user_not_found" {
		t.Fatalf("inviting one who left: %v", got)
	}
}
