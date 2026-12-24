package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Incoming webhooks and installing by an address: a tool that posts to a Slack
// webhook posts here by its address alone, and an app that others install is
// installed through the same steps of OAuth.

// webhook makes an address that posts in a conversation as an app, a line there
// saying who put it in (bot_add).
func (w *web) webhook(ctx context.Context, me caller, installation store.Installation, channel store.Channel) (incomingWebhookWire, error) {
	one := store.Webhook{Installation: installation.ID, Conversation: channel.PK, CreatedBy: me.user.PK, CreatedAt: w.now().Unix()}
	var err error
	if one.ID, err = ids.New(ids.Bot); err != nil {
		return incomingWebhookWire{}, err
	}
	app, err := me.data.AppByID(ctx, installation.App)
	if err != nil {
		return incomingWebhookWire{}, err
	}
	secret, settings := newSecret("", 12), Prefix+"client/"+me.workspace.ID+"/platform/apps/"+installation.App
	if _, err := w.saySet(ctx, me, channel, func(writer *store.Writer) error { return writer.AddWebhook(one, secret) },
		"bot_add", "added an integration to this channel: <"+w.origin()+settings+"|"+escapedText.Replace(app.Name)+">", map[string]string{"name": app.Name}); err != nil {
		return incomingWebhookWire{}, err
	}
	// One over the whole organization posts by the workspace the channel is
	// in, which may be another of the organization's than the caller's.
	team := me.workspace.ID
	if installation.Workspace == "" && len(channel.Workspaces) > 0 && !slices.Contains(channel.Workspaces, team) {
		team = channel.Workspaces[0]
	}
	return incomingWebhookWire{ID: one.ID, URL: Prefix + "services/" + team + "/" + one.ID + "/" + secret, Channel: "#" + channel.Name, ChannelID: channel.ID,
		ConfigurationURL: settings}, nil
}

func (w *web) appsWebhooksCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	installation, err := me.data.InstallationIn(ctx, app.ID, me.workspace)
	if err != nil {
		return nil, found(err, "app_not_installed")
	}
	if !slices.Contains(installation.BotScopes, "incoming-webhook") {
		return nil, slackapi.Refuse("missing_scope")
	}
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, arg(call, "channel"))
	if err != nil || channel.Archived || !channel.IsMember && channel.Kind != "public" {
		return nil, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
	}
	hook, err := w.webhook(ctx, me, installation, channel)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(webhookCreateAnswer{Webhook: hook}), nil
}

func (w *web) appsWebhooksDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	installation, err := me.data.InstallationIn(ctx, app.ID, me.workspace)
	if err != nil {
		return nil, found(err, "app_not_installed")
	}
	hooks, err := me.data.Webhooks(ctx, installation.ID)
	if err != nil {
		return nil, err
	}
	id := arg(call, "webhook_id")
	if !slices.ContainsFunc(hooks, func(one store.Webhook) bool { return one.ID == id }) {
		return nil, slackapi.Refuse("webhook_not_found")
	}
	return slackapi.Result{}, me.data.Write(ctx, func(writer *store.Writer) error { return writer.RevokeWebhook(id, w.now()) })
}

// webhookPosts is what a message sent to an incoming webhook's address is
// posted as: an integration's line (bot_message).
const webhookPosts = "incoming-webhook"

