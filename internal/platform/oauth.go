package platform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
	"leafen.org/leafen/internal/signinreturn"
)

// Outside logins (docs/platform-apps.md "Outside logins"), as a page
// plugin's: a person connects the app to their account at a provider — or
// the administrator connects the app's own (owner "app") — through the
// provider's page; the platform keeps the tokens encrypted and the relay
// fills {{oauth:KEY}} where an entry names the login, renewing a token that
// ran out. The provider sends the person back to /a/_platform/oauth/callback,
// which the administrator registers with it beside the client's ID and
// secret (the app's secrets KEY_CLIENT_ID and KEY_CLIENT_SECRET).
// A login stays with the browser it was started in (internal/signinreturn):
// whoever comes back in another is asked first whose Leafen it is for, or
// one member could be given another's account by sending them the address of
// a login of their own.

// oauthCallbackPath is where every app's logins come back.
const oauthCallbackPath = ownPrefix + "oauth/callback"

var errOAuthNotReady = errors.New("the administrator hasn't given this login's client ID yet")

// provider is one of the app's outside logins.
func (manifest Manifest) provider(key string) (outbound.Provider, bool) {
	if manifest.Network != nil {
		for _, provider := range manifest.Network.OAuth {
			if provider.Key == key {
				return provider, true
			}
		}
	}
	return outbound.Provider{}, false
}

// holder is whose tokens a login keeps: the person's, or "" for the app's own.
func holder(provider outbound.Provider, personID string) string {
	if provider.ForApp() {
		return ""
	}
	return personID
}

