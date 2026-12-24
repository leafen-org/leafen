package messenger

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

const botManifest = `
display_information:
  name: Deploy Bot
  description: Puts things on servers
features:
  app_home:
    home_tab_enabled: true
    messages_tab_enabled: true
  bot_user:
    display_name: deploybot
  shortcuts:
    - name: File a bug
      type: message
      callback_id: bug
      description: From this message
  slash_commands:
    - command: /deploy
      description: Deploy something
      usage_hint: "[what]"
      should_escape: true
oauth_config:
  redirect_urls:
    - https://app.test/back
  scopes:
    bot: [app_mentions:read, channels:history, channels:read, chat:write, commands, incoming-webhook, reactions:write, users:read]
settings:
  socket_mode_enabled: true
  interactivity:
    is_enabled: true
  event_subscriptions:
    bot_events: [app_mention, message.channels, app_home_opened]
`

// asToken calls a method with an app's token, its arguments in JSON as
// Slack's libraries send them.
func asToken(t *testing.T, routes http.Handler, token, method string, args map[string]any) map[string]any {
	t.Helper()
	body, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/messenger/api/"+method, strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	answer := map[string]any{}
	if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
		t.Fatalf("%s: %v (%s)", method, err, response.Body.String())
	}
	return answer
}

// bolt is an app as Slack's own library is one in Socket Mode: its
// connection, what it was told, and what it answers.
type bolt struct {
	told   chan map[string]any
	answer func(told map[string]any) any
}

