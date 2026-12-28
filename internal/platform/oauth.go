package platform

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
	"leafen.org/leafen/internal/signinreturn"
)

// Outside logins (docs/platform-apps.md "Outside logins"), as a page
// plugin's: a person connects the app to their account at a provider — or
// the administrator connects the app's own (owner "app") — through the
// provider's page; the platform keeps the tokens encrypted (oauth_tokens.go)
// and the relay fills {{oauth:KEY}} where an entry names the login, renewing a
// token that ran out.
//
// A login goes by the registration the administrator gave, the app's secrets
// KEY_CLIENT_ID and KEY_CLIENT_SECRET, and its provider sends people back to
// /a/_platform/oauth/callback, which the administrator registers with it
// (oauth_returns.go, as the server's address changes); or,
// where they gave none, by one the app carries (oauth_client.go), whose answer
// comes to the person's own computer (oauth_answer.go).
//
// A login stays with the browser it was started in (internal/signinreturn):
// whoever comes back in another is asked first whose Leafen it is for, or
// one member could be given another's account by sending them the address of
// a login of their own.

// oauthCallbackPath is where every app's logins come back.
const oauthCallbackPath = signinreturn.AppLoginBack

var errOAuthNotReady = outbound.Named(reasonNotSet, errors.New("the administrator hasn't given this login's client ID yet"))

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

// loginOf is the login a request of a person's names, theirs to connect: one
// of the app's own is the administrator's. It answers the refusal itself.
func (service *Service) loginOf(response http.ResponseWriter, request *http.Request) (app *installed, identity account.Identity, provider outbound.Provider, ok bool) {
	if app, identity, ok = service.allower(response, request); !ok {
		return app, identity, provider, false
	}
	if provider, ok = app.manifest.providerNamed(request.PathValue("key")); !ok {
		refuse(response, http.StatusNotFound, "oauth_not_found", "The app has no such external login.")
		return app, identity, provider, false
	}
	if provider.ForApp() {
		if admin, err := service.checks.Administrator(request.Context(), identity.UserID); err != nil || !admin {
			refuse(response, http.StatusForbidden, "not_administrator", "Only the server's administrator connects and disconnects the app's own login.")
			return app, identity, provider, false
		}
	}
	return app, identity, provider, true
}

// loginSecret is what a login under way keeps sealed: its PKCE verifier; its
// state, for one whose address is made as the Leafen app opens it; the address
// of the server it was begun at, for one that comes back to another name of
// the computer; and whether it was begun in the Leafen app.
type loginSecret struct {
	Verifier string `json:"verifier"`
	State    string `json:"state,omitempty"`
	From     string `json:"from,omitempty"`
	InApp    bool   `json:"inApp,omitempty"`
}

// opened reads one; a login begun before a server's update kept its verifier alone.
func (service *Service) openedSecret(sealed string) (loginSecret, error) {
	plain, err := service.checks.Unseal(sealed)
	kept := loginSecret{}
	if err == nil && json.Unmarshal([]byte(plain), &kept) != nil {
		kept = loginSecret{Verifier: plain}
	}
	return kept, err
}

