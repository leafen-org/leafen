package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/blockkit"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What people do with what apps drew, as Slack tells apps of it: a button
// pressed or something chosen (block_actions), a window sent in
// (view_submission) or closed, a command written (/deploy), a shortcut
// picked, a menu asking what to offer (block_suggestion). The screens' own
// methods here tell it to the app and show what it answers.
func (w *web) registerInteractions(api *slackapi.API) {
	api.Handle("views.open", changing(w.viewsOpen))
	api.Handle("views.push", changing(w.viewsPush))
	api.Handle("views.update", changing(w.viewsUpdate))
	api.Handle("views.publish", changing(w.viewsPublish))
	api.Handle(chatPostEphemeralMethod, changing(w.chatPostEphemeral))
	api.Handle(chatMeMessageMethod, changing(w.chatMeMessage))
	api.Handle("apps.connections.open", slackapi.Method{Authed: true, Effect: slackapi.Changing, Run: w.appsConnectionsOpen(api)})
	api.Handle("apps.actions.run", changing(w.actionsRun))
	api.Handle("apps.options.load", reading(w.optionsLoad))
	api.Handle("apps.views.submit", changing(w.viewsSubmit))
	api.Handle("apps.views.close", changing(w.viewsClose))
	api.Handle("apps.commands.run", changing(w.commandsRun))
	api.Handle("apps.shortcuts.run", changing(w.shortcutsRun))
	api.Handle("apps.home.open", changing(w.homeOpen))
	api.Handle("apps.events.verify", changing(w.eventsVerify))
	api.Handle("oauth.v2.access", slackapi.Method{Effect: slackapi.Changing, Run: w.oauthAccess})
	api.Handle("oauth.v2.beginShortTokenRotation", slackapi.Method{Effect: slackapi.Changing, Run: w.beginShortRotation})
	api.Handle("oauth.v2.exchange", slackapi.Method{Effect: slackapi.Changing, Run: w.oauthExchange})
	api.Handle("oauth.v2.user.access", slackapi.Method{Effect: slackapi.Changing, Run: w.oauthUserAccess})
	api.Handle("openid.connect.token", slackapi.Method{Effect: slackapi.Changing, Run: w.openidToken})
	api.Handle("openid.connect.userInfo", reading(w.openidUserInfo))
	api.Handle("oauth.v2.completeShortTokenRotation", slackapi.Method{Effect: slackapi.Changing, Run: w.completeShortRotation})
	api.Handle("oauth.v2.ask", reading(w.oauthAsk))
	api.Handle("oauth.v2.allow", changing(w.oauthAllow))
	api.Handle("auth.revoke", changing(w.authRevoke))
}

const (
	// responseLife and mostResponses are how long and how often a
	// response_url answers, as Slack's.
	responseLife  = 30 * time.Minute
	mostResponses = 5
)

// responding is where a response_url posts: what someone did, where, and
// the message they did it on.
type responding struct {
	installation string
	user         int64
	account      string
	channel      int64
	// ts is the message pressed, 0 for a command's; ephemeral one that only
	// the person sees, by its time as it was shown.
	ts        int64
	ephemeral string
	thread    int64
	left      int
	expires   time.Time
}

// newResponse makes a response_url, its path alone.
func (apps *apps) newResponse(one responding) string {
	now := apps.web.now()
	one.left, one.expires = mostResponses, now.Add(responseLife)
	id := newSecret("", 20)
	apps.mu.Lock()
	defer apps.mu.Unlock()
	for key, old := range apps.responses {
		if now.After(old.expires) {
			delete(apps.responses, key)
		}
	}
	apps.responses[id] = &one
	return Prefix + "actions/" + id
}

// used finds an installed app of the caller's workspace as someone uses it.
func (w *web) used(ctx context.Context, me caller, app string) (heardBy, error) {
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return heardBy{}, err
	}
	for _, one := range installed {
		if one.app.ID == app && one.installation.Org == me.workspace.Org && (one.installation.Workspace == "" || one.installation.Workspace == me.workspace.ID) {
			// A person outside who its manager let use it finds it not there.
			if me.app == "" && me.bot == "" && (!w.mayUse(ctx, me, app) || !w.adminLetsUse(ctx, me, app)) {
				break
			}
			return one, nil
		}
	}
	return heardBy{}, slackapi.Refuse("app_not_installed")
}