func connect(t *testing.T, routes http.Handler, token string, answer func(map[string]any) any) *bolt {
	t.Helper()
	listening := httptest.NewServer(routes)
	t.Cleanup(listening.Close)
	given, err := url.Parse(ok(t, asToken(t, routes, token, "apps.connections.open", nil), "apps.connections.open")["url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	line, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(listening.URL, "http")+given.Path+"?"+given.RawQuery, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = line.Close() })
	app := &bolt{told: make(chan map[string]any, 64), answer: answer}
	hello := map[string]any{}
	if err := line.ReadJSON(&hello); err != nil || hello["type"] != "hello" {
		t.Fatalf("hello: %v %v", hello, err)
	}
	go func() {
		for {
			told := map[string]any{}
			if line.ReadJSON(&told) != nil {
				return
			}
			said := map[string]any{"envelope_id": told["envelope_id"]}
			if payload := app.answer(told); payload != nil {
				said["payload"] = payload
			}
			_ = line.WriteJSON(said)
			app.told <- told
		}
	}()
	return app
}

// next is the next thing an app was told of a kind.
func (app *bolt) next(t *testing.T, kind string) map[string]any {
	t.Helper()
	for {
		select {
		case told := <-app.told:
			if told["type"] == kind {
				return told["payload"].(map[string]any)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("the app was never told %s", kind)
		}
	}
}

// installed makes the bot above and installs it: its ID, its bot's token
// and the token of its own connection.
func installedBot(t *testing.T, routes http.Handler, who string) (app, bot, own string) {
	t.Helper()
	app = ok(t, call(t, routes, who, "apps.manifest.create", map[string]string{"manifest": botManifest}), "apps.manifest.create")["app_id"].(string)
	bot, _ = ok(t, call(t, routes, who, "apps.install", map[string]string{"app_id": app}), "apps.install")["bot_token"].(string)
	own, _ = ok(t, call(t, routes, who, "apps.tokens.create", map[string]string{"app_id": app}), "apps.tokens.create")["app_token"].(string)
	if !strings.HasPrefix(bot, "xoxb-") || !strings.HasPrefix(own, "xapp-") {
		t.Fatalf("tokens: %q %q", bot, own)
	}
	return app, bot, own
}

// TestApp runs an app: made of its manifest, installed, calling with its bot's
// token what it was granted and nothing else, hearing over its own connection
// what it asked to hear where its bot is, and answering a press, a command and
// a window.
func TestApp(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "deploys")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	id, token, own := installedBot(t, routes, admin)

	who := ok(t, asToken(t, routes, token, "auth.test", nil), "auth.test as the bot")
	botUser, _ := who["user_id"].(string)
	if who["user"] != "deploybot" || who["bot_id"] == nil || who["team"] != "Team" || botUser == ids[admin] {
		t.Fatalf("auth.test as the bot: %v", who)
	}
	if got := call(t, routes, member, "apps.info", map[string]string{"app_id": id}); got["ok"] != true || got["app"].(map[string]any)["credentials"] != nil {
		t.Fatalf("a member reads an app's secrets: %v", got)
	}

	// Where it isn't, it neither writes nor reads; invited, it does.
	if got := asToken(t, routes, token, "chat.postMessage", map[string]any{"channel": channel, "text": "hi"}); got["error"] != "not_in_channel" {
		t.Fatalf("a post where the bot isn't: %v", got)
	}
	if got := asToken(t, routes, token, "conversations.history", map[string]any{"channel": channel}); got["error"] != "not_in_channel" {
		t.Fatalf("a read where the bot isn't: %v", got)
	}
	ok(t, call(t, routes, member, "conversations.invite", map[string]string{"channel": channel, "users": botUser}), "invite the bot")
	if got := asToken(t, routes, token, "pins.list", map[string]any{"channel": channel}); got["error"] != "missing_scope" || got["needed"] != "pins:read" {
		t.Fatalf("a method it wasn't granted: %v", got)
	}
	// A manager app's (app_configurations:write) and the screens', not this one's.
	if got := asToken(t, routes, token, "apps.manifest.delete", map[string]any{"app_id": id}); got["error"] != "missing_scope" || got["needed"] != "app_configurations:write" {
		t.Fatalf("a method a manager app's: %v", got)
	}
	if got := asToken(t, routes, token, "apps.install", map[string]any{"app_id": id}); got["error"] != "not_allowed_token_type" {
		t.Fatalf("a method that is the screens' own: %v", got)
	}

	blocks := []any{
		map[string]any{"type": "section", "block_id": "ask", "text": map[string]any{"type": "mrkdwn", "text": "Ship *v2*?"}},
		map[string]any{"type": "actions", "block_id": "row", "elements": []any{
			map[string]any{"type": "button", "action_id": "go", "value": "v2", "style": "primary", "text": map[string]any{"type": "plain_text", "text": "Ship"}}}},
	}
	posted := ok(t, asToken(t, routes, token, "chat.postMessage", map[string]any{"channel": channel, "blocks": blocks, "text": "Ship v2?"}), "post blocks")
	ts := posted["ts"].(string)
	if message := posted["message"].(map[string]any); message["bot_id"] != who["bot_id"] || len(message["blocks"].([]any)) != 2 {
		t.Fatalf("the bot's message: %v", message)
	}
	if got := asToken(t, routes, token, "chat.postMessage", map[string]any{"channel": channel, "blocks": []any{map[string]any{"type": "button"}}}); got["error"] != "invalid_blocks" || got["response_metadata"] == nil {
		t.Fatalf("blocks that are none: %v", got)
	}

	// Its connection: what it hears, and what it answers.
	modal := map[string]any{"type": "modal", "callback_id": "why", "title": map[string]any{"type": "plain_text", "text": "Why"}, "submit": map[string]any{"type": "plain_text", "text": "Send"},
		"blocks": []any{map[string]any{"type": "input", "block_id": "why", "label": map[string]any{"type": "plain_text", "text": "Why"}, "element": map[string]any{"type": "plain_text_input", "action_id": "text"}}}}
	app := connect(t, routes, own, func(told map[string]any) any {
		payload, _ := told["payload"].(map[string]any)
		switch {
		case told["type"] == "slash_commands" && payload["text"] == "nothing":
			return map[string]any{}
		case told["type"] == "slash_commands":
			return map[string]any{"text": "Deploying " + payload["text"].(string), "response_type": "in_channel"}
		case payload["type"] == "view_submission":
			values := payload["view"].(map[string]any)["state"].(map[string]any)["values"].(map[string]any)
			if values["why"].(map[string]any)["text"].(map[string]any)["value"] == "no" {
				return map[string]any{"response_action": "errors", "errors": map[string]any{"why": "Say more"}}
			}
		}
		return nil
	})
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": channel, "text": "<@" + botUser + "> hello"}), "a mention")
	heard := []string{}
	for len(heard) < 2 {
		event := app.next(t, "events_api")["event"].(map[string]any)
		// It hears its own words too, as bots do.
		if event["bot_id"] == who["bot_id"] || event["subtype"] == "channel_join" {
			continue
		}
		heard = append(heard, event["type"].(string))
		if event["user"] != ids[member] || event["channel"] != channel {
			t.Fatalf("what it heard: %v", event)
		}
	}
	if slices.Sort(heard); !slices.Equal(heard, []string{"app_mention", "message"}) {
		t.Fatalf("the events it heard: %v", heard)
	}

	// A press: told with whose and where, answered by its response_url and
	// by a window.
	press := func(action string) map[string]any {
		return call(t, routes, member, "apps.actions.run", map[string]string{"channel": channel, "ts": ts, "screen": "one", "action": `{"type":"button","block_id":"row","action_id":"` + action + `","value":"forged"}`, "state": "{}"})
	}
	if got := press("none"); got["error"] != "action_not_found" {
		t.Fatalf("a press of nothing: %v", got)
	}
	ok(t, press("go"), "press")
	pressed := app.next(t, "interactive")
	action := pressed["actions"].([]any)[0].(map[string]any)
	if pressed["type"] != "block_actions" || action["value"] != "v2" || pressed["user"].(map[string]any)["id"] != ids[member] || pressed["container"].(map[string]any)["message_ts"] != ts {
		t.Fatalf("what a press told: %v", pressed)
	}
	trigger := pressed["trigger_id"].(string)
	opened := ok(t, asToken(t, routes, token, "views.open", map[string]any{"trigger_id": trigger, "view": modal}), "views.open")["view"].(map[string]any)
	if got := asToken(t, routes, token, "views.open", map[string]any{"trigger_id": trigger, "view": modal}); got["error"] != "invalid_trigger_id" {
		t.Fatalf("a trigger used twice: %v", got)
	}
	answering, err := url.Parse(pressed["response_url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, answering.Path, strings.NewReader(`{"replace_original":true,"text":"Shipped by Mo"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !has(textsIn(t, routes, admin, channel), "Shipped by Mo") {
		t.Fatalf("response_url: %d %s %v", response.Code, response.Body.String(), textsIn(t, routes, admin, channel))
	}

	// The window: what is wrong stays in it, and only its own person sends
	// it in.
	submit := func(who, said string) map[string]any {
		return call(t, routes, who, "apps.views.submit", map[string]string{"view_id": opened["id"].(string), "state": `{"why":{"text":{"type":"plain_text_input","value":"` + said + `"}}}`})
	}
	if got := submit(admin, "yes"); got["error"] != "view_not_found" {
		t.Fatalf("someone else's window: %v", got)
	}
	if got := ok(t, submit(member, "no"), "submit"); got["errors"].(map[string]any)["why"] != "Say more" {
		t.Fatalf("a window sent in wrong: %v", got)
	}
	if got := ok(t, submit(member, "because"), "submit"); got["closed"] != true {
		t.Fatalf("a window sent in: %v", got)
	}

	// Its command, and its shortcut on a message.
	// An app with nothing to say answers so, as Slack's libraries do.
	ok(t, call(t, routes, member, "apps.commands.run", map[string]string{"channel": channel, "command": "/deploy", "text": "nothing"}), "command")
	ok(t, call(t, routes, member, "apps.commands.run", map[string]string{"channel": channel, "command": "/deploy", "text": "everything"}), "command")
	if !has(textsIn(t, routes, admin, channel), "Deploying everything") {
		t.Fatalf("a command's answer: %v", textsIn(t, routes, admin, channel))
	}
	ok(t, call(t, routes, member, "apps.shortcuts.run", map[string]string{"app_id": id, "callback_id": "bug", "channel": channel, "ts": ts}), "shortcut")
	if told := app.next(t, "interactive"); told["type"] != "block_actions" {
		for told["type"] != "message_action" {
			told = app.next(t, "interactive")
		}
		if told["callback_id"] != "bug" || told["message"].(map[string]any)["ts"] != ts {
			t.Fatalf("a message's shortcut: %v", told)
		}
	}

	// Its home, drawn for whoever opens it.
	ok(t, call(t, routes, member, "apps.home.open", map[string]string{"app_id": id}), "home")
	ok(t, asToken(t, routes, token, "views.publish", map[string]any{"user_id": ids[member], "view": map[string]any{"type": "home", "blocks": blocks[:1]}}), "views.publish")
	if home := ok(t, call(t, routes, member, "apps.home.open", map[string]string{"app_id": id}), "home")["view"].(map[string]any); len(home["blocks"].([]any)) != 1 {
		t.Fatalf("the app's home: %v", home)
	}

	// Taken out, its token is none.
	ok(t, call(t, routes, admin, "apps.remove", map[string]string{"app_id": id}), "remove")
	if got := asToken(t, routes, token, "auth.test", nil); got["ok"] == true {
		t.Fatalf("a removed app still calls: %v", got)
	}
	again := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": id}), "install again")["bot_token"].(string)
	if got := ok(t, asToken(t, routes, again, "auth.test", nil), "auth.test again"); got["user_id"] != botUser {
		t.Fatalf("installed again, its bot is another: %v", got)
	}
}

// TestWebhookAndOAuth posts by an incoming webhook's address alone, and
// installs an app the way its own site has someone do it.
func TestWebhookAndOAuth(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "alerts")
	id, first, _ := installedBot(t, routes, admin)
	hook := ok(t, call(t, routes, admin, "apps.webhooks.create", map[string]string{"app_id": id, "channel": channel}), "webhook")["webhook"].(map[string]any)["url"].(string)
	post := func(address, body string) (int, string) {
		request := httptest.NewRequest(http.MethodPost, address, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		routes.ServeHTTP(response, request)
		return response.Code, response.Body.String()
	}
	if code, said := post(hook, `{"text":"The disk is full"}`); code != http.StatusOK || said != "ok" || !has(textsIn(t, routes, admin, channel), "The disk is full") {
		t.Fatalf("a webhook: %d %s", code, said)
	}
	if code, said := post(hook+"x", `{"text":"no"}`); code != http.StatusNotFound || said != "no_service" {
		t.Fatalf("a webhook nobody made: %d %s", code, said)
	}
	if code, said := post(hook, `{"text":""}`); code != http.StatusBadRequest || said != "no_text" {
		t.Fatalf("a webhook with no words: %d %s", code, said)
	}
	if code, said := post(hook, `{}`); code != http.StatusBadRequest || said != "invalid_payload" {
		t.Fatalf("a webhook told nothing to post: %d %s", code, said)
	}

	about := ok(t, call(t, routes, admin, "apps.info", map[string]string{"app_id": id}), "apps.info")["app"].(map[string]any)["credentials"].(map[string]any)
	client, secret := about["client_id"].(string), about["client_secret"].(string)
	asks := map[string]string{"client_id": client, "scope": "chat:write,commands", "redirect_uri": "https://app.test/back", "state": "s1"}
	if got := call(t, routes, member, "oauth.v2.ask", map[string]string{"client_id": client, "scope": "chat:write", "redirect_uri": "https://elsewhere.test/"}); got["error"] != "bad_redirect_uri" {
		t.Fatalf("a way back that isn't the app's: %v", got)
	}
	back, err := url.Parse(ok(t, call(t, routes, member, "oauth.v2.allow", asks), "allow")["redirect"].(string))
	if err != nil || back.Host != "app.test" || back.Query().Get("state") != "s1" {
		t.Fatalf("the way back: %v %v", back, err)
	}
	trade := map[string]string{"client_id": client, "client_secret": secret, "code": back.Query().Get("code"), "redirect_uri": "https://app.test/back"}
	wrong := map[string]string{"client_id": client, "client_secret": "no", "code": back.Query().Get("code"), "redirect_uri": "https://app.test/back"}
	if got := call(t, routes, "", "oauth.v2.access", wrong); got["error"] != "bad_client_secret" {
		t.Fatalf("a code traded without the secret: %v", got)
	}
	given := ok(t, call(t, routes, "", "oauth.v2.access", trade), "access")
	// Let in again for less by someone else, the app keeps what it was granted,
	// and the token it runs by goes on.
	if !strings.HasPrefix(given["access_token"].(string), "xoxb-") || !strings.HasPrefix(given["scope"].(string), "chat:write,commands,") || !strings.Contains(given["scope"].(string), "channels:history") {
		t.Fatalf("what a code trades for: %v", given)
	}
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": given["bot_user_id"].(string)}), "the bot in")
	ok(t, asToken(t, routes, first, "conversations.history", map[string]any{"channel": channel}), "the token it had")
	if got := call(t, routes, "", "oauth.v2.access", trade); got["error"] != "invalid_code" {
		t.Fatalf("a code traded twice: %v", got)
	}
}
