package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"leafen.org/leafen/internal/messenger/blockkit"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// serveResponse takes what an app posts to a response_url.
func (w *web) serveResponse(response http.ResponseWriter, request *http.Request) {
	answer := func(status int, body map[string]any) {
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.WriteHeader(status)
		_ = json.NewEncoder(response).Encode(body)
	}
	if request.Method != http.MethodPost {
		answer(http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "invalid_post_type"})
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(response, request.Body, mostHook))
	args := map[string]any{}
	if err != nil || json.Unmarshal(body, &args) != nil {
		answer(http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_payload"})
		return
	}
	apps, id := w.apps, request.PathValue("id")
	apps.mu.Lock()
	one, ok := apps.responses[id]
	if ok && (w.now().After(one.expires) || one.left == 0) {
		ok = false
		delete(apps.responses, id)
	}
	if ok {
		one.left--
	}
	apps.mu.Unlock()
	data := w.service.Data()
	if !ok || data == nil {
		answer(http.StatusNotFound, map[string]any{"ok": false, "error": "used_url"})
		return
	}
	installed, err := apps.installed(request.Context())
	if err == nil {
		err = slackapi.Refuse("app_not_installed")
		for _, app := range installed {
			if app.installation.ID == one.installation {
				err = w.respond(request.Context(), data, app, one, args)
			}
		}
	}
	refusal := &slackapi.Error{}
	switch {
	case errors.As(err, &refusal):
		answer(http.StatusOK, map[string]any{"ok": false, "error": refusal.Code})
	case err != nil:
		guard.Failed("app response address", err)
		answer(http.StatusInternalServerError, map[string]any{"ok": false, "error": "internal_error"})
	default:
		answer(http.StatusOK, map[string]any{"ok": true})
	}
}

// respond shows what an app said back: for the person alone (ephemeral, as
// it is unless it says in_channel), in the conversation, or in place of the
// message it was about.
func (w *web) respond(ctx context.Context, data *store.Store, one heardBy, to *responding, args map[string]any) error {
	bot := w.asBot(data, one)
	call := &slackapi.Call{Args: args, As: bot, Authed: true}
	channel, err := data.ChannelByPK(ctx, to.user, to.channel)
	if err != nil {
		return found(err, "channel_not_found")
	}
	if args["delete_original"] == true || args["delete_original"] == "true" {
		if to.ts == 0 {
			w.hide(to)
			return nil
		}
		return w.replace(ctx, bot, channel, to, nil)
	}
	if (args["replace_original"] == true || args["replace_original"] == "true") && (to.ts != 0 || to.ephemeral != "") {
		if to.ts == 0 {
			return w.showAlone(ctx, bot, channel, to, call, to.ephemeral)
		}
		return w.replace(ctx, bot, channel, to, call)
	}
	if arg(call, "response_type") == "in_channel" {
		_, err := w.postAs(ctx, bot, channel, call)
		return err
	}
	return w.showAlone(ctx, bot, channel, to, call, "")
}

// replace puts other words in the message something was pressed on, or (no
// call) takes it away.
func (w *web) replace(ctx context.Context, bot caller, channel store.Channel, to *responding, call *slackapi.Call) error {
	message, err := bot.data.Message(ctx, channel.PK, to.ts)
	if err != nil || message.Deleted || message.Bot != bot.bot {
		return errors.Join(found(err, "message_not_found"), slackapi.Refuse("message_not_found"))
	}
	if call == nil {
		return w.deleteMessage(ctx, bot, channel, message)
	}
	// The whole of it: what isn't given goes, where chat.update keeps it.
	_, err = w.editMessage(ctx, bot, channel, message, call, true)
	return err
}

