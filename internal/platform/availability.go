package platform

import (
	"context"
	"net/http"

	"leafen.org/leafen/internal/account"
)

// Why an app placed in a page doesn't draw there for a person: the pages ask
// by the app's id when the apps a person may use (pagesApps) leave it out,
// and say it as they say a page plugin's
// (web/src/components/apps/AppUnavailable.tsx, its states) — not installed
// on this server, stopped, revoked, not given to them, or not to guests.
// As a page plugin's, it says whether an app is installed, given to them or
// not — the page they read holds its id already, and the app's own page says
// as much —, and names it only to whom it is given.

// availability answers what holds of an app for the person asking, by its id.
func (service *Service) availability(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.person(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	manage := false
	if service.checks.Administrator != nil {
		// dropped read: unread, the answer offers no administration
		manage, _ = service.checks.Administrator(ctx, identity.UserID)
	}
	var app *installed
	for _, each := range service.installedApps() {
		if each.manifest.ID == request.URL.Query().Get("app") {
			app = each
			break
		}
	}
	if app == nil {
		answer(response, map[string]any{"state": "notInstalled", "canManage": manage})
		return
	}
	// One the app isn't given to hears that alone, as its own page tells them
	// (openApp): not the app's name, nor how it stands.
	if !service.mayUse(ctx, app, identity.UserID) {
		state := "notGranted"
		// Open to every account but guests, it is a guest's want of it.
		if len(app.audience.Groups) == 0 && service.guest(ctx, identity.UserID) {
			state = "guest"
		}
		answer(response, map[string]any{"state": state, "canManage": manage})
		return
	}
	state := "usable"
	switch {
	case app.paused == pausedRevoked && service.revokedWhy(ctx, app) != "":
		state = "revoked"
	case !app.runs() || app.data == nil:
		state = "stopped"
	}
	answer(response, map[string]any{"state": state, "slug": app.manifest.Slug, "name": app.manifest.Name, "canManage": manage})
}

// guest says whether a person is a guest of the server's: one who is in
// pages they were invited to and no organization. Unread, not.
func (service *Service) guest(ctx context.Context, userID string) bool {
	if service.checks.Accounts == nil {
		return false
	}
	found, err := service.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
	return err == nil && len(found) == 1 && found[0].Guest
}
