package messenger

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/realtime"
)

// server is the messenger's routes over a fresh file, with three accounts:
// "admin" (the server's administrator), "member" and "third".
func server(t *testing.T) http.Handler {
	t.Helper()
	routes, _ := serverWith(t)
	return routes
}

// serverWith is server with its messenger, for a test that drives what runs
// beside the routes (the scheduled messages' sender).
func serverWith(t *testing.T) (http.Handler, *Service) {
	t.Helper()
	return serverChecked(t, nil)
}

// serverChecked is serverWith with the server's checks changed first.
func serverChecked(t *testing.T, change func(*account.Checks)) (http.Handler, *Service) {
	t.Helper()
	service := New()
	service.UseSecrets(sealedForTests)
	if err := service.DataFile().Open(context.Background(), filepath.Join(t.TempDir(), "messenger.db")); err != nil {
		t.Fatal(err)
	}
	// Closed as the server closes it: its loops over first, then the file.
	t.Cleanup(func() { _ = service.DataFile().Close(context.Background()) })
	checks := account.Checks{
		MayAct:        func(context.Context, string) (bool, error) { return true, nil },
		Administrator: func(_ context.Context, id string) (bool, error) { return id == "admin00000000001", nil },
		PublicOrigin: func(request *http.Request) (string, error) {
			// One served at an address of its own is there.
			if strings.HasPrefix(request.Host, "127.0.0.1") {
				return "http://" + request.Host, nil
			}
			return "https://leafen.test", nil
		},
	}
	if change != nil {
		change(&checks)
	}
	routes := service.Routes(checks)
	// The tests' people come into the first workspace by themselves, as the
	// server's administrators do, so each needs no invitation first;
	// TestOutsiders has the rule as the server keeps it.
	service.web.people.joinsByItself = func(context.Context, string) (bool, error) { return true, nil }
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		// "<account>@<app>" is what an installed app does as them, "!" after it
		// with their yes.
		if who, app, _ := strings.Cut(request.Header.Get("X-Test-Account"), "@"); who != "" {
			name := map[string]string{"admin00000000001": "Ada Admin", "member0000000002": "Mo Member", "third00000000003": "Tess Third"}[who]
			request = request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: who, Name: name, Email: request.Header.Get("X-Test-Email"), SessionID: "s",
				App: account.App{ID: strings.TrimSuffix(app, "!")}, AppYes: strings.HasSuffix(app, "!")}))
		}
		routes.ServeHTTP(response, request)
	}), service
}

func call(t *testing.T, routes http.Handler, who, method string, args map[string]string) map[string]any {
	t.Helper()
	form := url.Values{}
	for name, value := range args {
		form.Set(name, value)
	}
	request := httptest.NewRequest(http.MethodPost, "/messenger/api/"+method, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("X-Test-Account", who)
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	answer := map[string]any{}
	if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
		t.Fatalf("%s: %v (%s)", method, err, response.Body.String())
	}
	return answer
}

func ok(t *testing.T, answer map[string]any, method string) map[string]any {
	t.Helper()
	if answer["ok"] != true {
		t.Fatalf("%s: %v", method, answer)
	}
	return answer
}