// interaction begins what an app is told of something someone did, on which
// of their screens the call says (screen), where a window it opens shows.
func (w *web) interaction(me caller, one heardBy, kind, over string, call *slackapi.Call) map[string]any {
	return map[string]any{"type": kind, "team": map[string]any{"id": me.workspace.ID, "domain": me.workspace.Domain}, "enterprise": map[string]any{"id": me.workspace.Org, "name": w.orgNamed(context.Background(), me)},
		"user":       map[string]any{"id": me.user.ID, "username": strings.ToLower(me.account.Name), "name": me.account.Name, "team_id": me.workspace.ID},
		"api_app_id": one.app.ID, "token": one.app.ClientID, "is_enterprise_install": one.installation.Workspace == "",
		"trigger_id": w.apps.newTrigger(trigger{user: me.user.PK, account: me.account.UserID, installation: one.installation.ID, over: over, screen: arg(call, "screen")})}
}

// interact tells an app of something someone did and answers what it says
// to it; it has three seconds, as Slack gives.
func (w *web) interact(ctx context.Context, one heardBy, payload map[string]any, address string) (json.RawMessage, error) {
	whole, err := slackapi.Whole(payload, w.origin(), Prefix)
	if err != nil {
		return nil, err
	}
	if one.app.Socket {
		answer, err := w.apps.ask(ctx, one.app.ID, map[string]any{"type": "interactive", "payload": whole, "accepts_response_payload": true})
		return answer, appRefusal(err)
	}
	if address == "" {
		return nil, slackapi.Refuse("app_not_listening")
	}
	raw, err := json.Marshal(whole)
	if err != nil {
		return nil, err
	}
	answer, err := w.request(ctx, one.app, address, "application/x-www-form-urlencoded", []byte(url.Values{"payload": {string(raw)}}.Encode()), nil)
	if err == nil && answer.status != http.StatusOK {
		err = errNotAnswer
	}
	return answer.body, appRefusal(err)
}

func appRefusal(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errNoSocket), errors.Is(err, errNotPublic):
		return slackapi.Refuse("app_not_listening")
	}
	return slackapi.Refuse("app_did_not_answer")
}

// pressed is the message or window something was pressed in, as the app that
// drew it is told it.
type drawn struct {
	one       heardBy
	container map[string]any
	blocks    []blockkit.Block
	more      map[string]any
	response  responding
	view      store.View
}

// drawnBy finds what a press names: a bot's message, or a window or home of
// an app's that is the caller's.
func (w *web) drawnBy(ctx context.Context, me caller, call *slackapi.Call) (drawn, error) {
	what := drawn{more: map[string]any{}}
	if id := arg(call, "view_id"); id != "" {
		view, err := me.data.ViewByID(ctx, id)
		if err != nil || view.User != me.user.PK || view.Closed {
			return what, errors.Join(found(err, "view_not_found"), slackapi.Refuse("view_not_found"))
		}
		installation, err := me.data.InstallationByID(ctx, view.Installation)
		if err != nil {
			return what, found(err, "app_not_installed")
		}
		if what.one, err = w.used(ctx, me, installation.App); err != nil {
			return what, err
		}
		what.view = view
		object := w.viewObject(view, installation, me.workspace)
		what.container, what.more["view"] = map[string]any{"type": "view", "view_id": view.ID}, object
		raw, err := json.Marshal(object["blocks"])
		if err != nil {
			return what, err
		}
		what.blocks, err = blockkit.Read(raw)
		return what, err
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return what, err
	}
	if !channel.IsMember && channel.Kind != "public" || message.Bot == "" {
		return what, slackapi.Refuse("message_not_found")
	}
	installation, err := me.data.InstallationOfBot(ctx, message.Bot)
	if err != nil {
		return what, found(err, "app_not_installed")
	}
	if what.one, err = w.used(ctx, me, installation.App); err != nil {
		return what, err
	}
	if what.blocks, err = blockkit.Read([]byte(message.Blocks)); err != nil {
		what.blocks = nil
	}
	// The blocks of its attachments count too.
	attachments := []struct {
		Blocks json.RawMessage `json:"blocks"`
	}{}
	if json.Unmarshal([]byte(message.Attachments), &attachments) == nil {
		for _, attachment := range attachments {
			if inner, err := blockkit.Read(attachment.Blocks); err == nil {
				what.blocks = append(what.blocks, inner...)
			}
		}
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{message}))
	if err != nil {
		return what, err
	}
	what.container = map[string]any{"type": "message", "message_ts": store.TS(message.TS), "channel_id": channel.ID, "is_ephemeral": false}
	what.more["message"], what.more["channel"] = messageObject(message, people, me.workspace.ID), map[string]any{"id": channel.ID, "name": channel.Name}
	what.response = responding{installation: what.one.installation.ID, user: me.user.PK, account: me.account.UserID, channel: channel.PK, ts: message.TS, thread: message.ThreadTS}
	// A message a step of a workflow sent goes on being of that step.
	said := map[string]string{}
	if json.Unmarshal([]byte(message.Metadata), &said) == nil && said["function"] != "" && call.Method == "apps.actions.run" {
		for name, value := range w.functionData(ctx, me.data, what.one, said["function"]) {
			what.more[name] = value
		}
	}
	return what, nil
}