// serveWebhook posts what is sent to an incoming webhook's address, answering
// in plain words, as a tool that posts to one expects.
func (w *web) serveWebhook(response http.ResponseWriter, request *http.Request) {
	answer := func(status int, words string) {
		response.Header().Set("Content-Type", "text/html; charset=utf-8")
		response.WriteHeader(status)
		_, _ = io.WriteString(response, words)
	}
	if request.Method != http.MethodPost {
		answer(http.StatusMethodNotAllowed, "invalid_request")
		return
	}
	data := w.service.Data()
	if data == nil {
		answer(http.StatusServiceUnavailable, "service_unavailable")
		return
	}
	ctx := request.Context()
	hook, err := data.WebhookBySecret(ctx, request.PathValue("hook"), request.PathValue("secret"))
	if errors.Is(err, store.ErrNotFound) {
		answer(http.StatusNotFound, "no_service")
		return
	}
	args := map[string]any{}
	if err == nil {
		args, err = webhookBody(response, request)
	}
	if err != nil || !slices.ContainsFunc([]string{"text", "blocks", "attachments"}, func(name string) bool { return args[name] != nil }) {
		answer(http.StatusBadRequest, "invalid_payload")
		return
	}
	me, channel, err := w.hookCaller(ctx, data, hook, request.PathValue("team"))
	if err != nil {
		answer(http.StatusNotFound, "channel_not_found")
		return
	}
	if channel.Archived {
		answer(http.StatusGone, "channel_is_archived")
		return
	}
	// Its name and picture are always its app's, as Slack's app webhooks:
	// none other is taken from what is sent.
	for _, name := range []string{"username", "icon_emoji", "icon_url"} {
		delete(args, name)
	}
	args["channel"] = channel.ID
	_, err = w.postAs(ctx, me, channel, &slackapi.Call{Args: args, As: me, Authed: true, Method: webhookPosts})
	refusal := &slackapi.Error{}
	switch {
	case errors.As(err, &refusal):
		answer(http.StatusBadRequest, refusal.Code)
	case err != nil:
		guard.Failed("app webhook", err)
		answer(http.StatusInternalServerError, "internal_error")
	default:
		answer(http.StatusOK, "ok")
	}
}

// webhookBody is what is posted to a webhook: JSON, or a form whose payload
// is JSON.
func webhookBody(response http.ResponseWriter, request *http.Request) (map[string]any, error) {
	body, err := io.ReadAll(http.MaxBytesReader(response, request.Body, mostHook))
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(request.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		if form, err := url.ParseQuery(string(body)); err == nil && form.Get("payload") != "" {
			body = []byte(form.Get("payload"))
		}
	}
	args := map[string]any{}
	return args, json.Unmarshal(body, &args)
}

// hookCaller is an incoming webhook as someone who posts: its app's bot, in
// the one conversation it is of.
func (w *web) hookCaller(ctx context.Context, data *store.Store, hook store.Webhook, team string) (caller, store.Channel, error) {
	installation, err := data.InstallationByID(ctx, hook.Installation)
	if err != nil {
		return caller{}, store.Channel{}, err
	}
	workspace, err := w.hookPlace(ctx, data, installation, team)
	if err != nil || workspace.ID != team {
		return caller{}, store.Channel{}, errors.Join(err, store.ErrNotFound)
	}
	people, err := data.PeopleByPK(ctx, workspace, []int64{installation.BotUser})
	if err != nil {
		return caller{}, store.Channel{}, err
	}
	channel, err := data.ChannelByPK(ctx, installation.BotUser, hook.Conversation)
	return caller{data: data.WithinInstallation(installation), user: store.User{PK: installation.BotUser, ID: people[installation.BotUser].ID}, workspace: workspace,
		app: installation.App, bot: installation.Bot, installation: installation}, channel, err
}

// asBot is the caller a thing an app answers is made as.
func (w *web) asBot(data *store.Store, one heardBy) caller {
	return caller{data: data.WithinInstallation(one.installation), user: store.User{PK: one.bot.PK, ID: one.bot.ID}, workspace: one.workspace, app: one.app.ID,
		bot: one.installation.Bot, installation: one.installation}
}

// asksFor reads what an installing address asks: the app, its scopes, where
// to go back to and what to say there.
type asksFor struct {
	app      store.App
	manifest appdoc.Manifest
	given    grant
	redirect string
}