// A server's administrator makes the workspace; another person of the
// server, let in, comes in as a member of it and of its general channel; a channel
// made, joined and written in reads back as the Web API's would, and the
// message reaches the other person's live line.
func TestWorkspaceChannelsAndMessages(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"

	if got := call(t, routes, member, "team.info", nil); got["error"] != "team_not_found" || got["can_create"] != false {
		t.Fatalf("team.info before a workspace: %v", got)
	}
	// Signed in before a workspace is made: who they are, without one, so
	// the screens offer to make it rather than saying the server is away.
	if got := ok(t, call(t, routes, member, "auth.test", nil), "auth.test before a workspace"); got["user_id"] == "" || got["team_id"] != nil {
		t.Fatalf("auth.test before a workspace: %v", got)
	}
	if got := call(t, routes, member, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}); got["error"] != "not_an_admin" {
		t.Fatalf("a member made a workspace: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{
		"team_name": "Synthetic Team", "team_domain": "synthetic", "general_name": "synthetic-전체", "social_name": "소셜",
	}), "admin.teams.create")
	team := ok(t, call(t, routes, member, "team.info", nil), "team.info")["team"].(map[string]any)
	if team["name"] != "Synthetic Team" || team["domain"] != "synthetic" {
		t.Fatalf("team.info: %v", team)
	}

	listed := ok(t, call(t, routes, member, "conversations.list", nil), "conversations.list")["channels"].([]any)
	var general string
	for _, raw := range listed {
		channel := raw.(map[string]any)
		if channel["is_general"] == true {
			general = channel["id"].(string)
			if channel["name"] != "synthetic-전체" || channel["is_member"] != true {
				t.Fatalf("general channel: %v", channel)
			}
		}
	}
	if general == "" {
		t.Fatalf("no general channel: %v", listed)
	}
	people := ok(t, call(t, routes, admin, "users.list", nil), "users.list")["members"].([]any)
	if len(people) != 2 {
		t.Fatalf("users.list: %v", people)
	}

	if got := call(t, routes, admin, "conversations.create", map[string]string{"name": "Has Spaces"}); got["error"] != "invalid_name_specials" {
		t.Fatalf("a name with capitals and spaces: %v", got)
	}
	made := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "새-채널"}), "conversations.create")
	channel := made["channel"].(map[string]any)["id"].(string)
	if got := call(t, routes, admin, "conversations.create", map[string]string{"name": "새-채널"}); got["error"] != "name_taken" {
		t.Fatalf("a taken name: %v", got)
	}
	if got := call(t, routes, member, "chat.postMessage", map[string]string{"channel": channel, "text": "hi"}); got["error"] != "not_in_channel" {
		t.Fatalf("posting before joining: %v", got)
	}

	// The member's live line, opened with a ticket.
	connect := ok(t, call(t, routes, member, "rtm.connect", nil), "rtm.connect")
	address, _ := url.Parse(connect["url"].(string))
	// Both name the server by its public address (https here, so wss).
	if address.Scheme != "wss" || address.Host != "leafen.test" {
		t.Fatalf("rtm.connect's address: %v", connect["url"])
	}
	if got := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["url"]; got != "https://leafen.test/messenger/" {
		t.Fatalf("auth.test's address: %v", got)
	}
	listening := httptest.NewServer(routes)
	defer listening.Close()
	socketURL := "ws" + strings.TrimPrefix(listening.URL, "http") + address.Path + "?" + address.RawQuery
	socket, _, err := websocket.DefaultDialer.Dial(socketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	_ = socket.SetReadDeadline(time.Now().Add(5 * time.Second))
	var hello map[string]any
	if err := socket.ReadJSON(&hello); err != nil || hello["type"] != "hello" {
		t.Fatalf("hello: %v %v", hello, err)
	}

	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "conversations.join")
	posted := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": "Synthetic hello"}), "chat.postMessage")
	ts := posted["ts"].(string)

	// The joiner's own line hears they joined (their other windows follow).
	joinedHeard := false
	for {
		var event map[string]any
		if err := socket.ReadJSON(&event); err != nil {
			t.Fatalf("waiting for the message event: %v", err)
		}
		if event["type"] == "member_joined_channel" && event["channel"] == channel {
			joinedHeard = true
		}
		if event["type"] == "message" && event["subtype"] == nil {
			if !joinedHeard {
				t.Fatalf("the joiner's line didn't hear the join before %v", event)
			}
			if event["text"] != "Synthetic hello" || event["channel"] != channel || event["ts"] != ts || event["channel_type"] != "channel" {
				t.Fatalf("message event: %v", event)
			}
			break
		}
	}

	history := ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": channel}), "conversations.history")
	messages := history["messages"].([]any)
	newest := messages[0].(map[string]any)
	if newest["text"] != "Synthetic hello" || newest["ts"] != ts || len(messages) != 3 {
		t.Fatalf("history: %v", messages)
	}
	counts := ok(t, call(t, routes, member, "client.counts", nil), "client.counts")
	if len(counts["channels"].([]any)) != 1 {
		t.Fatalf("client.counts before reading: %v", counts)
	}
	ok(t, call(t, routes, member, "conversations.mark", map[string]string{"channel": channel, "ts": ts}), "conversations.mark")
	counts = ok(t, call(t, routes, member, "client.counts", nil), "client.counts")
	if len(counts["channels"].([]any)) != 0 {
		t.Fatalf("client.counts after reading: %v", counts)
	}
	// Marked back at an older message (marking unread), what comes after it
	// is unread again: the one message, not the line of who came before it.
	oldest := messages[len(messages)-1].(map[string]any)["ts"].(string)
	ok(t, call(t, routes, member, "conversations.mark", map[string]string{"channel": channel, "ts": oldest}), "conversations.mark back")
	counts = ok(t, call(t, routes, member, "client.counts", nil), "client.counts")
	if list := counts["channels"].([]any); len(list) != 1 || list[0].(map[string]any)["unread_count"] != float64(1) {
		t.Fatalf("client.counts after marking back: %v", counts)
	}
	ok(t, call(t, routes, member, "conversations.mark", map[string]string{"channel": channel, "ts": ts}), "conversations.mark")

	dm := ok(t, call(t, routes, member, "conversations.open", map[string]string{"users": people[0].(map[string]any)["id"].(string)}), "conversations.open")
	again := ok(t, call(t, routes, member, "conversations.open", map[string]string{"users": people[0].(map[string]any)["id"].(string)}), "conversations.open")
	if dm["channel"].(map[string]any)["id"] != again["channel"].(map[string]any)["id"] {
		t.Fatalf("a second open made another direct message: %v %v", dm, again)
	}
}

