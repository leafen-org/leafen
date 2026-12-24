package messenger

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// Signing people in to the services outside an app works with (the Web API's
// external authentication): the app's manifest describes each service
// (external_auth_providers), whoever looks after the app gives its secret
// there, and a person says yes on the service's own page; the token that comes
// back is kept here (app_auth_exchange.go), and the app asks for it by its ID
// (apps.auth.external.get). A step of the app's workflow is given the ID of
// one: of the person who started it (END_USER), or the one someone who looks
// after the app picked for the workflow (DEVELOPER).

func (w *web) registerAppAuth(api *slackapi.API) {
	api.Handle(appsAuthExternalClientSecretAddMethod, changing(w.authSecretAdd))
	api.Handle(appsAuthExternalStartMethod, changing(w.authStart))
	api.Handle(appsAuthExternalListMethod, reading(w.authList))
	api.Handle(appsAuthExternalAuthMappingUpdateMethod, changing(w.authPick))
	api.Handle(appsAuthExternalGetMethod, changing(w.authGet))
	api.Handle(appsAuthExternalDeleteMethod, changing(w.authDelete))
	api.Handle(workflowsTriggersConnectMethod, changing(w.authForWorkflow))
}

// Whose token a step is given, as its workflow says it.
const (
	ofStarter   = "END_USER"
	ofDeveloper = "DEVELOPER"
)

// authLife is how long someone has to say yes at the service.
const authLife = 10 * time.Minute

// authAsked is a person sent to a service, until they come back.
type authAsked struct {
	app, provider, verifier string
	workspace               store.Workspace
	user                    int64
	expires                 time.Time
}

// authAsking are the people sent to a service, by the state they come back
// with: each used once.
type authAsking struct {
	mu    sync.Mutex
	asked map[string]authAsked
}

func (asking *authAsking) put(one authAsked, now time.Time) string {
	state := newSecret("", 24)
	asking.mu.Lock()
	defer asking.mu.Unlock()
	if asking.asked == nil {
		asking.asked = map[string]authAsked{}
	}
	for key, old := range asking.asked {
		if now.After(old.expires) {
			delete(asking.asked, key)
		}
	}
	one.expires = now.Add(authLife)
	asking.asked[state] = one
	return state
}

// look is one still under way, left so.
func (asking *authAsking) look(state string, now time.Time) (authAsked, bool) {
	asking.mu.Lock()
	defer asking.mu.Unlock()
	one, ok := asking.asked[state]
	return one, ok && !now.After(one.expires)
}

func (asking *authAsking) take(state string, now time.Time) (authAsked, bool) {
	asking.mu.Lock()
	defer asking.mu.Unlock()
	one, ok := asking.asked[state]
	delete(asking.asked, state)
	return one, ok && !now.After(one.expires)
}

// provider is the service a call names of an app it looks after.
func (w *web) authProvider(ctx context.Context, call *slackapi.Call) (caller, store.App, appdoc.AuthProvider, error) {
	me, app, manifest, err := w.app(ctx, call)
	if err != nil {
		return me, app, appdoc.AuthProvider{}, err
	}
	provider, ok := manifest.External.OAuth2[arg(call, "provider_key")]
	if !ok {
		return me, app, provider, slackapi.Refuse("provider_not_found")
	}
	return me, app, provider, nil
}

func (w *web) authSecretAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.authProvider(ctx, call)
	if err != nil {
		return nil, err
	}
	secret := arg(call, "client_secret")
	if secret == "" || len(secret) > 4096 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	sealed, err := me.data.Seal(secret)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{}, me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetAuthSecret(app.ID, arg(call, "provider_key"), sealed, w.now())
	})
}

// authStart sends someone who looks after an app to one of its services.
func (w *web) authStart(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, provider, err := w.authProvider(ctx, call)
	if err != nil {
		return nil, err
	}
	address, err := w.sentTo(ctx, call, me, app.ID, arg(call, "provider_key"), provider)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(externalAuthStarted{AuthorizationURL: address}), nil
}