// oauthAsks is what someone is asked to allow, as the address an app sends
// them to says it.
func (w *web) oauthAsks(ctx context.Context, me caller, call *slackapi.Call) (asksFor, error) {
	asks := asksFor{}
	app, err := me.data.AppByClient(ctx, arg(call, "client_id"))
	if err != nil {
		return asks, found(err, "invalid_client_id")
	}
	asks.app = app
	if err := json.Unmarshal([]byte(app.Manifest), &asks.manifest); err != nil {
		return asks, err
	}
	split := func(text string) []string {
		return strings.FieldsFunc(text, func(letter rune) bool { return letter == ',' || letter == ' ' })
	}
	asks.given = grant{bot: split(arg(call, "scope")), user: split(arg(call, "user_scope"))}
	// Sign in with Slack asks its scopes (openid, email, profile) as scope: a person's.
	if slices.Contains(asks.given.bot, "openid") {
		asks.given = grant{user: asks.given.bot}
	}
	if len(asks.given.bot)+len(asks.given.user) == 0 {
		asks.given = grant{bot: asks.manifest.OAuth.Scopes.Bot, user: asks.manifest.OAuth.Scopes.User}
	}
	if !within(asks.given.bot, asks.manifest.OAuth.Scopes.Bot) || !within(asks.given.user, asks.manifest.OAuth.Scopes.User) {
		return asks, slackapi.Refuse("invalid_scope")
	}
	redirects := asks.manifest.OAuth.Redirects
	asks.redirect = arg(call, "redirect_uri")
	if asks.redirect == "" && len(redirects) > 0 {
		asks.redirect = redirects[0]
	}
	if asks.redirect == "" || !slices.ContainsFunc(redirects, func(one string) bool {
		return asks.redirect == one || strings.HasPrefix(asks.redirect, strings.TrimSuffix(one, "/")+"/")
	}) {
		return asks, slackapi.Refuse("bad_redirect_uri")
	}
	return asks, pkceSendsBack(asks.manifest, asks.redirect, arg(call, "code_challenge"), asks.given.bot)
}

// oauthAsk is what the screen that asks for a person's yes shows.
func (w *web) oauthAsk(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.appMaker(ctx, call)
	if err != nil {
		return nil, err
	}
	asks, err := w.oauthAsks(ctx, me, call)
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) && asks.app.Name != "" {
		// The page that says a problem came up names the app.
		return nil, &slackapi.Error{Code: refusal.Code, Detail: asks.app.Name}
	}
	if err != nil {
		return nil, err
	}
	// Its bot's name and the sites it unfurls say what its scopes let it do,
	// in the words the screen shows for each.
	result := slackapi.Result{"app": appObject(asks.app, asks.manifest), "bot_scopes": asks.given.bot, "user_scopes": asks.given.user, "team": me.workspace.Name,
		"team_id": me.workspace.ID, "asks_channel": slices.Contains(asks.given.bot, "incoming-webhook"), "bot_name": asks.manifest.Features.Bot.Name, "unfurl_domains": asks.manifest.Features.Unfurls}
	// One that may be installed over the whole organization says so to its
	// administrators, with the organization's name (app_oauth_org.go).
	if can, org := w.orgInstallInfo(ctx, me, asks.manifest); can != nil {
		result["can_install_org"], result["org_name"] = *can, *org
	}
	return result, nil
}

// oauthAllow is a person's yes: where to go back to, with the code the app
// trades for its tokens.
func (w *web) oauthAllow(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.appMaker(ctx, call)
	if err != nil {
		return nil, err
	}
	asks, err := w.oauthAsks(ctx, me, call)
	org, teams := flag(call, "is_enterprise_install"), []string(nil)
	switch {
	case err != nil || flag(call, "denied"):
	case org:
		teams, err = w.orgYes(ctx, call, me, asks.manifest)
	default:
		err = w.mayInstall(ctx, me, asks.app.ID, asks.given.bot, asks.given.user)
	}
	if err != nil {
		return nil, err
	}
	back, err := url.Parse(asks.redirect)
	if err != nil {
		return nil, slackapi.Refuse("bad_redirect_uri")
	}
	query := back.Query()
	if state := arg(call, "state"); state != "" {
		query.Set("state", state)
	}
	if flag(call, "denied") {
		query.Set("error", "access_denied")
		back.RawQuery = query.Encode()
		return slackapi.Result{"redirect": back.String()}, nil
	}
	code := newSecret("", 24)
	granted := store.Grant{App: asks.app.ID, User: me.user.PK, Workspace: me.workspace.ID, BotScopes: asks.given.bot, UserScopes: asks.given.user, Redirect: arg(call, "redirect_uri"),
		CreatedAt: w.now().Unix(), Org: org, Teams: teams}
	granted.Nonce = arg(call, "nonce")
	// PKCE: an S256 challenge its trade answers with the verifier.
	if challenge := arg(call, "code_challenge"); challenge != "" {
		if method := arg(call, "code_challenge_method"); method != "" && method != "S256" {
			return nil, slackapi.Refuse("invalid_code_challenge_method")
		}
		granted.Challenge = challenge
	}
	if slices.Contains(asks.given.bot, "incoming-webhook") {
		channel, place, err := w.hookChannel(ctx, me, arg(call, "channel"), org)
		if err != nil {
			return nil, err
		}
		granted.Channel = channel.PK
		// Over the whole organization, its webhook posts where it was chosen:
		// the app is added to that workspace too.
		if org && !slices.Contains(granted.Teams, place) {
			granted.Teams = append(granted.Teams, place)
		}
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.KeepGrant(code, granted) }); err != nil {
		return nil, err
	}
	query.Set("code", code)
	back.RawQuery = query.Encode()
	return slackapi.Result{"redirect": back.String()}, nil
}