// showAlone shows an app's words to one person in a conversation, by the app's
// name, kept nowhere but for pressing what is in them: in place of what was
// shown them before (at), where that was, or anew — in the thread it names, else
// in the conversation itself, wherever what was pressed is.
func (w *web) showAlone(ctx context.Context, bot caller, channel store.Channel, to *responding, call *slackapi.Call, at string) error {
	text, blocks, attachments, err := saidArg(call)
	if err != nil {
		return err
	}
	if at == "" {
		at = store.TS(w.now().UnixMicro())
	}
	people, err := bot.data.PeopleByPK(ctx, bot.workspace, []int64{bot.user.PK})
	if err != nil {
		return err
	}
	message := map[string]any{"type": "message", "subtype": "bot_message", "is_ephemeral": true, "channel": channel.ID, "channel_type": channelType(channel.Kind), "ts": at, "event_ts": at,
		"user": bot.user.ID, "bot_id": bot.bot, "text": text, "bot_profile": botProfile(bot.bot, people[bot.user.PK], bot.workspace.ID)}
	if blocks != "" {
		message["blocks"] = json.RawMessage(blocks)
	}
	if attachments != "" {
		message["attachments"] = json.RawMessage(attachments)
	}
	// What answers a press or a command is by the app's name, what its bot says of its own by the bot's.
	if to.installation != "" {
		app, err := bot.data.AppByID(ctx, bot.app)
		if err != nil {
			return err
		}
		message["username"] = app.Name
	}
	thread, _ := store.ParseTS(arg(call, "thread_ts"))
	if at == to.ephemeral && at != "" {
		thread = to.thread
	}
	if thread != 0 {
		message["thread_ts"] = store.TS(thread)
	}
	w.apps.keepAlone(at, shownAlone{app: bot.app, blocks: blocks, to: responding{installation: bot.installation.ID, user: to.user,
		account: to.account, channel: channel.PK, ephemeral: at, thread: thread}, message: message})
	w.live.Send([]string{to.account}, realtime.Event(message))
	return nil
}

// hide takes away what was shown one person alone.
func (w *web) hide(to *responding) {
	if to.ephemeral != "" {
		w.live.Send([]string{to.account}, realtime.Event{"type": "ephemeral_gone", "ts": to.ephemeral})
	}
}

// shownAlone is a message shown one person, kept for a while so what is in
// it can be pressed.
type shownAlone struct {
	app     string
	blocks  string
	to      responding
	message map[string]any
}

func (apps *apps) keepAlone(at string, one shownAlone) {
	now := apps.web.now()
	one.to.expires = now.Add(responseLife)
	apps.mu.Lock()
	defer apps.mu.Unlock()
	for key, old := range apps.alone {
		if now.After(old.to.expires) {
			delete(apps.alone, key)
		}
	}
	apps.alone[one.to.account+" "+at] = one
}

// drawnForOne is a message shown the caller alone, as something in it is
// pressed.
func (w *web) drawnForOne(ctx context.Context, me caller, at string) (drawn, error) {
	what := drawn{more: map[string]any{}}
	w.apps.mu.Lock()
	one, ok := w.apps.alone[me.account.UserID+" "+at]
	w.apps.mu.Unlock()
	if !ok {
		return what, slackapi.Refuse("message_not_found")
	}
	var err error
	if what.one, err = w.used(ctx, me, one.app); err != nil {
		return what, err
	}
	if what.blocks, err = blockkit.Read([]byte(one.blocks)); err != nil {
		return what, slackapi.Refuse("action_not_found")
	}
	what.container = map[string]any{"type": "message", "message_ts": at, "channel_id": one.message["channel"], "is_ephemeral": true}
	what.more["channel"], what.response = map[string]any{"id": one.message["channel"]}, one.to
	return what, nil
}

// chatPostEphemeral shows a message to one person in a conversation they
// are in.
func (w *web) chatPostEphemeral(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := appMe(call)
	if err != nil {
		return nil, err
	}
	channel, err := w.placeToPost(ctx, me, call)
	if err != nil {
		return nil, err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user"))
	if err != nil {
		return nil, found(err, "user_not_found")
	}
	theirs, err := me.data.ChannelByPK(ctx, person.PK, channel.PK)
	if err != nil || !theirs.IsMember {
		return nil, errors.Join(found(err, "user_not_in_channel"), slackapi.Refuse("user_not_in_channel"))
	}
	to := responding{user: person.PK, account: person.AccountID}
	if thread, ok := store.ParseTS(arg(call, "thread_ts")); ok {
		to.thread = thread
	}
	at := store.TS(w.now().UnixMicro())
	return slackapi.Answer(chatPostEphemeralAnswer{MessageTS: at}), w.showAlone(ctx, me, channel, &to, call, at)
}

// chatMeMessage is /me: what someone does, said of them.
func (w *web) chatMeMessage(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.placeToPost(ctx, me, call)
	if err != nil {
		return nil, err
	}
	return w.postAs(ctx, me, channel, call)
}
