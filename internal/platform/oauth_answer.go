package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"leafen.org/leafen/internal/outbound"
	"leafen.org/leafen/internal/signinreturn"
)

// How a login by a registration the app carries is answered where its answer
// comes to the person's own computer (oauth_begun.go): the Leafen app opens it
// (GET /a/_platform/oauth/begin), and the window it was begun in brings what
// came back (POST /a/<slug>/_/oauth/<key>/answer). An answer is taken once,
// all at one time: from who began the login, for its app and key, by what the
// window alone holds, with the state and the address of that very login. One
// that is another's leaves it under way, so the right one may still come.

var (
	errLoginOver    = errors.New("the login is over: it was answered, given up or ran out of time")
	errLoginAppGone = errors.New("the app is gone")
	errLoginGone    = errors.New("the login is gone")
)

// beginOAuth sends the browser the Leafen app opened on to a login's service,
// once: GET /a/_platform/oauth/begin?login=…&back=http://127.0.0.1:<port>/….
// It gives that browser no mark (signinreturn): whoever is sent this address
// begins nothing of their own by it, and their answer goes to their own
// computer, where nothing waits for it.
func (service *Service) beginOAuth(response http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	login, back := signinreturn.AppLoginBegun(request.URL.Query())
	address, err := service.sentOn(ctx, tokenHash(login), back)
	if err != nil {
		signinreturn.Tell(response, request, signinreturn.Told{Title: signinreturn.UnfinishedTitle, Body: signinreturn.ExpiredBody, Icon: returnIcon, Status: http.StatusBadRequest})
		return
	}
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(response, request, address, http.StatusSeeOther)
}

// sentOn is the service's address for a login the Leafen app opens, which it
// comes back from to back.
func (service *Service) sentOn(ctx context.Context, begin, back string) (string, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	one, err := scanWaiting(service.db.QueryRowContext(ctx, `SELECT `+waitingColumns+` FROM oauth_states
		WHERE begin = ? AND begin <> '' AND road = ? AND expires_at >= ?`, begin, roadApp, now))
	if err != nil {
		return "", err
	}
	app := service.appByID(one.appID)
	if app == nil {
		return "", errLoginAppGone
	}
	provider, declared := app.manifest.providerNamed(one.key)
	if !declared || provider.Client == nil || !signinreturn.AppLoginBackAt(back, provider.Client.LoopbackHost(), carriedPath(provider)) {
		return "", errLoginGone
	}
	kept, err := service.openedSecret(one.sealed)
	if err != nil {
		return "", err
	}
	went, err := service.db.ExecContext(ctx, `UPDATE oauth_states SET redirect = ?, begin = '' WHERE state_hash = ? AND begin = ?`, back, one.stateHash, begin)
	if err != nil {
		return "", err
	}
	if once, err := went.RowsAffected(); err != nil || once != 1 {
		return "", errLoginOver
	}
	return outbound.AuthorizeAddress(provider.Asking(), one.client.ID, back, kept.State, kept.Verifier)
}

// waitingHere is the login under way a state names that comes back to the
// server itself, by the path it was sent with.
func (service *Service) waitingHere(ctx context.Context, state, path string) (waitingLogin, error) {
	one, err := scanWaiting(service.db.QueryRowContext(ctx, `SELECT `+waitingColumns+` FROM oauth_states WHERE state_hash = ? AND road = ? AND expires_at >= ?`,
		outbound.StateHash(state), roadHere, time.Now().UTC().Format(time.RFC3339)))
	if err != nil {
		return one, err
	}
	if back, err := url.Parse(one.redirect); err != nil || back.Path != path {
		return one, errLoginOver
	}
	return one, nil
}

// take ends a login under way, for the one who takes it: two that come at once
// don't both go on.
func (service *Service) take(ctx context.Context, one waitingLogin) error {
	gone, err := service.db.ExecContext(ctx, `DELETE FROM oauth_states WHERE state_hash = ? AND road = ? AND user_id = ? AND app_id = ? AND provider = ?
		AND redirect = ? AND expires_at >= ?`, one.stateHash, one.road, one.userID, one.appID, one.key, one.redirect, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return err
	}
	if once, err := gone.RowsAffected(); err != nil || once != 1 {
		return errLoginOver
	}
	return nil
}

// loginAnswer is what the window a login was begun in brings: what it holds
// (Login), and the address its person's browser stopped at, or the query the
// Leafen app was called with; or that it gave the login up (Over).
type loginAnswer struct {
	Login   string `json:"login"`
	Address string `json:"address"`
	Query   string `json:"query"`
	Over    bool   `json:"over"`
}