// authReturn is where a service sends people back to.
func (w *web) authReturn() string { return w.origin() + Prefix + "external/auth/callback" }

// sentTo is the address of a service's own page someone says yes on; the
// browser the call came from is marked as where this was started.
func (w *web) sentTo(ctx context.Context, call *slackapi.Call, me caller, app, key string, provider appdoc.AuthProvider) (string, error) {
	if secret, err := me.data.AuthSecret(ctx, app, key); err != nil {
		return "", err
	} else if secret == "" {
		return "", slackapi.Refuse("missing_client_secret")
	}
	address, err := url.Parse(provider.Options.Authorize)
	if err != nil {
		return "", slackapi.Refuse("provider_not_found")
	}
	asked := authAsked{app: app, provider: key, workspace: me.workspace, user: me.user.PK}
	query := address.Query()
	for name, value := range provider.Options.Extras {
		query.Set(name, value)
	}
	if provider.Options.PKCE {
		asked.verifier = newSecret("", 32)
		sum := sha256.Sum256([]byte(asked.verifier))
		query.Set("code_challenge", base64.RawURLEncoding.EncodeToString(sum[:]))
		query.Set("code_challenge_method", "S256")
	}
	query.Set("response_type", "code")
	query.Set("client_id", provider.Options.ClientID)
	query.Set("redirect_uri", w.authReturn())
	query.Set("scope", strings.Join(provider.Options.Scope, " "))
	state := w.asking.put(asked, w.now())
	query.Set("state", state)
	w.returns.Mark(call.Answering, call.Request, w.authReturn(), state)
	address.RawQuery = query.Encode()
	return address.String(), nil
}

// authList says of each of an app's services whether its secret is there and
// the caller's own accounts at it, and, asked, which its workflows use.
func (w *web) authList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, manifest, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	keys, services := []string{}, []externalAuthProviderWire{}
	for key := range manifest.External.OAuth2 {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		// One the server's key doesn't open is to be given again.
		secret, err := me.data.AuthSecret(ctx, app.ID, key)
		if err != nil && !errors.Is(err, store.ErrSealed) {
			return nil, err
		}
		mine, err := me.data.ExternalAuths(ctx, app.ID, key, me.user.PK)
		if err != nil {
			return nil, err
		}
		ids, tokens := []string{}, []externalTokenWire{}
		for _, one := range mine {
			ids = append(ids, one.ID)
			tokens = append(tokens, externalTokenWire{ExternalTokenID: one.ID, ExternalUserID: one.Account, DateUpdated: one.UpdatedAt})
		}
		options := manifest.External.OAuth2[key].Options
		services = append(services, externalAuthProviderWire{ProviderName: options.Name, ProviderKey: key, ClientID: options.ClientID, ClientSecretExists: secret != "",
			ValidTokenExists: len(mine) > 0, ExternalTokenIDs: ids, ExternalTokens: tokens})
	}
	answer := externalAuthList{Authorizations: services}
	if !flag(call, "include_workflows") {
		return slackapi.Answer(answer), nil
	}
	answer.Workflows = []externalAuthWorkflowWire{}
	for callback, workflow := range manifest.Workflows {
		uses := []externalAuthUseWire{}
		for _, key := range workflowAuths(manifest, workflow, ofDeveloper) {
			one := externalAuthUseWire{ProviderKey: key, ProviderName: manifest.External.OAuth2[key].Options.Name}
			picked, err := me.data.PickedAuth(ctx, app.ID, callback, key)
			if err != nil {
				return nil, err
			}
			if kept, err := me.data.ExternalAuthByID(ctx, picked); err == nil && picked != "" {
				one.SelectedAuth = &externalAuthPickWire{ExternalTokenID: kept.ID, ExternalUserID: kept.Account}
			}
			uses = append(uses, one)
		}
		if len(uses) > 0 {
			answer.Workflows = append(answer.Workflows, externalAuthWorkflowWire{WorkflowID: functionID(app.ID, callback), CallbackID: callback, Providers: uses})
		}
	}
	slices.SortFunc(answer.Workflows, func(a, b externalAuthWorkflowWire) int { return strings.Compare(a.CallbackID, b.CallbackID) })
	return slackapi.Answer(answer), nil
}