// actionsRun tells an app what someone pressed or chose of what it drew.
// The screen gives the action as it stands (action) and what every input
// beside it holds (state).
func (w *web) actionsRun(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	action, state := map[string]any{}, map[string]any{}
	if given, err := structured(call, "action", &action); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if _, err := structured(call, "state", &state); err != nil {
		return nil, err
	}
	var what drawn
	if hidden := arg(call, "ephemeral"); hidden != "" {
		what, err = w.drawnForOne(ctx, me, hidden)
	} else {
		what, err = w.drawnBy(ctx, me, call)
	}
	if err != nil {
		return nil, err
	}
	blockID, _ := action["block_id"].(string)
	actionID, _ := action["action_id"].(string)
	element, ok := blockkit.Find(what.blocks, blockID, actionID)
	if !ok {
		return nil, slackapi.Refuse("action_not_found")
	}
	// What it is, and a button's value, are the app's own, not the screen's.
	for _, name := range []string{"type", "text", "value", "style", "url"} {
		delete(action, name)
		if own, has := element[name]; has {
			action[name] = own
		}
	}
	action["action_ts"] = store.TS(w.now().UnixMicro())
	payload := w.interaction(me, what.one, "block_actions", what.view.ID, call)
	payload["container"], payload["actions"] = what.container, []any{action}
	for name, value := range what.more {
		payload[name] = value
	}
	if what.view.ID != "" {
		payload["view"].(map[string]any)["state"] = map[string]any{"values": state}
	} else {
		payload["state"] = map[string]any{"values": state}
		payload["response_url"] = w.origin() + w.apps.newResponse(what.response)
	}
	_, err = w.interact(ctx, what.one, payload, what.one.manifest.Settings.Interactivity.URL)
	return slackapi.Result{}, err
}

// optionsLoad asks an app what a menu of its offers for what is typed.
func (w *web) optionsLoad(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	what, err := w.drawnBy(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if _, ok := blockkit.Find(what.blocks, arg(call, "block_id"), arg(call, "action_id")); !ok {
		return nil, slackapi.Refuse("action_not_found")
	}
	payload := w.interaction(me, what.one, "block_suggestion", "", call)
	payload["container"], payload["block_id"], payload["action_id"], payload["value"] = what.container, arg(call, "block_id"), arg(call, "action_id"), arg(call, "value")
	for name, value := range what.more {
		payload[name] = value
	}
	address := what.one.manifest.Settings.Interactivity.Options
	if address == "" {
		address = what.one.manifest.Settings.Interactivity.URL
	}
	answer, err := w.interact(ctx, what.one, payload, address)
	if err != nil {
		return nil, err
	}
	offered := struct {
		Options []any `json:"options"`
		Groups  []any `json:"option_groups"`
	}{}
	if json.Unmarshal(answer, &offered) != nil {
		return nil, slackapi.Refuse("app_did_not_answer")
	}
	return slackapi.Result{"options": offered.Options, "option_groups": offered.Groups}, nil
}

// viewsSubmit sends in a window: its app says it is done, what is wrong, or
// what to show next.
func (w *web) viewsSubmit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	what, err := w.drawnBy(ctx, me, call)
	if err != nil || what.view.Kind != "modal" {
		return nil, errors.Join(err, slackapi.Refuse("view_not_found"))
	}
	state := map[string]any{}
	if _, err := structured(call, "state", &state); err != nil {
		return nil, err
	}
	payload := w.interaction(me, what.one, "view_submission", what.view.ID, call)
	view := what.more["view"].(map[string]any)
	view["state"] = map[string]any{"values": state}
	payload["view"], payload["response_urls"] = view, []any{}
	answer, err := w.interact(ctx, what.one, payload, what.one.manifest.Settings.Interactivity.URL)
	if err != nil {
		return nil, err
	}
	said := struct {
		Action string            `json:"response_action"`
		Errors map[string]string `json:"errors"`
		View   map[string]any    `json:"view"`
	}{}
	if len(strings.TrimSpace(string(answer))) > 0 && json.Unmarshal(answer, &said) != nil {
		return nil, slackapi.Refuse("app_did_not_answer")
	}
	bot := w.asBot(me.data, what.one)
	switch said.Action {
	case "errors":
		return slackapi.Result{"errors": said.Errors}, nil
	case "update", "push":
		if err := checkView(said.View, "modal"); err != nil {
			return nil, slackapi.Refuse("app_did_not_answer")
		}
		if said.Action == "push" {
			_, err = w.placeView(ctx, bot, said.View, me.user.PK, me.account.UserID, what.view.ID, arg(call, "screen"), true)
		} else {
			_, err = w.redraw(ctx, bot, what.view, said.View)
		}
		return slackapi.Result{}, err
	}
	return slackapi.Result{"closed": true, "cleared": said.Action == "clear"}, w.closeView(ctx, me, what.view, said.Action == "clear")
}

