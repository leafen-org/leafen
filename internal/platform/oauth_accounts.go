package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// The outside logins that are connected (oauth.go), as their person sees them
// and may let go of them, and as whoever keeps the app does.

// oauthAccount is one of the app's logins as its person sees it, or one more
// account of theirs in it, whose Key is KEY:NAME (several_accounts.go). Their
// page alone is told whose account it is and where: the app hears that it is
// connected, and since when (platform-web/src/screen.ts).
type oauthAccount struct {
	Key       string `json:"key"`
	ForApp    bool   `json:"forApp,omitempty"`
	Connected bool   `json:"connected"`
	Since     string `json:"since,omitempty"`
	// Account is whose it is at the service, "" where the service didn't say,
	// and Service the host people log in at.
	Account string `json:"account,omitempty"`
	Service string `json:"service,omitempty"`
	// Carried says it would go by the registration the app carries now.
	Carried bool `json:"carried,omitempty"`
	// Held is another account that just logged in, which takes the place of
	// this one once its person says so.
	Held *heldAccount `json:"held,omitempty"`
	// Same is what the app calls it already, where its person connected one
	// account under two names (several_accounts.go).
	Same    string `json:"same,omitempty"`
	subject string
}

type heldAccount struct {
	Was string `json:"was"`
	Now string `json:"now"`
}

// connectedAs keeps a login just answered. Where another account is connected
// already, its person says first which it is to be (answerHeld): it may be the
// browser's, and not the one they meant.
func (service *Service) connectedAs(ctx context.Context, one *waitingLogin, provider outbound.Provider, came connection) (oauthAccount, error) {
	who := holder(provider, one.userID)
	was, before, err := service.accountOf(ctx, one.appID, provider.Named(), who)
	if err != nil {
		return oauthAccount{}, err
	}
	if before && was.Another(came.Account) {
		if err := service.holdAccount(ctx, one, provider, came); err != nil {
			return oauthAccount{}, err
		}
		return service.oauthAccountOf(ctx, one.app, provider, one.userID), nil
	}
	return service.keepConnected(ctx, one.app, provider, one.userID, came)
}

// keepConnected keeps a login as connected, in place of any before.
func (service *Service) keepConnected(ctx context.Context, app *installed, provider outbound.Provider, userID string, came connection) (oauthAccount, error) {
	was, who := service.connected(ctx, app, provider, userID), holder(provider, userID)
	if err := service.keepTokens(ctx, app, provider, who, came); err != nil {
		return oauthAccount{}, err
	}
	if err := service.dropHeld(ctx, app.manifest.ID, provider.Named(), who); err != nil {
		return oauthAccount{}, err
	}
	service.notedLogin(ctx, userID, app, provider, was, true)
	if who == "" {
		service.doorsAnswered(context.WithoutCancel(ctx), app, userID)
	}
	return service.oauthAccountOf(ctx, app, provider, userID), nil
}

// accountOf is whose a connected login is, and whether it is connected.
func (service *Service) accountOf(ctx context.Context, appID, key, who string) (loginAccount, bool, error) {
	kept, whose := "", loginAccount{}
	err := service.db.QueryRowContext(ctx, `SELECT account FROM oauth_tokens WHERE app_id = ? AND provider = ? AND holder = ?`, appID, key, who).Scan(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		return whose, false, nil
	}
	if err == nil && kept != "" {
		err = json.Unmarshal([]byte(kept), &whose)
	}
	return whose, err == nil, err
}

// holdAccount keeps the tokens of another account for as long as a login stands, sealed.
func (service *Service) holdAccount(ctx context.Context, one *waitingLogin, provider outbound.Provider, came connection) error {
	sealed, err := service.checks.Seal(jsonOf(came.Tokens))
	if err != nil {
		return err
	}
	_, err = service.db.ExecContext(ctx, `INSERT INTO oauth_held (app_id, provider, holder, user_id, tokens, client, account, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (app_id, provider, holder) DO UPDATE SET user_id = excluded.user_id, tokens = excluded.tokens, client = excluded.client,
			account = excluded.account, expires_at = excluded.expires_at`,
		one.appID, provider.Named(), holder(provider, one.userID), one.userID, sealed, jsonOf(came.Client), jsonOf(came.Account), loginLife(time.Now()))
	return err
}

func (service *Service) dropHeld(ctx context.Context, appID, key, who string) error {
	_, err := service.db.ExecContext(ctx, `DELETE FROM oauth_held WHERE app_id = ? AND provider = ? AND holder = ? OR expires_at < ?`, appID, key, who,
		time.Now().UTC().Format(time.RFC3339))
	return err
}

