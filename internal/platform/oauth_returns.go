package platform

import (
	"context"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// As the server's address changes, an outside login by the administrator's
// client goes on through the return address its service has, which forwards
// here, until the administrator adds the new one there and says so (Server
// admin › Apps, account.SignInReturns). One by the client an app carries comes
// back to the person's own computer, and asks nothing of them.

// returnKey names one of an app's logins among the return addresses kept.
func returnKey(app *installed, provider outbound.Provider) string {
	return Name + ":" + app.manifest.ID + ":" + provider.Key
}

// returnFor is where a login begun at the server's address here comes back:
// at the one the administrator writes at its service (outward), an earlier one
// the service still has, or here itself where that is what it has.
func (service *Service) returnFor(request *http.Request, app *installed, provider outbound.Provider, client outbound.Client, here string) string {
	outward, err := service.outward(request)
	if client.Carried || service.checks.Returns.For == nil || err != nil {
		return here + oauthCallbackPath
	}
	before := false
	if here != outward {
		// Dropped read: unread, it goes back to the address the administrator is shown.
		_ = service.db.QueryRowContext(request.Context(), `SELECT EXISTS (SELECT 1 FROM oauth_tokens WHERE app_id = ? AND `+accountsOfLogin+` = ?)`,
			app.manifest.ID, provider.Key).Scan(&before)
	}
	return service.checks.Returns.For(request.Context(), returnKey(app, provider), client.ID, outward+oauthCallbackPath, here+oauthCallbackPath, before)
}

// outward is the server's address as an administrator writes it at an outside
// service, wherever they have Leafen open: a webhook's, a login's.
func (service *Service) outward(request *http.Request) (string, error) {
	if service.checks.OutwardOrigin == nil {
		return service.origin(request)
	}
	return service.checks.OutwardOrigin(request)
}

// landing is where a browser sent back to a return address ends up.
func (service *Service) landing(back string) string {
	if service.checks.Returns.Landing == nil {
		return back
	}
	return service.checks.Returns.Landing(back)
}

// cameBack keeps the return address a login just came back by, one its
// service has.
func (service *Service) cameBack(ctx context.Context, app *installed, provider outbound.Provider, client outbound.Client, back string) {
	if !client.Carried && service.checks.Returns.Came != nil {
		service.checks.Returns.Came(ctx, returnKey(app, provider), client.ID, back)
	}
}

// earlierReturn is the earlier address a login still goes back through, and
// whether the administrator said the server's own is added.
func (service *Service) earlierReturn(ctx context.Context, app *installed, provider outbound.Provider, client outbound.Client, current string) (string, bool) {
	if client.Carried || current == "" || service.checks.Returns.Earlier == nil {
		return "", false
	}
	return service.checks.Returns.Earlier(ctx, returnKey(app, provider), client.ID, current)
}

// adminLoginReturn is the administrator saying a login's service has the
// server's address now, or taking it back: {"app": "app:<slug>", "key", "added"}.
func (service *Service) adminLoginReturn(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		App   string `json:"app"`
		Key   string `json:"key"`
		Added bool   `json:"added"`
	}{}
	if err := readJSON(request, &asked); err != nil {
		refuse(response, http.StatusBadRequest, "oauth_not_found", `This takes {"app": "app:<slug>", "key": "…", "added": true}.`)
		return
	}
	app, provider, declared := service.loginNamed(asked.App, asked.Key)
	if !declared {
		refuse(response, http.StatusNotFound, "oauth_not_found", "The app has no such external login.")
		return
	}
	ctx := request.Context()
	origin, err := service.outward(request)
	if err != nil || service.checks.Returns.SetAdded == nil {
		refuse(response, http.StatusServiceUnavailable, "oauth_not_ready", "This server can't keep that now.")
		return
	}
	changed, kept, err := service.checks.Returns.SetAdded(ctx, returnKey(app, provider), origin+oauthCallbackPath, asked.Added)
	switch {
	case err != nil:
		refuse(response, http.StatusInternalServerError, "oauth_failed", "It wasn't kept.")
		return
	case !kept:
		refuse(response, http.StatusConflict, "oauth_not_ready", "No one has logged in with it through the app yet, so no redirect URI is kept for it.")
		return
	}
	if changed {
		service.noted(ctx, identity.UserID, account.Administered{What: account.AppLoginReturn, App: app.audited(), Of: calledIn(nil, provider.Key)})
	} else {
		nothingChanged(ctx)
	}
	service.answerConnections(response, ctx, app, identity, map[string]any{"logins": service.loginsOf(request, app)})
}

// AddressAtOutside is what of the apps' keeps the server's address at outside
// services: their logins by the administrator's client, and their webhooks.
func (service *Service) AddressAtOutside(ctx context.Context) (account.AddressAtOutside, error) {
	have := account.AddressAtOutside{}
	for _, app := range service.installedApps() {
		for _, provider := range partOf(app.manifest.Network).OAuth {
			client, err := service.registration(ctx, app, provider)
			if err != nil || client.Carried {
				continue // Not set up, or registered by no administrator.
			}
			have.SignIns = append(have.SignIns, account.OutsideSignIn{Key: returnKey(app, provider), ClientID: client.ID,
				Name: app.manifest.NameIn("en") + " · " + provider.Key, Path: oauthCallbackPath})
		}
	}
	err := service.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM hook_secrets)`).Scan(&have.Webhooks)
	return have, err
}

// CalledFromOutside says a request is to a webhook of an app's, whose sender
// mostly doesn't follow a redirect.
func CalledFromOutside(request *http.Request) bool {
	parts := strings.Split(strings.TrimPrefix(request.URL.Path, Prefix), "/")
	return len(parts) == 4 && parts[0] != "" && parts[1] == "_" && parts[2] == "hooks" && parts[3] != ""
}