// answerOAuth takes what the window a login was begun in brings.
func (service *Service) answerOAuth(response http.ResponseWriter, request *http.Request) {
	app, identity, provider, ok := service.loginOf(response, request)
	if !ok {
		return
	}
	ctx, said := request.Context(), loginAnswer{}
	if err := readJSON(request, &said); err != nil || said.Login == "" {
		refuse(response, http.StatusBadRequest, "oauth_not_this", "This isn't the address this login stopped at.")
		return
	}
	one, err := scanWaiting(service.db.QueryRowContext(ctx, `SELECT `+waitingColumns+` FROM oauth_states
		WHERE ticket = ? AND ticket <> '' AND app_id = ? AND provider = ? AND user_id = ? AND road IN (?, ?) AND expires_at >= ?`,
		tokenHash(said.Login), app.manifest.ID, provider.Named(), identity.UserID, roadApp, roadPaste, time.Now().UTC().Format(time.RFC3339)))
	if said.Over {
		if err == nil {
			err = service.take(ctx, one)
		}
		answer(response, map[string]any{"ok": err == nil})
		return
	}
	if err != nil {
		refuse(response, http.StatusConflict, "oauth_over", "This login is over. Start it again.")
		return
	}
	query, its := one.broughtBack(said)
	if !its {
		refuse(response, http.StatusBadRequest, "oauth_not_this", "This isn't the address this login stopped at.")
		return
	}
	if err := service.take(ctx, one); err != nil {
		refuse(response, http.StatusConflict, "oauth_over", "This login is over. Start it again.")
		return
	}
	if query.Get("code") == "" {
		refuse(response, http.StatusConflict, "oauth_refused", "The service didn't let the login go on.")
		return
	}
	came, err := service.connect(ctx, &one, query)
	refused := new(outbound.TokenRefused)
	switch {
	case errors.As(err, &refused) && refused.Why == "invalid_grant":
		// The code: a service's stands a minute or so.
		refuse(response, http.StatusConflict, "oauth_late", "The service says the login's address is over or was used. Start it again.")
	case err != nil:
		panicLog.Warn("leafen app's outside login not connected", "service", Name, "app", app.manifest.ID, "login", provider.Named(), "error", err)
		refuse(response, http.StatusBadGateway, "oauth_failed", "The service didn't finish the login.")
	default:
		answer(response, map[string]any{"ok": true, "login": came})
	}
}

// broughtBack is what a login came back with, as its window brings it, and
// whether it is this login's: the state it was sent with, at the address it
// was sent back to, to the letter. What is brought is read and nothing else:
// nothing opens it, and nothing keeps it.
func (one waitingLogin) broughtBack(said loginAnswer) (url.Values, bool) {
	raw := said.Query
	switch one.road {
	case roadPaste:
		at, query, found := strings.Cut(strings.TrimSpace(said.Address), "?")
		if !found || at != one.redirect {
			return nil, false
		}
		raw, _, _ = strings.Cut(query, "#")
	case roadApp:
		if one.redirect == "" {
			return nil, false
		}
	}
	if len(raw) > 16<<10 {
		return nil, false
	}
	query, err := url.ParseQuery(raw)
	if err != nil {
		return nil, false
	}
	for _, name := range []string{"state", "code", "iss"} {
		if len(query[name]) > 1 {
			return nil, false
		}
	}
	return query, outbound.StateHash(query.Get("state")) == one.stateHash
}

// connect trades what a login came back with for tokens, and keeps them for
// whoever began it, while they may still have it.
func (service *Service) connect(ctx context.Context, one *waitingLogin, query url.Values) (oauthAccount, error) {
	app := service.appByID(one.appID)
	if app == nil {
		return oauthAccount{}, errLoginAppGone
	}
	provider, declared := app.manifest.providerNamed(one.key)
	kept, err := service.openedSecret(one.sealed)
	if !declared || err != nil {
		return oauthAccount{}, errLoginGone
	}
	one.app, one.from, one.inApp = app, kept.From, kept.InApp
	if stays, err := service.mayStay(ctx, app, one.userID); err != nil || !stays {
		return oauthAccount{}, errLoginGone
	}
	if provider.ForApp() {
		if admin, err := service.checks.Administrator(ctx, one.userID); err != nil || !admin {
			return oauthAccount{}, errLoginGone
		}
	}
	client := one.client
	if client.ID == "" {
		// Begun before the server's update: by the administrator's.
		if client, err = service.registration(ctx, app, provider); err != nil {
			return oauthAccount{}, err
		}
	}
	if client.Carried {
		if err := provider.Answered(query.Get("iss")); err != nil {
			return oauthAccount{}, err
		}
	}
	tokens, err := service.tokenRequest(ctx, app, provider, client, url.Values{"grant_type": {"authorization_code"}, "code": {query.Get("code")},
		"redirect_uri": {one.redirect}, "code_verifier": {kept.Verifier}})
	if err != nil {
		return oauthAccount{}, err
	}
	service.cameBack(ctx, app, provider, client, one.redirect)
	return service.connectedAs(ctx, one, provider, connection{Client: client, Account: tokens.Whose(), Tokens: tokens})
}

// jsonOf is a value kept as JSON in a column.
func jsonOf(value any) string {
	raw, _ := json.Marshal(value) // These are strings alone, which always write.
	return string(raw)
}
