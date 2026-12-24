package messenger

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// People's connections to an app's own service (the manifest's standardized
// sign-in): an app with features.user_connections shows Connect (or Manage
// connection) on its screens; pressed, the app hears user_connection with a
// trigger and opens the connect window (apps.user.connection.requestAuth),
// whose Connect and Disconnect it hears as block_actions; it says who is
// connected (apps.user.connection.update, bulkUpdate) and is asked, at most
// once an hour a person, of one it never said
// (user_connection_status_requested). The screen's side is the messenger's own:
// apps.userConnection.status, .connect and .press.

// connectionsAskEvery is how often an app is asked of one person.
const connectionsAskEvery = time.Hour

func (w *web) registerConnections(api *slackapi.API) {
	api.Handle(appsUserConnectionUpdateMethod, changing(w.connectionUpdate))
	api.Handle(appsUserConnectionBulkUpdateMethod, changing(w.connectionBulkUpdate))
	api.Handle(appsUserConnectionRequestAuthMethod, changing(w.connectionRequestAuth))
	api.Handle(appsUserConnectionStatusMethod, reading(w.userConnectionStatus))
	api.Handle(appsUserConnectionConnectMethod, changing(w.userConnectionConnect))
	api.Handle(appsUserConnectionPressMethod, changing(w.userConnectionPress))
	api.Handle(appsUserConnectionListMethod, reading(w.userConnectionList))
}

// connecting is the app a call's token is of, when it uses standardized
// sign-in (or hears user_connection); one that doesn't is told so as Slack's
// requestAuth says it.
func (w *web) connecting(ctx context.Context, call *slackapi.Call) (caller, heardBy, error) {
	me, err := appMe(call)
	if err != nil {
		return me, heardBy{}, err
	}
	one, err := w.used(ctx, me, me.app)
	if err != nil {
		return me, one, slackapi.Refuse("app_not_found")
	}
	hears, _ := one.manifest.Hears("user_connection")
	if connections := one.manifest.Features.UserConnections; !hears && (connections == nil || !connections.Enabled) {
		return me, one, slackapi.Refuse("user_connections_not_enabled")
	}
	return me, one, nil
}

// setConnection keeps a person's connection to an app and tells their
// screens.
func (w *web) setConnection(ctx context.Context, me caller, app, id, status, provider string) error {
	person, err := me.data.PersonByID(ctx, me.workspace, id)
	if err != nil || person.Role == "" {
		return slackapi.Refuse("user_not_found")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetAppConnection(app, person.PK, status, provider, w.now().Unix())
	}); err != nil {
		return err
	}
	if person.AccountID != "" {
		event := appConnectionChangedEventWire{Type: appConnectionChangedEvent, AppID: app, Status: status}
		if provider != "" {
			event.Provider = json.RawMessage(provider)
		}
		w.live.Send([]string{person.AccountID}, realtime.Event(slackapi.Fields(event)))
	}
	return nil
}

func (w *web) connectionUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.connecting(ctx, call)
	if err != nil {
		return nil, err
	}
	status := arg(call, "status")
	if status != "connected" && status != "disconnected" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	return slackapi.Result{}, w.setConnection(ctx, me, one.app.ID, arg(call, "user_id"), status, "")
}

func (w *web) connectionBulkUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.connecting(ctx, call)
	if err != nil {
		return nil, err
	}
	var connected, disconnected []string
	if _, err := structured(call, "connected_user_ids", &connected); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if _, err := structured(call, "disconnected_user_ids", &disconnected); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	switch total := len(connected) + len(disconnected); {
	case total == 0:
		return nil, slackapi.Refuse("no_user_ids")
	case total > 1000:
		return nil, slackapi.Refuse("too_many_users")
	}
	changed, failures := []string{}, []appConnectionFailureWire{}
	for status, ids := range map[string][]string{"connected": connected, "disconnected": disconnected} {
		for _, id := range ids {
			if err := w.setConnection(ctx, me, one.app.ID, id, status, ""); err != nil {
				code := "internal_error"
				if refused, ok := err.(*slackapi.Error); ok {
					code = refused.Code
				}
				failures = append(failures, appConnectionFailureWire{UserID: id, Error: code})
				continue
			}
			changed = append(changed, id)
		}
	}
	return slackapi.Answer(appConnectionsBulkUpdateAnswer{ChangedUserIDs: changed, Failures: failures}), nil
}

// onHost says whether an address is at one of an app's sign-in hosts or
// their subdomains.
func onHost(address string, hosts []string) bool {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" && parsed.Scheme != "http" {
		return false
	}
	host := parsed.Hostname()
	for _, one := range hosts {
		if host == one || strings.HasSuffix(host, "."+one) {
			return true
		}
	}
	return false
}