// sourceOf is whose token a step's input asks for, "" for none.
func sourceOf(raw json.RawMessage) string {
	said := struct {
		Source string `json:"credential_source"`
	}{}
	_ = json.Unmarshal(raw, &said)
	return said.Source
}

// workflowAuths are the services some of a workflow's steps are given a
// token of someone's for, by their keys.
func workflowAuths(manifest appdoc.Manifest, workflow appdoc.Workflow, source string) []string {
	keys := []string{}
	for _, step := range workflow.Steps {
		callback, own := strings.CutPrefix(step.Function, appdoc.OwnFunction)
		if !own {
			continue
		}
		for _, one := range manifest.Functions[callback].Inputs {
			if one.Kind() == appdoc.Credential && sourceOf(step.Inputs[one.Name]) == source && !slices.Contains(keys, one.Provider) {
				keys = append(keys, one.Provider)
			}
		}
	}
	return keys
}

// authPick has a workflow use one of the caller's own accounts.
func (w *web) authPick(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.authProvider(ctx, call)
	if err != nil {
		return nil, err
	}
	_, _, manifest, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	chosen := ""
	for callback := range manifest.Workflows {
		if id := arg(call, "workflow_id"); id == callback || id == functionID(app.ID, callback) {
			chosen = callback
		}
	}
	if chosen == "" {
		return nil, slackapi.Refuse("workflow_not_found")
	}
	one, err := me.data.ExternalAuthByID(ctx, arg(call, "external_token_id"))
	if err != nil {
		return nil, found(err, "token_not_found")
	}
	if one.App != app.ID || one.User != me.user.PK || one.Provider != arg(call, "provider_key") {
		return nil, slackapi.Refuse("token_not_found")
	}
	return slackapi.Result{}, me.data.Write(ctx, func(writer *store.Writer) error { return writer.PickAuth(app.ID, chosen, one.Provider, one.ID) })
}

// authGet gives an app the token an ID of its names, got anew from its
// service where its time passed or the app asks.
func (w *web) authGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := appMe(call)
	if err != nil {
		return nil, err
	}
	one, err := me.data.ExternalAuthByID(ctx, arg(call, "external_token_id"))
	if err != nil {
		return nil, found(err, "token_not_found")
	}
	if one.App != me.app {
		return nil, slackapi.Refuse("token_not_found")
	}
	kept, err := w.freshToken(ctx, me.data, one, flag(call, "force_refresh"))
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(externalTokenAnswer{ExternalToken: kept.Access}), nil
}

// authDelete lets go of tokens: one by its ID, as the app or as whose it is;
// or the caller's own of one service, or of all an app's.
func (w *web) authDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	id, key := arg(call, "external_token_id"), arg(call, "provider_key")
	var me caller
	app, whose := "", int64(0)
	if call.Token != nil && !call.Token.Config {
		as, err := appMe(call)
		if err != nil {
			return nil, err
		}
		if id == "" {
			return nil, &slackapi.Error{Code: "missing_argument", Detail: "external_token_id"}
		}
		me, app = as, as.app
	} else {
		if id != "" && arg(call, "app_id") == "" {
			if data := w.service.Data(); data != nil {
				if one, err := data.ExternalAuthByID(ctx, id); err == nil {
					call.Args["app_id"] = one.App
				}
			}
		}
		as, of, manifest, err := w.app(ctx, call)
		if err != nil {
			return nil, err
		}
		if _, ok := manifest.External.OAuth2[key]; key != "" && !ok {
			return nil, slackapi.Refuse("providers_not_found")
		}
		me, app, whose = as, of.ID, as.user.PK
	}
	gone := int64(0)
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		gone, err = writer.DropExternalAuths(app, whose, id, key)
		return err
	}); err != nil {
		return nil, err
	}
	if gone == 0 && id != "" {
		return nil, slackapi.Refuse("token_not_found")
	} else if gone == 0 {
		return nil, slackapi.Refuse("no_tokens_found")
	}
	return slackapi.Result{}, nil
}

