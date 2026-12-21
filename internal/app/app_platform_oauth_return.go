//go:build !leafen_noapps

package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/outbound"
	"leafen.org/leafen/internal/signinreturn"
)

// Where an app's outside sign-in (app_platform_oauth.go) comes back.

// appOAuthStarted is the sign-in a state finds under way.
func appOAuthStarted(app core.App, state, language string) (signInStarted, error) {
	row := struct {
		InstallID   string `db:"install_id"`
		Provider    string `db:"provider"`
		PersonID    string `db:"person_id"`
		RedirectURI string `db:"redirect_uri"`
	}{}
	found, err := queryOne(app.DB().NewQuery(`SELECT [[install_id]], [[provider]], [[person_id]], [[redirect_uri]]
		FROM {{leafen_app_oauth_states}} WHERE [[state_hash]] = {:hash} AND [[expires_at]] >= {:now}`).
		Bind(dbx.Params{"hash": outbound.StateHash(state), "now": time.Now().UnixMilli()}), &row)
	if err != nil {
		return signInStarted{}, err
	}
	if !found {
		return signInStarted{}, errSignInNotUnderWay
	}
	install, err := loadAppInstall(app, row.InstallID)
	if err != nil {
		return signInStarted{}, err
	}
	_, manifest, err := loadAppPackage(app, install.PackageHash)
	if err != nil {
		return signInStarted{}, err
	}
	provider, ok := appOAuthProvider(manifest, row.Provider)
	if !ok {
		return signInStarted{}, errSignInNotUnderWay
	}
	return signInStarted{Back: row.RedirectURI, PersonID: row.PersonID,
		Question: signinreturn.Question{Service: signInSite(provider.AuthorizeURL), App: appLocalText(manifest.Name, language)}}, nil
}

// appOAuthCallbackCallWords are what a call to the address an app's
// sign-in comes back to hears.
const appOAuthCallbackCallWords = "Check state: no login for an app Leafen started is waiting with it. " +
	"This is where the provider sends the person's browser back after they log in; the app starts one " +
	"(POST /apps/{installId}/oauth/{provider}/start, with its own token) and gives the authorizeUrl they open."

// appOAuthCallbackRoute is where a provider sends the person back: the
// sign-in completes and the page says so (signInCallbackPage). A browser it
// wasn't started in — an app's own frame, which has no address, marks none —
// is asked first (sign_in_returned.go).
func appOAuthCallbackRoute(event *core.RequestEvent) error {
	query, canceled, asked := signInCameBack(event, func(state string) (signInStarted, error) {
		return appOAuthStarted(event.App, state, signinreturn.LanguageOf(event.Request))
	})
	if asked {
		return nil
	}
	// The provider trades the code in its own time; kept after it is the one connection.
	giveTurnsBack(event.Request)
	install, provider, err := completeAppOAuth(event.Request.Context(), event.App, query.Get("state"), query.Get("code"))
	if err != nil && !canceled {
		// The person reads a plain sentence; the administrator finds the cause in the log.
		event.App.Logger().Warn("leafen app sign-in failed", "install", install.ID, "provider", provider, "error", err)
	}
	page := signInCallbackPage{
		Done: [2]string{"Connected.", "연결했습니다."},
		Failed: [2]string{"Couldn’t connect: the login expired, was refused or failed. Try again from the app.",
			"연결하지 못했습니다. 로그인이 만료됐거나 거부됐거나 실패했습니다. 앱에서 다시 시도하세요."},
		Result:    map[string]any{"type": "leafen:oauth", "install": install.ID, "provider": provider, "ok": err == nil},
		AnyOrigin: true,
		Back:      "/",
		Code:      errorCodeAppOAuthFailed, Call: appOAuthCallbackCallWords,
	}
	if canceled {
		return page.canceled(event)
	}
	return page.write(event, err == nil)
}