// closeView closes a window on its person's screens.
func (w *web) closeView(ctx context.Context, me caller, view store.View, whole bool) error {
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.CloseView(view.ID, view.Root, whole, w.now()) }); err != nil {
		return err
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "view_closed", "view_id": view.ID, "root_view_id": view.Root, "whole": whole})
	return nil
}

func (w *web) viewsClose(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	what, err := w.drawnBy(ctx, me, call)
	if err != nil {
		return nil, err
	}
	object := what.more["view"].(map[string]any)
	whole := flag(call, "whole") || object["clear_on_close"] == true
	if err := w.closeView(ctx, me, what.view, whole); err != nil {
		return nil, err
	}
	if object["notify_on_close"] == true {
		payload := w.interaction(me, what.one, "view_closed", "", call)
		payload["view"], payload["is_cleared"] = object, whole
		// Nothing waits on what the app says to it.
		_, _ = w.interact(ctx, what.one, payload, what.one.manifest.Settings.Interactivity.URL)
	}
	return slackapi.Result{}, nil
}

// commandsRun runs an app's command for whoever wrote it.
func (w *web) commandsRun(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	commands, _, err := me.data.Commands(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	// A code channel's agents' own commands come first there; app_id picks
	// between two of one name.
	commands = append(w.agentCommandsIn(ctx, me, channel), commands...)
	at := slices.IndexFunc(commands, func(one store.SlashCommand) bool {
		return one.Command == arg(call, "command") && (arg(call, "app_id") == "" || one.App == arg(call, "app_id"))
	})
	if at < 0 {
		return nil, slackapi.Refuse("unknown_command")
	}
	one, err := w.used(ctx, me, commands[at].App)
	if err != nil {
		return nil, err
	}
	// A channel its administrators keep it out of takes none of its commands.
	if !w.adminLetsIn(ctx, me, one.app.ID, channel.ID) {
		return nil, slackapi.Refuse("restricted_action")
	}
	answering := responding{installation: one.installation.ID, user: me.user.PK, account: me.account.UserID, channel: channel.PK}
	name := channel.Name
	if channel.Kind == "im" || channel.Kind == "mpim" {
		name = "directmessage"
	}
	fields := map[string]string{"token": one.app.ClientID, "team_id": me.workspace.ID, "team_domain": me.workspace.Domain, "enterprise_id": me.workspace.Org, "enterprise_name": w.orgNamed(ctx, me),
		"channel_id": channel.ID, "channel_name": name, "user_id": me.user.ID, "user_name": strings.ToLower(me.account.Name), "command": commands[at].Command, "text": arg(call, "text"),
		"api_app_id": one.app.ID, "is_enterprise_install": "false", "response_url": w.origin() + w.apps.newResponse(answering),
		"trigger_id": w.apps.newTrigger(trigger{user: me.user.PK, account: me.account.UserID, installation: one.installation.ID, screen: arg(call, "screen")})}
	if !commands[at].Escapes {
		// As it was written: names, not how they are kept.
		fields["text"] = w.service.plain(ctx, me.data, me.workspace.Org, fields["text"])
	}
	var answer []byte
	kind := "application/json"
	if one.app.Socket {
		said, err := w.apps.ask(ctx, one.app.ID, map[string]any{"type": "slash_commands", "payload": fields, "accepts_response_payload": true})
		if err != nil {
			return nil, appRefusal(err)
		}
		answer = said
	} else {
		form := url.Values{}
		for field, value := range fields {
			form.Set(field, value)
		}
		said, err := w.request(ctx, one.app, commands[at].URL, "application/x-www-form-urlencoded", []byte(form.Encode()), nil)
		if err != nil || said.status != http.StatusOK {
			return nil, appRefusal(errors.Join(err, errNotAnswer))
		}
		answer, kind = said.body, said.header.Get("Content-Type")
	}
	args := map[string]any{}
	// Nothing to say comes as nothing, or as an empty answer of any shape.
	if text := strings.TrimSpace(string(answer)); slices.Contains([]string{"", "null", `""`, "{}"}, text) {
		return slackapi.Result{}, nil
	} else if !strings.HasPrefix(kind, "application/json") || json.Unmarshal(answer, &args) != nil {
		args = map[string]any{"text": text}
	}
	return slackapi.Result{}, w.respond(ctx, me.data, one, &answering, args)
}

// shortcutsRun tells an app one of its shortcuts was picked: anywhere, or
// on a message.
func (w *web) shortcutsRun(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	_, shortcuts, err := me.data.Commands(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(shortcuts, func(one store.Shortcut) bool {
		return one.App == arg(call, "app_id") && one.Callback == arg(call, "callback_id")
	})
	if at < 0 {
		return nil, slackapi.Refuse("shortcut_not_found")
	}
	one, err := w.used(ctx, me, shortcuts[at].App)
	if err != nil {
		return nil, err
	}
	kind := "shortcut"
	if shortcuts[at].Kind == "message" {
		kind = "message_action"
	}
	payload := w.interaction(me, one, kind, "", call)
	payload["callback_id"], payload["action_ts"] = shortcuts[at].Callback, store.TS(w.now().UnixMicro())
	if kind == "message_action" {
		channel, message, err := w.message(ctx, me, call, "ts")
		if err != nil {
			return nil, err
		}
		people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{message}))
		if err != nil {
			return nil, err
		}
		payload["message"], payload["message_ts"], payload["channel"] = messageObject(message, people, me.workspace.ID), store.TS(message.TS), map[string]any{"id": channel.ID, "name": channel.Name}
		payload["response_url"] = w.origin() + w.apps.newResponse(responding{installation: one.installation.ID, user: me.user.PK, account: me.account.UserID, channel: channel.PK})
	}
	_, err = w.interact(ctx, one, payload, one.manifest.Settings.Interactivity.URL)
	return slackapi.Result{}, err
}