// startsWith are the services an app's workflow needs its starter signed in
// to, each with whether they are.
func startsWith(ctx context.Context, me caller, one heardBy, workflow store.Workflow) ([]workflowProviderWire, bool, error) {
	needs, all := []workflowProviderWire{}, true
	for _, key := range workflowAuths(one.manifest, one.manifest.Workflows[workflow.AppWorkflow], ofStarter) {
		mine, err := me.data.ExternalAuths(ctx, one.app.ID, key, me.user.PK)
		if err != nil {
			return nil, false, err
		}
		all = all && len(mine) > 0
		needs = append(needs, workflowProviderWire{ProviderKey: key, ProviderName: one.manifest.External.OAuth2[key].Options.Name, Connected: len(mine) > 0})
	}
	return needs, all, nil
}

// signedInFor refuses someone a workflow they aren't signed in to the
// services of yet: their screen asks them to first (workflows.triggers.connect).
func (w *web) signedInFor(ctx context.Context, me caller, workflow store.Workflow) error {
	one, err := w.installedIn(ctx, store.Workspace{ID: workflow.Workspace, Org: workflow.Org}, workflow.App)
	if err != nil {
		return err
	}
	if _, all, err := startsWith(ctx, me, one, workflow); err != nil {
		return err
	} else if !all {
		return slackapi.Refuse("external_auth_required")
	}
	return nil
}

// authForWorkflow says which services a workflow needs the caller signed in
// to before they start it, and sends them to the one they name.
func (w *web) authForWorkflow(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "workflow_id")
	if link := arg(call, "link"); link != "" {
		named, err := me.data.WorkflowByLink(ctx, link)
		if err != nil {
			return nil, found(err, "workflow_not_found")
		}
		id = named.ID
	}
	// Whoever may start it.
	workflow, _, err := w.workflowByID(ctx, me, id)
	if err != nil {
		return nil, err
	}
	if workflow.App == "" {
		return slackapi.Answer(workflowProvidersAnswer{Providers: []workflowProviderWire{}}), nil
	}
	one, err := w.installedIn(ctx, store.Workspace{ID: workflow.Workspace, Org: workflow.Org}, workflow.App)
	if err != nil {
		return nil, err
	}
	needs, _, err := startsWith(ctx, me, one, workflow)
	if err != nil {
		return nil, err
	}
	key := arg(call, "provider_key")
	if key == "" {
		name := one.manifest.Display.Name
		return slackapi.Answer(workflowProvidersAnswer{AppName: &name, Providers: needs}), nil
	}
	if !slices.ContainsFunc(needs, func(need workflowProviderWire) bool { return need.ProviderKey == key }) {
		return nil, slackapi.Refuse("provider_not_found")
	}
	address, err := w.sentTo(ctx, call, me, one.app.ID, key, one.manifest.External.OAuth2[key])
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(workflowAuthorizationAnswer{AuthorizationURL: address}), nil
}

// credential is the ID of the token a step of an app's is given: the one
// picked for its workflow, or the starter's own, the last they gave.
func (turn *turn) credential(ctx context.Context, one heardBy, step workflowdoc.Step, parameter appdoc.Parameter) (any, error) {
	if sourceOf(step.Inputs[parameter.Name]) == ofDeveloper {
		id, err := turn.me.data.PickedAuth(ctx, one.app.ID, turn.workflow.AppWorkflow, parameter.Provider)
		if err == nil && id == "" {
			err = slackapi.Refuse("token_not_found")
		}
		return id, err
	}
	starter, err := turn.me.data.PersonByID(ctx, turn.me.workspace, turn.state.Starter)
	if err != nil {
		return nil, slackapi.Refuse("token_not_found")
	}
	mine, err := turn.me.data.ExternalAuths(ctx, one.app.ID, parameter.Provider, starter.PK)
	if err == nil && len(mine) == 0 {
		err = slackapi.Refuse("token_not_found")
	}
	if err != nil {
		return nil, err
	}
	return mine[0].ID, nil
}