// A thread, a reaction, an edit and a deletion read back as the Web API's do.
func TestThreadsReactionsEditsAndDeletes(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "T", "team_domain": "t"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	var general string
	for _, raw := range ok(t, call(t, routes, admin, "conversations.list", nil), "conversations.list")["channels"].([]any) {
		if channel := raw.(map[string]any); channel["is_general"] == true {
			general = channel["id"].(string)
		}
	}
	parent := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": general, "text": "parent"}), "post")["ts"].(string)
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": general, "text": "reply", "thread_ts": parent}), "reply")
	replies := ok(t, call(t, routes, member, "conversations.replies", map[string]string{"channel": general, "ts": parent}), "replies")["messages"].([]any)
	if len(replies) != 2 || replies[0].(map[string]any)["reply_count"] != float64(1) || replies[1].(map[string]any)["text"] != "reply" {
		t.Fatalf("replies: %v", replies)
	}

	ok(t, call(t, routes, member, "reactions.add", map[string]string{"channel": general, "timestamp": parent, "name": ":white_check_mark:"}), "reactions.add")
	if got := call(t, routes, member, "reactions.add", map[string]string{"channel": general, "timestamp": parent, "name": "white_check_mark"}); got["error"] != "already_reacted" {
		t.Fatalf("a second reaction: %v", got)
	}
	history := ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": general}), "history")["messages"].([]any)
	reactions := history[0].(map[string]any)["reactions"].([]any)
	if len(reactions) != 1 || reactions[0].(map[string]any)["name"] != "white_check_mark" || reactions[0].(map[string]any)["count"] != float64(1) {
		t.Fatalf("reactions: %v", history[0])
	}
	ok(t, call(t, routes, member, "reactions.remove", map[string]string{"channel": general, "timestamp": parent, "name": "white_check_mark"}), "reactions.remove")
	if got := call(t, routes, member, "reactions.remove", map[string]string{"channel": general, "timestamp": parent, "name": "white_check_mark"}); got["error"] != "no_reaction" {
		t.Fatalf("removing a reaction twice: %v", got)
	}

	if got := call(t, routes, member, "chat.update", map[string]string{"channel": general, "ts": parent, "text": "x"}); got["error"] != "cant_update_message" {
		t.Fatalf("editing someone else's message: %v", got)
	}
	ok(t, call(t, routes, admin, "chat.update", map[string]string{"channel": general, "ts": parent, "text": "parent, edited"}), "chat.update")
	history = ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": general}), "history")["messages"].([]any)
	if top := history[0].(map[string]any); top["text"] != "parent, edited" || top["edited"] == nil {
		t.Fatalf("edited message: %v", top)
	}

	ok(t, call(t, routes, admin, "chat.delete", map[string]string{"channel": general, "ts": parent}), "chat.delete")
	history = ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": general}), "history")["messages"].([]any)
	if top := history[0].(map[string]any); top["subtype"] != "tombstone" || top["ts"] != parent {
		t.Fatalf("a deleted thread's parent: %v", top)
	}
}