// answerHeld takes which account a login is to be: POST
// /a/<slug>/_/oauth/<key>/held {"replace": true}, or false for the one connected.
func (service *Service) answerHeld(response http.ResponseWriter, request *http.Request) {
	app, identity, provider, ok := service.loginOf(response, request)
	if !ok {
		return
	}
	ctx, said := request.Context(), struct {
		Replace *bool `json:"replace"`
	}{}
	if err := readJSON(request, &said); err != nil || said.Replace == nil {
		refuse(response, http.StatusBadRequest, "oauth_held_invalid", `This takes {"replace": true}, or false to keep the account connected.`)
		return
	}
	who, sealed, client, whose, until := holder(provider, identity.UserID), "", "", "", ""
	err := service.db.QueryRowContext(ctx, `SELECT tokens, client, account, expires_at FROM oauth_held WHERE app_id = ? AND provider = ? AND holder = ? AND expires_at >= ?`,
		app.manifest.ID, provider.Named(), who, time.Now().UTC().Format(time.RFC3339)).Scan(&sealed, &client, &whose, &until)
	if err != nil {
		refuse(response, http.StatusConflict, "oauth_over", "This login is over. Start it again.")
		return
	}
	if !*said.Replace {
		if err := service.dropHeld(ctx, app.manifest.ID, provider.Named(), who); err != nil {
			refuse(response, http.StatusInternalServerError, "oauth_failed", "It wasn't kept.")
			return
		}
		answer(response, map[string]any{"ok": true, "login": service.oauthAccountOf(ctx, app, provider, identity.UserID)})
		return
	}
	came := connection{}
	plain, err := service.checks.Unseal(sealed)
	if err == nil {
		err = errors.Join(json.Unmarshal([]byte(plain), &came.Tokens), json.Unmarshal([]byte(client), &came.Client), json.Unmarshal([]byte(whose), &came.Account))
	}
	if err == nil {
		// What they waited is off the token's time.
		at, _ := time.Parse(time.RFC3339, until)
		if expires := came.Tokens.Expires(at.Add(-outbound.StateLife)); !expires.IsZero() {
			came.Tokens.ExpiresIn = strconv.Itoa(max(1, int(time.Until(expires).Seconds())))
		}
		login := oauthAccount{}
		if login, err = service.keepConnected(ctx, app, provider, identity.UserID, came); err == nil {
			answer(response, map[string]any{"ok": true, "login": login})
			return
		}
	}
	refuse(response, http.StatusInternalServerError, "oauth_failed", "It wasn't kept.")
}

// oauthAccountOf is one of the app's logins as a person sees it.
func (service *Service) oauthAccountOf(ctx context.Context, app *installed, provider outbound.Provider, userID string) oauthAccount {
	who, since, whose := holder(provider, userID), "", ""
	view := oauthAccount{Key: provider.Named(), ForApp: provider.ForApp()}
	if login, err := url.Parse(provider.AuthorizeURL); err == nil {
		view.Service = login.Hostname()
	}
	if client, err := service.registration(ctx, app, provider); err == nil {
		view.Carried = client.Carried
	}
	if service.db.QueryRowContext(ctx, `SELECT connected_at, account FROM oauth_tokens WHERE app_id = ? AND provider = ? AND holder = ?`,
		app.manifest.ID, provider.Named(), who).Scan(&since, &whose) != nil {
		return view
	}
	is := accountKept(whose)
	view.Connected, view.Since, view.Account, view.subject = true, since, is.Name, is.Subject
	now := ""
	if service.db.QueryRowContext(ctx, `SELECT account FROM oauth_held WHERE app_id = ? AND provider = ? AND holder = ? AND expires_at >= ?`,
		app.manifest.ID, provider.Named(), who, time.Now().UTC().Format(time.RFC3339)).Scan(&now) == nil {
		view.Held = &heldAccount{Was: view.Account, Now: accountKept(now).Name}
	}
	return view
}

func accountKept(kept string) loginAccount {
	whose := loginAccount{}
	_ = json.Unmarshal([]byte(kept), &whose)
	return whose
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
			views := service.accountsConnected(request.Context(), app, provider, identity.UserID)
			if provider.ForApp() {
				// Whose the app's own is, and which it is to be, is its administrator's to know.
				if admin, err := service.checks.Administrator(request.Context(), identity.UserID); err != nil || !admin {
					views[0].Account, views[0].Held = "", nil
				}
			}
			accounts = append(accounts, views...)
		}
	}
	answer(response, map[string]any{"logins": accounts})
}