func (w *web) connectionRequestAuth(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.connecting(ctx, call)
	if err != nil {
		return nil, err
	}
	connections := one.manifest.Features.UserConnections
	if connections == nil || !connections.Enabled {
		return nil, slackapi.Refuse("user_connections_not_enabled")
	}
	provider := map[string]any{}
	if given, err := structured(call, "primary_provider", &provider); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if _, set := provider["is_connected"].(bool); !set || provider["value"] == nil || provider["name"] == nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// Its own hosts, and the domains its administrators allow (admin.apps.config.set).
	allowed, err := me.data.AdminAppConfigOf(ctx, one.app.ID, one.app.Org)
	if err != nil {
		return nil, err
	}
	for name, refusal := range map[string]string{"auth_url": "auth_url_host_not_registered", "disconnect_url": "disconnect_url_host_not_registered"} {
		if address, _ := provider[name].(string); address != "" && (!onHost(address, connections.Hosts) || len(allowed.URLs) > 0 && !onHost(address, allowed.URLs)) {
			return nil, slackapi.Refuse(refusal)
		}
	}
	kept, err := json.Marshal(provider)
	if err != nil {
		return nil, err
	}
	status := "disconnected"
	if provider["is_connected"] == true {
		status = "connected"
	}
	if id := arg(call, "trigger_id"); id != "" {
		pressed, err := w.apps.takeTrigger(id, one.installation.ID)
		if err != nil {
			return nil, err
		}
		if err := w.connectsApps(ctx, me, pressed.user); err != nil {
			return nil, err
		}
		people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{pressed.user})
		if err != nil {
			return nil, err
		}
		if err := w.setConnection(ctx, me, one.app.ID, people[pressed.user].ID, status, string(kept)); err != nil {
			return nil, err
		}
		// The connect window opens on the screen that pressed.
		w.live.Send([]string{pressed.account}, realtime.Event(slackapi.Fields(appConnectWindowEventWire{Type: appConnectWindowEvent, AppID: one.app.ID, AppName: one.app.Name,
			Provider: json.RawMessage(kept)})))
		return slackapi.Result{}, nil
	}
	if id := arg(call, "user_id"); id != "" {
		return slackapi.Result{}, w.setConnection(ctx, me, one.app.ID, id, status, string(kept))
	}
	return nil, slackapi.Refuse("missing_target")
}

// connectionsApp is an installed app with standardized sign-in, as a person
// uses it.
func (w *web) connectionsApp(ctx context.Context, call *slackapi.Call) (caller, heardBy, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, heardBy{}, err
	}
	one, err := w.used(ctx, me, arg(call, "app_id"))
	if err != nil {
		return me, one, err
	}
	if connections := one.manifest.Features.UserConnections; connections == nil || !connections.Enabled {
		return me, one, slackapi.Refuse("user_connections_not_enabled")
	}
	return me, one, nil
}

// userConnectionStatus is whether the caller is connected to an app; one the
// app never said is asked of it, once an hour.
func (w *web) userConnectionStatus(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.connectionsApp(ctx, call)
	if err != nil {
		return nil, err
	}
	kept, err := me.data.AppConnectionOf(ctx, one.app.ID, me.user.PK)
	if err != nil {
		return nil, err
	}
	now := w.now()
	if kept.Status == "" && now.Sub(time.Unix(kept.AskedAt, 0)) >= connectionsAskEvery {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.AskedAppConnection(one.app.ID, me.user.PK, now.Unix()) }); err != nil {
			return nil, err
		}
		w.apps.tell(ctx, one, realtime.Event{"type": "user_connection_status_requested", "user": me.user.ID, "event_ts": store.TS(now.UnixMicro())}, one.bot.ID, true)
	}
	answer := appConnectionStatusAnswer{Status: kept.Status}
	if kept.Provider != "" {
		answer.Provider = json.RawMessage(kept.Provider)
	}
	return slackapi.Answer(answer), nil
}

// userConnectionConnect is the caller pressing Connect (or Manage
// connection): the app hears user_connection with a trigger for its window.
func (w *web) userConnectionConnect(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.connectionsApp(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.connectsApps(ctx, me, me.user.PK); err != nil {
		return nil, err
	}
	trigger := w.apps.newTrigger(trigger{user: me.user.PK, account: me.account.UserID, installation: one.installation.ID, screen: arg(call, "screen")})
	w.apps.tell(ctx, one, realtime.Event{"type": "user_connection", "subtype": "connect", "user": me.user.ID, "trigger_id": trigger,
		"event_ts": store.TS(w.now().UnixMicro())}, one.bot.ID, true)
	return slackapi.Result{}, nil
}

// userConnectionPress is the connect window's Connect or Disconnect, told
// the app as Slack's block_actions.
func (w *web) userConnectionPress(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.connectionsApp(ctx, call)
	if err != nil {
		return nil, err
	}
	action := arg(call, "action_id")
	if action != "auth_provider_connect" && action != "auth_provider_disconnect" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	payload := w.interaction(me, one, "block_actions", "", call)
	payload["container"] = map[string]any{"type": "view", "view_id": "auth_provider"}
	payload["actions"] = []any{map[string]any{"type": "button", "action_id": action, "value": arg(call, "value"), "action_ts": store.TS(w.now().UnixMicro())}}
	_, err = w.interact(ctx, one, payload, one.manifest.Settings.Interactivity.URL)
	return slackapi.Result{}, err
}