// Someone added to a channel comes in with a line naming who added them; a
// default channel takes in each new member as the general channel does; a
// mention counts on the badge of the one it calls on.
func TestInvitesDefaultsAndMentions(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	team := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "T", "team_domain": "t"}), "admin.teams.create")["team"].(string)
	made := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")
	channel := made["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "admin.teams.settings.setDefaultChannels", map[string]string{"team_id": team, "channel_ids": channel}), "setDefaultChannels")

	// The member comes in now: the general channel and the default one.
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	var memberID string
	for _, raw := range ok(t, call(t, routes, admin, "users.list", nil), "users.list")["members"].([]any) {
		if person := raw.(map[string]any); person["name"] == "Mo Member" {
			memberID = person["id"].(string)
		}
	}
	info := ok(t, call(t, routes, member, "conversations.info", map[string]string{"channel": channel}), "info")["channel"].(map[string]any)
	if info["is_member"] != true {
		t.Fatalf("a new member is not in the default channel: %v", info)
	}
	if got := call(t, routes, member, "admin.teams.settings.setDefaultChannels", map[string]string{"team_id": team, "channel_ids": channel}); got["error"] != "not_an_admin" {
		t.Fatalf("a member set default channels: %v", got)
	}

	private := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "secret", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	if got := call(t, routes, member, "conversations.history", map[string]string{"channel": private}); got["error"] != "channel_not_found" {
		t.Fatalf("a private channel read by someone not in it: %v", got)
	}
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": private, "users": memberID}), "invite")
	history := ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": private}), "history")["messages"].([]any)
	if top := history[0].(map[string]any); top["subtype"] != "channel_join" || top["user"] != memberID || top["inviter"] == nil {
		t.Fatalf("the join line of someone added: %v", top)
	}

	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": "look <@" + memberID + ">"}), "post")
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": "no call"}), "post")
	for _, raw := range ok(t, call(t, routes, member, "client.counts", nil), "client.counts")["channels"].([]any) {
		if count := raw.(map[string]any); count["id"] == channel && (count["mention_count"] != float64(1) || count["unread_count"] != float64(2)) {
			t.Fatalf("counts of the default channel: %v", count)
		}
	}
}

// A pin shows on the message for everyone and in the channel's pins; a save
// shows only to its saver and in their saved items.
func TestPinsAndSaved(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "T", "team_domain": "t"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	var general string
	for _, raw := range ok(t, call(t, routes, admin, "conversations.list", nil), "conversations.list")["channels"].([]any) {
		if channel := raw.(map[string]any); channel["is_general"] == true {
			general = channel["id"].(string)
		}
	}
	ts := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": general, "text": "pin me"}), "post")["ts"].(string)
	ok(t, call(t, routes, member, "pins.add", map[string]string{"channel": general, "timestamp": ts}), "pins.add")
	if got := call(t, routes, admin, "pins.add", map[string]string{"channel": general, "timestamp": ts}); got["error"] != "already_pinned" {
		t.Fatalf("pinning twice: %v", got)
	}
	top := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": general}), "history")["messages"].([]any)[0].(map[string]any)
	if top["pinned_to"] == nil || top["is_starred"] != nil {
		t.Fatalf("a pinned message: %v", top)
	}
	items := ok(t, call(t, routes, admin, "pins.list", map[string]string{"channel": general}), "pins.list")["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["message"].(map[string]any)["ts"] != ts {
		t.Fatalf("pins.list: %v", items)
	}
	ok(t, call(t, routes, member, "pins.remove", map[string]string{"channel": general, "timestamp": ts}), "pins.remove")
	if got := call(t, routes, member, "pins.remove", map[string]string{"channel": general, "timestamp": ts}); got["error"] != "no_pin" {
		t.Fatalf("unpinning twice: %v", got)
	}

	ok(t, call(t, routes, member, "stars.add", map[string]string{"channel": general, "timestamp": ts}), "stars.add")
	mine := ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": general}), "history")["messages"].([]any)[0].(map[string]any)
	theirs := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": general}), "history")["messages"].([]any)[0].(map[string]any)
	if mine["is_starred"] != true || theirs["is_starred"] != nil {
		t.Fatalf("a save seen by its saver %v and by someone else %v", mine["is_starred"], theirs["is_starred"])
	}
	saved := ok(t, call(t, routes, member, "stars.list", nil), "stars.list")["items"].([]any)
	if len(saved) != 1 || saved[0].(map[string]any)["channel"] != general {
		t.Fatalf("stars.list: %v", saved)
	}
	ok(t, call(t, routes, member, "stars.remove", map[string]string{"channel": general, "timestamp": ts}), "stars.remove")
	if saved := ok(t, call(t, routes, member, "stars.list", nil), "stars.list")["items"].([]any); len(saved) != 0 {
		t.Fatalf("stars.list after removing: %v", saved)
	}
}