// grantLife is how long a code waits to be traded.
const grantLife = 10 * 60

// oauthAccess is Slack's oauth.v2.access: an app trades a code for its
// tokens, proving itself by its client secret — or, one that opted in to
// PKCE (oauth_config.pkce_enabled), by the verifier of the code's challenge
// alone. A verifier given is always checked.
func (w *web) oauthAccess(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	data := w.service.Data()
	if data == nil {
		return nil, slackapi.Refuse("service_unavailable")
	}
	client, secret := arg(call, "client_id"), arg(call, "client_secret")
	if call.Request != nil {
		if name, word, ok := call.Request.BasicAuth(); ok {
			client, secret = name, word
		}
	}
	app, err := data.AppByClient(ctx, client)
	if err != nil {
		return nil, found(err, "invalid_client_id")
	}
	manifest := appdoc.Manifest{}
	if err := json.Unmarshal([]byte(app.Manifest), &manifest); err != nil {
		return nil, err
	}
	// A rotating app's refresh token for the next pair (oauth_rotation.go).
	if arg(call, "grant_type") == "refresh_token" {
		return w.refreshAccess(ctx, call, app, secret, "bad_client_secret")
	}
	if secret == "" && !manifest.OAuth.PKCE || secret != "" && !app.ProvedBy(secret) {
		return nil, slackapi.Refuse("bad_client_secret")
	}
	granted := store.Grant{}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		granted, err = writer.TakeGrant(arg(call, "code"), w.now())
		return err
	}); err != nil {
		return nil, found(err, "invalid_code")
	}
	if granted.App != app.ID || granted.CreatedAt+grantLife < w.now().Unix() {
		return nil, slackapi.Refuse("invalid_code")
	}
	if granted.Redirect != arg(call, "redirect_uri") {
		return nil, slackapi.Refuse("bad_redirect_uri")
	}
	if err := codeProved(granted, arg(call, "code_verifier"), secret); err != nil {
		return nil, err
	}
	me, err := w.callerOf(ctx, data, granted.Workspace, granted.User)
	if err != nil {
		return nil, err
	}
	me.itself = false
	installation, tokens, err := w.install(ctx, me, app, manifest, grant{bot: granted.BotScopes, user: granted.UserScopes, org: granted.Org})
	if err != nil {
		return nil, err
	}
	result := slackapi.Result{"app_id": app.ID, "team": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}, "enterprise": map[string]any{"id": me.workspace.Org, "name": w.orgNamed(ctx, me)},
		"is_enterprise_install": false, "authed_user": map[string]any{"id": me.user.ID}}
	if err := w.orgAccess(ctx, me, installation, granted, result); err != nil {
		return nil, err
	}
	if token := tokens["bot"]; token != "" {
		people, err := data.PeopleByPK(ctx, me.workspace, []int64{installation.BotUser})
		if err != nil {
			return nil, err
		}
		result["access_token"], result["token_type"], result["scope"], result["bot_user_id"] = token, "bot", strings.Join(installation.BotScopes, ","), people[installation.BotUser].ID
		if refresh := tokens["bot_refresh"]; refresh != "" {
			result["refresh_token"], result["expires_in"] = refresh, int(rotationLife.Seconds())
		}
	}
	if token := tokens["user"]; token != "" {
		authed := map[string]any{"id": me.user.ID, "scope": strings.Join(granted.UserScopes, ","), "access_token": token, "token_type": "user"}
		if refresh := tokens["user_refresh"]; refresh != "" {
			authed["refresh_token"], authed["expires_in"] = refresh, int(rotationLife.Seconds())
		}
		result["authed_user"] = authed
	}
	if granted.Channel != 0 {
		channel, err := data.ChannelByPK(ctx, me.user.PK, granted.Channel)
		if err != nil {
			return nil, err
		}
		hook, err := w.webhook(ctx, me, installation, channel)
		if err != nil {
			return nil, err
		}
		// The app's own server posts to it, elsewhere: its addresses are whole.
		if origin, unknown := w.api.Origin(call); unknown == nil {
			hook.URL, hook.ConfigurationURL = origin+hook.URL, origin+hook.ConfigurationURL
		}
		result["incoming_webhook"] = hook
	}
	return result, nil
}

