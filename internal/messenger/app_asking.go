package messenger

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// Telling an app of what someone did with what it drew, as the Web API tells
// it: at its address, over its connection (Socket Mode), or to the function
// that drew it where its functions run on the server.

// interaction begins what an app is told of something someone did, on which
// of their screens the call says (screen), where a window it opens shows.
func (w *web) interaction(me caller, one heardBy, kind, over string, call *slackapi.Call) map[string]any {
	return map[string]any{"type": kind, "team": map[string]any{"id": me.workspace.ID, "domain": me.workspace.Domain}, "enterprise": map[string]any{"id": me.workspace.Org, "name": w.orgNamed(context.Background(), me)},
		"user":       map[string]any{"id": me.user.ID, "username": strings.ToLower(me.account.Name), "name": me.account.Name, "team_id": me.workspace.ID},
		"api_app_id": one.app.ID, "token": one.app.ClientID, "is_enterprise_install": one.installation.Workspace == "",
		"trigger_id": w.apps.newTrigger(trigger{user: me.user.PK, account: me.account.UserID, installation: one.installation.ID, over: over, screen: arg(call, "screen")})}
}

// interact tells an app of something someone did and answers what it says
// to it; it has three seconds, as an app written for the Web API expects, and a
// function run on the server ten.
func (w *web) interact(ctx context.Context, one heardBy, payload map[string]any, address string) (json.RawMessage, error) {
	// It hears of the message pressed as it reads it itself.
	data := w.service.Data()
	if data == nil {
		return nil, slackapi.Refuse("service_unavailable")
	}
	payload, err := namedTo(ctx, data.Within(one.installation.Workspace), one.installation.BotUser, payload)
	if err != nil {
		return nil, err
	}
	whole, err := slackapi.Whole(payload, w.origin(), Prefix)
	if err != nil {
		return nil, err
	}
	if one.manifest.Hosted() {
		// The function that drew it answers, run on the server.
		return w.hostedInteract(ctx, one, payload, whole)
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