// A scheduled message waits in its maker's list, can be deleted, and goes to
// the channel once when its time comes.
func TestScheduledMessages(t *testing.T) {
	routes, service := serverWith(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "T", "team_domain": "t"}), "admin.teams.create")
	var general string
	for _, raw := range ok(t, call(t, routes, admin, "conversations.list", nil), "conversations.list")["channels"].([]any) {
		if channel := raw.(map[string]any); channel["is_general"] == true {
			general = channel["id"].(string)
		}
	}
	soon := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	if got := call(t, routes, admin, "chat.scheduleMessage", map[string]string{"channel": general, "text": "x", "post_at": "1"}); got["error"] != "time_in_past" {
		t.Fatalf("a time gone: %v", got)
	}
	first := ok(t, call(t, routes, admin, "chat.scheduleMessage", map[string]string{"channel": general, "text": "later one", "post_at": soon}), "schedule")
	// One with rich text keeps it, listed and sent.
	blocks := `[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"later two","style":{"bold":true}}]}]}]`
	ok(t, call(t, routes, admin, "chat.scheduleMessage", map[string]string{"channel": general, "blocks": blocks, "post_at": soon}), "schedule")
	waiting := ok(t, call(t, routes, admin, "chat.scheduledMessages.list", nil), "list")["scheduled_messages"].([]any)
	rich := 0
	for _, raw := range waiting {
		if item := raw.(map[string]any); item["blocks"] != nil && item["text"] == "later two" {
			rich++
		}
	}
	if len(waiting) != 2 || rich != 1 {
		t.Fatalf("scheduled list: %v", waiting)
	}
	ok(t, call(t, routes, admin, "chat.deleteScheduledMessage", map[string]string{"channel": general, "scheduled_message_id": first["scheduled_message_id"].(string)}), "delete")

	sender := &web{service: service, live: realtime.New(), people: newPeople(service, nil), now: func() time.Time { return time.Now().Add(2 * time.Hour) }}
	sender.sendDue(context.Background())
	sender.sendDue(context.Background())
	history := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": general}), "history")["messages"].([]any)
	sent := 0
	for _, raw := range history {
		switch raw.(map[string]any)["text"] {
		case "later two":
			if raw.(map[string]any)["blocks"] == nil {
				t.Fatalf("a scheduled message went without its rich text: %v", raw)
			}
			sent++
		case "later one":
			t.Fatalf("a deleted scheduled message went: %v", history)
		}
	}
	if sent != 1 {
		t.Fatalf("the scheduled message went %d times: %v", sent, history)
	}
	if waiting := ok(t, call(t, routes, admin, "chat.scheduledMessages.list", nil), "list")["scheduled_messages"].([]any); len(waiting) != 0 {
		t.Fatalf("a sent message still waits: %v", waiting)
	}
}