// authRevoke ends the token a call came with. With test set (1 or true) it only
// tries it, the Web API's testing mode: the token stays and the answer says it
// wasn't revoked.
func (w *web) authRevoke(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, ok := call.As.(caller)
	if !ok || call.Given == "" {
		return nil, slackapi.Refuse("not_allowed_token_type")
	}
	if flag(call, "test") {
		return slackapi.Result{"revoked": false}, nil
	}
	revoked := false
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		revoked, err = writer.GiveUpToken(call.Given, w.now())
		return err
	})
	// A person's configuration token, as the Slack CLI logs out, is no app's.
	if err == nil && revoked && me.installation.ID != "" {
		w.tellRevoked(ctx, me, me.installation, me.bot != "", []string{me.user.ID})
	}
	return slackapi.Result{"revoked": revoked}, err
}

// tellRevoked tells an app its tokens were revoked (revokedEvent).
func (w *web) tellRevoked(ctx context.Context, me caller, installation store.Installation, bot bool, users []string) {
	if event := w.revokedEvent(ctx, me, installation, bot, users); event != nil {
		w.tellApp(ctx, installation, event)
	}
}

// revokedEvent is what an app hears of its tokens revoked, as Slack's
// tokens_revoked: the people whose user tokens went (users, or all of them
// as it is uninstalled) and its bot's, by their user IDs; nil when they can't
// be read.
func (w *web) revokedEvent(ctx context.Context, me caller, installation store.Installation, bot bool, users []string) realtime.Event {
	oauth, bots := []string{}, []string{}
	if users == nil {
		people, err := me.data.TokenPeople(ctx, installation.ID)
		if err != nil {
			return nil
		}
		for _, person := range people {
			oauth = append(oauth, person.ID)
		}
	} else if !bot {
		oauth = users
	}
	if bot && installation.BotUser != 0 {
		people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{installation.BotUser})
		if err != nil {
			return nil
		}
		bots = append(bots, people[installation.BotUser].ID)
	}
	return realtime.Event{"type": "tokens_revoked", "tokens": map[string]any{"oauth": oauth, "bot": bots}}
}

// hookLines are an installation's incoming webhooks as its settings list
// them: the channel each posts in and who added it.
func (w *web) hookLines(ctx context.Context, me caller, installation string) ([]appWebhookLineWire, error) {
	webhooks, err := me.data.Webhooks(ctx, installation)
	if err != nil {
		return nil, err
	}
	makers := []int64{}
	for _, one := range webhooks {
		makers = append(makers, one.CreatedBy)
	}
	added, err := me.data.PeopleByPK(ctx, me.workspace, makers)
	if err != nil {
		return nil, err
	}
	hooks := []appWebhookLineWire{}
	for _, one := range webhooks {
		hook := appWebhookLineWire{ID: one.ID, Created: one.CreatedAt}
		if channel, err := me.data.ChannelByPK(ctx, me.user.PK, one.Conversation); err == nil {
			hook.Channel, hook.ChannelName = channel.ID, channel.Name
		}
		if person, ok := added[one.CreatedBy]; ok {
			hook.CreatedBy = person.ID
		}
		hooks = append(hooks, hook)
	}
	return hooks, nil
}