// startOAuth makes a one-time state for who connects and answers the
// provider's login address: POST /a/<slug>/_/oauth/<key> for a person's own
// login, the administrator's for one the app owns. The tab opened for it, where
// the body names one ({"tab"}), goes there (pressed_tabs.go).
func (service *Service) startOAuth(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	provider, declared := app.manifest.provider(request.PathValue("key"))
	if !declared {
		refuse(response, http.StatusNotFound, "oauth_not_found", "The app has no such outside login.")
		return
	}
	if service.outsideClosed(ctx) {
		refuse(response, http.StatusForbidden, errOutsideClosed.Reason, errOutsideClosed.Message)
		return
	}
	if provider.ForApp() {
		if admin, err := service.checks.Administrator(ctx, identity.UserID); err != nil || !admin {
			refuse(response, http.StatusForbidden, "not_administrator", "Only the server's administrator connects the app's own login.")
			return
		}
	}
	secrets, err := service.secretValues(ctx, app.manifest.ID)
	idName, _ := outbound.ClientNames(provider.Key)
	if err != nil || secrets[idName] == "" {
		refuse(response, http.StatusConflict, "oauth_not_ready", errOAuthNotReady.Error()+".")
		return
	}
	origin, err := service.origin(request)
	if err != nil || service.checks.Seal == nil {
		refuse(response, http.StatusServiceUnavailable, "oauth_not_ready", "This server can't start a login now.")
		return
	}
	state, verifier := outbound.NewState()
	sealed, err := service.checks.Seal(verifier)
	redirect := origin + oauthCallbackPath
	now := time.Now().UTC()
	if err == nil {
		_, err = service.db.ExecContext(ctx, `DELETE FROM oauth_states WHERE expires_at < ?`, now.Format(time.RFC3339))
	}
	if err == nil {
		_, err = service.db.ExecContext(ctx, `INSERT INTO oauth_states (state_hash, app_id, provider, user_id, verifier, redirect, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, outbound.StateHash(state), app.manifest.ID, provider.Key, identity.UserID, sealed, redirect,
			now.Add(outbound.StateLife).Format(time.RFC3339))
	}
	address := ""
	if err == nil {
		address, err = outbound.AuthorizeAddress(provider, secrets[idName], redirect, state, verifier)
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "oauth_failed", "The login couldn't start.")
		return
	}
	service.returns.Mark(response.Header(), request, redirect, state)
	opened := struct {
		Tab string `json:"tab"`
	}{}
	_ = readJSON(request, &opened) // Most name none, with no body.
	answer(response, map[string]any{"authorizeUrl": address, "sent": service.tabs.sends(app.manifest.Slug, opened.Tab, address)})
}

// origin is the server's address as the person reaches it, which the provider sends them back to.
func (service *Service) origin(request *http.Request) (string, error) {
	if service.checks.PublicOrigin == nil {
		return "", errors.New("no public origin")
	}
	return service.checks.PublicOrigin(request)
}

// oauthCallback takes the provider's answer: the state, once, then the code
// traded for tokens kept for whoever started it; it goes on to the app's page.
func (service *Service) oauthCallback(response http.ResponseWriter, request *http.Request) {
	query, ctx, canceled := request.URL.Query(), request.Context(), false
	if request.Method == http.MethodPost {
		waited, connect, ok := service.returns.Pressed(response, request)
		query, canceled = waited, ok && !connect
	}
	hash := outbound.StateHash(query.Get("state"))
	var appID, key, userID, sealed, redirect, expires string
	err := service.db.QueryRowContext(ctx, `SELECT app_id, provider, user_id, verifier, redirect, expires_at FROM oauth_states WHERE state_hash = ?`,
		hash).Scan(&appID, &key, &userID, &sealed, &redirect, &expires)
	if err == nil && request.Method != http.MethodPost && query.Get("code") != "" && !service.returns.Same(response.Header(), request, redirect, query.Get("state")) {
		if question, ok := service.loginQuestion(ctx, request, appID, key, userID, expires); ok {
			service.returns.Ask(response, request, question)
			return
		}
		query = url.Values{}
	}
	if err == nil {
		_, err = service.db.ExecContext(ctx, `DELETE FROM oauth_states WHERE state_hash = ?`, hash)
	}
	if canceled && err == nil {
		signinreturn.Tell(response, request, signinreturn.Told{Title: signinreturn.CanceledTitle, Body: signinreturn.CanceledBody, Icon: returnIcon})
		return
	}
	// code is what went wrong as whoever keeps the app reads it, "" for what the line says whole.
	fail := func(why signinreturn.EndedLine, code string) {
		signinreturn.Tell(response, request, signinreturn.Told{Title: signinreturn.UnfinishedTitle, Body: why, Code: code, Icon: returnIcon, Status: http.StatusBadRequest})
	}
	if err != nil {
		fail(signinreturn.ExpiredBody, "")
		return
	}
	at, _ := time.Parse(time.RFC3339, expires)
	if time.Now().After(at) || query.Get("code") == "" {
		fail(signinreturn.RefusedBody, "")
		return
	}
	app := service.appByID(appID)
	if app == nil {
		fail(signinreturn.AppGoneBody, "")
		return
	}
	provider, declared := app.manifest.provider(key)
	verifier, openErr := service.checks.Unseal(sealed)
	if !declared || openErr != nil {
		fail(signinreturn.LoginGoneBody, "")
		return
	}
	tokens, err := service.tokenRequest(ctx, app, provider, url.Values{"grant_type": {"authorization_code"}, "code": {query.Get("code")},
		"redirect_uri": {redirect}, "code_verifier": {verifier}})
	if err == nil {
		was := service.connected(ctx, app, provider, userID)
		if err = service.keepTokens(ctx, app, provider, holder(provider, userID), tokens, true); err == nil {
			service.notedLogin(ctx, userID, app, provider, was, true)
		}
	}
	if err != nil {
		fail(signinreturn.BrokenBody, err.Error())
		return
	}
	http.Redirect(response, request, Prefix+app.manifest.Slug+"/?connected="+url.QueryEscape(key), http.StatusSeeOther)
}

// returnIcon is the picture over the pages an outside login comes back to.
const returnIcon = "/favicon.ico"

// loginQuestion is what someone is asked who came back in another browser
// than the login was started in; ok is false with nothing left to ask.
func (service *Service) loginQuestion(ctx context.Context, request *http.Request, appID, key, userID, expires string) (signinreturn.Question, bool) {
	question := signinreturn.Question{Language: signinreturn.LanguageOf(request), Icon: returnIcon}
	app := service.appByID(appID)
	at, _ := time.Parse(time.RFC3339, expires)
	if app == nil || time.Now().After(at) || service.checks.Accounts == nil {
		return question, false
	}
	provider, declared := app.manifest.provider(key)
	authorize, err := url.Parse(provider.AuthorizeURL)
	found, unread := service.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
	if !declared || err != nil || unread != nil || len(found) == 0 {
		return question, false
	}
	question.Name, question.Email = found[0].Name, found[0].Email
	question.Service, question.App = authorize.Hostname(), app.manifest.NameIn(question.Language)
	return question, true
}

// tokenRequest asks the provider's token address with the app's client.
func (service *Service) tokenRequest(ctx context.Context, app *installed, provider outbound.Provider, form url.Values) (outbound.Tokens, error) {
	if service.outsideClosed(ctx) {
		return outbound.Tokens{}, errOutsideClosed
	}
	secrets, err := service.secretValues(ctx, app.manifest.ID)
	if err != nil {
		return outbound.Tokens{}, err
	}
	idName, secretName := outbound.ClientNames(provider.Key)
	if secrets[idName] == "" {
		return outbound.Tokens{}, errOAuthNotReady
	}
	return outbound.TokenRequest(ctx, app.manifest.relayEntries(), provider, secrets[idName], secrets[secretName], form, relayErrors)
}

// keepTokens keeps a login's tokens encrypted; a renewal without a new
// refresh token keeps the old one.
func (service *Service) keepTokens(ctx context.Context, app *installed, provider outbound.Provider, holder string, tokens outbound.Tokens,
	connecting bool) error {
	if service.checks.Seal == nil {
		return errors.New("this server can't keep logins for apps")
	}
	access, err := service.checks.Seal(tokens.AccessToken)
	if err != nil {
		return err
	}
	refresh := ""
	if tokens.RefreshToken != "" {
		if refresh, err = service.checks.Seal(tokens.RefreshToken); err != nil {
			return err
		}
	}
	now := time.Now().UTC()
	expires := ""
	if at := tokens.Expires(now); !at.IsZero() {
		expires = at.Format(time.RFC3339)
	}
	_, err = service.db.ExecContext(ctx, `INSERT INTO oauth_tokens (app_id, provider, holder, access, refresh, expires_at, scope, connected_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (app_id, provider, holder) DO UPDATE SET access = excluded.access,
			refresh = CASE WHEN excluded.refresh <> '' THEN excluded.refresh ELSE refresh END,
			expires_at = excluded.expires_at, scope = excluded.scope, updated_at = excluded.updated_at,
			connected_at = CASE WHEN ? THEN excluded.connected_at ELSE connected_at END`,
		app.manifest.ID, provider.Key, holder, access, refresh, expires, tokens.Scope, now.Format(time.RFC3339), now.Format(time.RFC3339), connecting)
	return err
}

// signIn is a run's token for one of the app's logins — the person's own, or
// the app's — renewed first when it ran out or nearly.
func (service *Service) signIn(app *installed, person account.Identity) func(context.Context, string) (string, error) {
	return func(ctx context.Context, key string) (string, error) {
		provider, declared := app.manifest.provider(key)
		if no := app.keptShut("network.oauth"); no != nil {
			return "", no
		}
		if !declared {
			return "", fmt.Errorf("%w: the app has no login %s", errRelayDenied, key)
		}
		who := holder(provider, person.UserID)
		if who == "" && !provider.ForApp() {
			return "", fmt.Errorf("%w: only a run for a person carries their %s login", errRelayDenied, key)
		}
		var access, refresh, expires string
		err := service.db.QueryRowContext(ctx, `SELECT access, refresh, expires_at FROM oauth_tokens WHERE app_id = ? AND provider = ? AND holder = ?`,
			app.manifest.ID, key, who).Scan(&access, &refresh, &expires)
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("%w: connect the %s login first", errRelayDenied, key)
		}
		if err != nil {
			return "", err
		}
		at, _ := time.Parse(time.RFC3339, expires)
		if expires == "" || at.After(time.Now().Add(time.Minute)) {
			plain, err := service.checks.Unseal(access)
			if err != nil {
				return "", fmt.Errorf("%w: the %s login can't be read here; connect it again", errRelayDenied, key)
			}
			return plain, nil
		}
		if refresh == "" {
			return "", fmt.Errorf("%w: the %s login ran out; connect it again", errRelayDenied, key)
		}
		renewal, err := service.checks.Unseal(refresh)
		if err != nil {
			return "", fmt.Errorf("%w: the %s login can't be read here; connect it again", errRelayDenied, key)
		}
		tokens, err := service.tokenRequest(ctx, app, provider, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {renewal}})
		if err != nil {
			return "", err
		}
		if err := service.keepTokens(ctx, app, provider, who, tokens, false); err != nil {
			return "", err
		}
		return tokens.AccessToken, nil
	}
}

// oauthAccount is one of the app's logins as its person sees it.
type oauthAccount struct {
	Key       string `json:"key"`
	ForApp    bool   `json:"forApp,omitempty"`
	Connected bool   `json:"connected"`
	Since     string `json:"since,omitempty"`
}

// listOAuth answers the app's logins and which are connected — the person's own, and the app's.
func (service *Service) listOAuth(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	accounts := []oauthAccount{}
	if app.manifest.Network != nil {
		for _, provider := range app.manifest.Network.OAuth {
			account := oauthAccount{Key: provider.Key, ForApp: provider.ForApp()}
			since := ""
			if service.db.QueryRowContext(request.Context(), `SELECT connected_at FROM oauth_tokens WHERE app_id = ? AND provider = ? AND holder = ?`,
				app.manifest.ID, provider.Key, holder(provider, identity.UserID)).Scan(&since) == nil {
				account.Connected, account.Since = true, since
			}
			accounts = append(accounts, account)
		}
	}
	answer(response, map[string]any{"logins": accounts})
}

// disconnectOAuth forgets a person's own login, or — the administrator's
// to do — the app's.
func (service *Service) disconnectOAuth(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	provider, declared := app.manifest.provider(request.PathValue("key"))
	if !declared {
		refuse(response, http.StatusNotFound, "oauth_not_found", "The app has no such outside login.")
		return
	}
	if provider.ForApp() {
		if admin, err := service.checks.Administrator(request.Context(), identity.UserID); err != nil || !admin {
			refuse(response, http.StatusForbidden, "not_administrator", "Only the server's administrator disconnects the app's own login.")
			return
		}
	}
	was := service.connected(request.Context(), app, provider, identity.UserID)
	if _, err := service.db.ExecContext(request.Context(), `DELETE FROM oauth_tokens WHERE app_id = ? AND provider = ? AND holder = ?`,
		app.manifest.ID, provider.Key, holder(provider, identity.UserID)); err != nil {
		refuse(response, http.StatusInternalServerError, "oauth_failed", "It wasn't disconnected.")
		return
	}
	service.notedLogin(request.Context(), identity.UserID, app, provider, was, false)
	answer(response, map[string]any{"ok": true})
}

// dropLogins forgets an app's logins as it is removed.
func dropLogins(ctx context.Context, tx *sql.Tx, appID string) error {
	for _, table := range []string{"oauth_states", "oauth_tokens"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE app_id = ?`, appID); err != nil {
			return err
		}
	}
	return nil
}

// appByID is the installed app with an id, or nil.
func (service *Service) appByID(id string) *installed {
	for _, app := range service.installedApps() {
		if app.manifest.ID == id {
			return app
		}
	}
	return nil
}

// loginsView is what the administrator sees of an app's outside logins: the
// address each provider sends people back to, which they register with it,
// and each login — connected for the app, or how many people connected theirs.
type loginsView struct {
	Callback string       `json:"callback"`
	Logins   []loginCount `json:"logins"`
}

type loginCount struct {
	Key       string `json:"key"`
	ForApp    bool   `json:"forApp,omitempty"`
	Connected bool   `json:"connected,omitempty"`
	People    int    `json:"people,omitempty"`
}

// loginsOf is an app's outside logins for the administrator, nil for an app with none.
func (service *Service) loginsOf(request *http.Request, app *installed) *loginsView {
	if app.manifest.Network == nil || len(app.manifest.Network.OAuth) == 0 {
		return nil
	}
	view := &loginsView{}
	if origin, err := service.origin(request); err == nil {
		view.Callback = origin + oauthCallbackPath
	}
	for _, provider := range app.manifest.Network.OAuth {
		count := loginCount{Key: provider.Key, ForApp: provider.ForApp()}
		if provider.ForApp() {
			found := 0
			_ = service.db.QueryRowContext(request.Context(), `SELECT count(*) FROM oauth_tokens WHERE app_id = ? AND provider = ? AND holder = ''`,
				app.manifest.ID, provider.Key).Scan(&found)
			count.Connected = found > 0
		} else {
			_ = service.db.QueryRowContext(request.Context(), `SELECT count(*) FROM oauth_tokens WHERE app_id = ? AND provider = ? AND holder <> ''`,
				app.manifest.ID, provider.Key).Scan(&count.People)
		}
		view.Logins = append(view.Logins, count)
	}
	return view
}