// homeOpen is an app's home as someone opens it: what it drew last, and the
// app told (app_home_opened), which may draw it anew.
func (w *web) homeOpen(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	one, err := w.used(ctx, me, arg(call, "app_id"))
	if err != nil {
		return nil, err
	}
	result := slackapi.Result{}
	view, err := me.data.HomeView(ctx, one.installation.ID, me.user.PK)
	if err == nil {
		result["view"] = w.viewObject(view, one.installation, me.workspace)
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	w.tellHomeOpened(ctx, me, one, arg(call, "tab"), result["view"])
	// An agent hears what its person was looking at as they came to it.
	if one.manifest.Features.Agent != nil && arg(call, "tab") == "messages" {
		w.agentContext(ctx, me, one, arg(call, "context_channel_id"))
	}
	return result, nil
}

// agentContext tells an agent what its person is looking at, as Slack's
// app_context_changed: the conversation they came from, when they may read
// it, else nothing.
func (w *web) agentContext(ctx context.Context, me caller, one heardBy, channel string) {
	if asBot, _ := one.manifest.Hears("app_context_changed"); !asBot {
		return
	}
	context := map[string]any{}
	if channel != "" {
		if place, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, channel); err == nil && readable(me, place) {
			context["entities"] = []map[string]any{{"type": "slack#/types/channel_id", "value": place.ID, "team_id": me.workspace.ID}}
		}
	}
	w.apps.tell(ctx, one, realtime.Event{"type": "app_context_changed", "user": me.user.ID, "context": context, "event_ts": store.TS(w.now().UnixMicro())}, one.bot.ID, true)
}

func (w *web) eventsVerify(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	_, app, manifest, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	if manifest.Settings.Events.URL == "" {
		return nil, slackapi.Refuse("no_request_url")
	}
	if why := w.apps.verify(ctx, app, manifest.Settings.Events.URL); why != "" {
		return nil, slackapi.Refuse(why)
	}
	return slackapi.Result{}, nil
}