// startOAuth makes a one-time state for who connects and answers the
// provider's login address: POST /a/<slug>/_/oauth/<key> for a person's own
// login, the administrator's for one the app owns. The tab opened for it, where
// the body names one ({"tab"}), goes there (internal/pressedtabs). A login by the
// registration the app carries is answered with the road it goes by, too
// (oauth_answer.go).
func (service *Service) startOAuth(response http.ResponseWriter, request *http.Request) {
	app, identity, provider, ok := service.loginOf(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	if service.outsideClosed(ctx) {
		refuse(response, http.StatusForbidden, errOutsideClosed.Reason, errOutsideClosed.Message)
		return
	}
	client, err := service.registration(ctx, app, provider)
	if err != nil {
		refuse(response, http.StatusConflict, "oauth_not_ready", errOAuthNotReady.Error()+".")
		return
	}
	origin, err := service.origin(request)
	if err != nil || service.checks.Seal == nil {
		refuse(response, http.StatusServiceUnavailable, "oauth_not_ready", "This server can't start a login now.")
		return
	}
	opened := startAsked{}
	_ = readJSON(request, &opened) // Most name none, with no body.
	if provider.Account != "" {
		if refused := service.anotherAccount(ctx, app, provider, identity.UserID); refused != nil {
			refuseAs(response, refused)
			return
		}
		// Its person is logged in as one of theirs there already, and means another.
		provider = provider.Asking()
	}
	begun := loginBegun{app: app, provider: provider, client: client, userID: identity.UserID, inApp: opened.InApp,
		redirect: service.returnFor(request, app, provider, client, origin)}
	if client.Carried {
		service.carriedRoad(request, &begun, opened)
	} else if service.landing(begun.redirect) != origin+oauthCallbackPath {
		begun.from = origin // It comes back to the server by another address, where its person may not be logged in.
	}
	made, err := service.keepBegun(ctx, &begun)
	if err == nil {
		// Begun anew, the one before is asked about no more.
		err = service.dropHeld(ctx, app.manifest.ID, provider.Named(), holder(provider, identity.UserID))
	}
	address := ""
	if err == nil && begun.redirect != "" {
		address, err = outbound.AuthorizeAddress(begun.provider, client.ID, begun.redirect, made.State, made.Verifier)
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "oauth_failed", "The login couldn't start.")
		return
	}
	if begun.road != roadHere {
		answer(response, begun.told(made, address))
		return
	}
	service.returns.Mark(response.Header(), request, service.landing(begun.redirect), made.State)
	told := map[string]any{"authorizeUrl": address, "sent": service.tabs.Sends(request, app.manifest.Slug, opened.Tab, address)}
	if opened.InApp {
		// The page stays where it is, and sees by this that the login was connected since (platform-web/src/login.ts followLogin).
		told["was"] = service.oauthAccountOf(ctx, app, provider, identity.UserID)
	}
	answer(response, told)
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
	one, err := service.waitingHere(ctx, query.Get("state"), request.URL.Path)
	if err == nil && request.Method != http.MethodPost && query.Get("code") != "" && !service.returns.Same(response.Header(), request, service.landing(one.redirect), query.Get("state")) {
		if question, ok := service.loginQuestion(ctx, request, one); ok {
			service.returns.Ask(response, request, question)
			return
		}
		query = url.Values{}
	}
	// fail is what went wrong as its person reads it, code as whoever keeps the app does, "" for what the line says whole.
	fail := func(why signinreturn.EndedLine, code string) {
		signinreturn.Tell(response, request, signinreturn.Told{Title: signinreturn.UnfinishedTitle, Body: why, Code: code, Icon: returnIcon, Status: http.StatusBadRequest})
	}
	if err == nil {
		err = service.take(ctx, one)
	}
	switch {
	case err != nil:
		fail(signinreturn.ExpiredBody, "")
		return
	case canceled:
		signinreturn.Tell(response, request, signinreturn.Told{Title: signinreturn.CanceledTitle, Body: signinreturn.CanceledBody, Icon: returnIcon})
		return
	case query.Get("code") == "":
		fail(signinreturn.RefusedBody, "")
		return
	}
	came, err := service.connect(ctx, &one, query)
	switch {
	case errors.Is(err, errLoginAppGone):
		fail(signinreturn.AppGoneBody, "")
	case errors.Is(err, errLoginGone):
		fail(signinreturn.LoginGoneBody, "")
	case err != nil:
		fail(signinreturn.BrokenBody, err.Error())
	case one.inApp:
		// Its person is in the Leafen app, and this browser may be no one's here, or another's.
		said := signinreturn.AppLoginCame{Connected: true, Account: came.Account, App: one.app.manifest.NameIn(signinreturn.LanguageOf(request))}
		if came.Held != nil {
			said.Held, said.Account = true, came.Held.Now
		}
		signinreturn.TellServer(response, request, cmp.Or(one.from, strings.TrimSuffix(service.landing(one.redirect), oauthCallbackPath)), &said)
	default:
		next := Prefix + one.app.manifest.Slug + "/?connected=" + url.QueryEscape(one.key)
		if one.from != "" && one.from != "http://"+request.Host {
			// Begun at another name of this computer, where its person is logged in.
			signinreturn.Tell(response, request, signinreturn.Told{Title: signinreturn.Connected, Body: signinreturn.BackToApp, Icon: returnIcon, Next: one.from + next})
			return
		}
		http.Redirect(response, request, next, http.StatusSeeOther)
	}
}

// returnIcon is the picture over the pages an outside login comes back to.
const returnIcon = "/favicon.ico"

// loginQuestion is what someone is asked who came back in another browser
// than the login was started in; ok is false with nothing left to ask.
func (service *Service) loginQuestion(ctx context.Context, request *http.Request, one waitingLogin) (signinreturn.Question, bool) {
	question := signinreturn.Question{Language: signinreturn.LanguageOf(request), Icon: returnIcon}
	app := service.appByID(one.appID)
	if app == nil || service.checks.Accounts == nil {
		return question, false
	}
	provider, declared := app.manifest.providerNamed(one.key)
	authorize, err := url.Parse(provider.AuthorizeURL)
	found, unread := service.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{one.userID}, Most: 1})
	if !declared || err != nil || unread != nil || len(found) == 0 {
		return question, false
	}
	question.Name, question.Email = found[0].Name, found[0].Email
	question.Service, question.App = authorize.Hostname(), app.manifest.NameIn(question.Language)
	return question, true
}

// dropLogins forgets an app's logins as it is removed.
func dropLogins(ctx context.Context, tx *sql.Tx, appID string) error {
	for _, table := range loginTables {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE app_id = ?`, appID); err != nil {
			return err
		}
	}
	return nil
}

// loginTables are where an app's logins are: those under way, those
// connected, and those whose person is asked which account it is to be.
var loginTables = []string{"oauth_states", "oauth_tokens", "oauth_held"}

// dropLoginsOf forgets what a person whose account is deleted connected, or was connecting.
func (service *Service) dropLoginsOf(ctx context.Context, userID string) error {
	_, tokens := service.db.ExecContext(ctx, `DELETE FROM oauth_tokens WHERE holder = ?`, userID)
	_, states := service.db.ExecContext(ctx, `DELETE FROM oauth_states WHERE user_id = ?`, userID)
	_, held := service.db.ExecContext(ctx, `DELETE FROM oauth_held WHERE user_id = ?`, userID)
	return errors.Join(tokens, states, held)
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

// loginLife is how long a login under way, or one its person is asked about, stands.
func loginLife(now time.Time) string {
	return now.UTC().Add(outbound.StateLife).Format(time.RFC3339)
}