// disconnectOAuth forgets a person's own login, or — the administrator's to
// do, as they press for it (?pressed=true, by Leafen's page) — the app's.
func (service *Service) disconnectOAuth(response http.ResponseWriter, request *http.Request) {
	app, identity, provider, ok := service.loginOf(response, request)
	if !ok {
		return
	}
	if provider.ForApp() && request.URL.Query().Get("pressed") != "true" {
		refuse(response, http.StatusConflict, "not_pressed", "The administrator disconnects the app's own login by a press: everyone who uses the app calls by it.")
		return
	}
	ctx, who := request.Context(), holder(provider, identity.UserID)
	was := service.connected(ctx, app, provider, identity.UserID)
	_, err := service.db.ExecContext(ctx, `DELETE FROM oauth_tokens WHERE app_id = ? AND provider = ? AND holder = ?`, app.manifest.ID, provider.Named(), who)
	if err = errors.Join(err, service.dropHeld(ctx, app.manifest.ID, provider.Named(), who)); err != nil {
		refuse(response, http.StatusInternalServerError, "oauth_failed", "It wasn't disconnected.")
		return
	}
	service.notedLogin(ctx, identity.UserID, app, provider, was, false)
	answer(response, map[string]any{"ok": true})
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
	// Carried is the ID of the registration the app carries, and Own says the
	// administrator gave one of theirs, which it goes by instead.
	Carried string `json:"carried,omitempty"`
	Own     bool   `json:"own,omitempty"`
	// Before are how many are connected by another registration than the one
	// it goes by now: they stay so until they connect again.
	Before int `json:"before,omitempty"`
	// Earlier is the return address its service still has, from before the
	// server's address changed, and Added says the administrator added the one
	// it has now (oauth_returns.go).
	Earlier string `json:"earlier,omitempty"`
	Added   bool   `json:"added,omitempty"`
}

// loginsOf is an app's outside logins for the administrator, nil for an app with none.
func (service *Service) loginsOf(request *http.Request, app *installed) *loginsView {
	if app.manifest.Network == nil || len(app.manifest.Network.OAuth) == 0 {
		return nil
	}
	ctx, view := request.Context(), &loginsView{}
	if origin, err := service.outward(request); err == nil {
		view.Callback = origin + oauthCallbackPath
	}
	for _, provider := range app.manifest.Network.OAuth {
		count := loginCount{Key: provider.Key, ForApp: provider.ForApp()}
		if provider.Client != nil {
			count.Carried = provider.Client.ID
		}
		client, err := service.registration(ctx, app, provider)
		if count.Own = err == nil && !client.Carried; count.Own {
			count.Earlier, count.Added = service.earlierReturn(ctx, app, provider, client, view.Callback)
		}
		found := 0
		_ = service.db.QueryRowContext(ctx, `SELECT count(DISTINCT holder), count(DISTINCT holder) FILTER (WHERE `+byAnother+`)
			FROM oauth_tokens WHERE app_id = ?1 AND `+accountsOfLogin+` = ?2 AND (holder = '') = ?5`,
			app.manifest.ID, provider.Key, client.ID, client.Carried, provider.ForApp()).Scan(&found, &count.Before)
		if provider.ForApp() {
			count.Connected = found > 0
		} else {
			count.People = found
		}
		view.Logins = append(view.Logins, count)
	}
	return view
}

// byAnother says of a row of oauth_tokens that its tokens came from another
// registration than the one with ID ?3, which the app carries where ?4. One
// kept from before registrations were is the administrator's.
const byAnother = `CASE WHEN client = '' THEN ?4 ELSE json_extract(client, '$.id') <> ?3 OR ifnull(json_extract(client, '$.carried'), 0) <> ?4 END`

// loginNamed is one of an app's logins as the administrator's screen names it: "app:<slug>" and its key.
func (service *Service) loginNamed(asked, key string) (*installed, outbound.Provider, bool) {
	slug, ok := appSlug(asked)
	app, held := service.app(slug)
	if !ok || !held {
		return nil, outbound.Provider{}, false
	}
	provider, declared := app.manifest.provider(key)
	return app, provider, declared
}

// adminLoginsAgain ends the logins connected by another registration than the
// one an app's login goes by now, so each is connected again by that:
// {"app": "app:<slug>", "key"}.
func (service *Service) adminLoginsAgain(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		App string `json:"app"`
		Key string `json:"key"`
	}{}
	if err := readJSON(request, &asked); err != nil {
		refuse(response, http.StatusBadRequest, "oauth_not_found", `This takes {"app": "app:<slug>", "key": "…"}.`)
		return
	}
	app, provider, declared := service.loginNamed(asked.App, asked.Key)
	if !declared {
		refuse(response, http.StatusNotFound, "oauth_not_found", "The app has no such external login.")
		return
	}
	ctx := request.Context()
	client, err := service.registration(ctx, app, provider)
	if err != nil {
		refuse(response, http.StatusConflict, "oauth_not_ready", errOAuthNotReady.Error()+".")
		return
	}
	gone, err := service.db.ExecContext(ctx, `DELETE FROM oauth_tokens WHERE app_id = ?1 AND `+accountsOfLogin+` = ?2 AND `+byAnother, app.manifest.ID, provider.Key, client.ID, client.Carried)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "oauth_failed", "They weren't disconnected.")
		return
	}
	count, _ := gone.RowsAffected()
	service.turned(ctx, identity.UserID, account.Administered{What: account.AppLoginsAgain, App: app.audited(), Of: calledIn(nil, provider.Key), From: "0", To: strconv.FormatInt(count, 10)})
	service.answerConnections(response, ctx, app, identity, map[string]any{"logins": service.loginsOf(request, app)})
}
