//go:build !leafen_noapps

package app

import (
	"encoding/json"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// setAppStrictRoute puts the apps of the server's own workspaces — those
// outside any organization — under strict mode or takes them out (the
// server's own switch stays above it). An organization's is its own, set in
// its settings' Apps (PUT /organizations/{organizationId}/apps/settings).
func setAppStrictRoute(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	user, _ := authenticatedUser(event)
	input := appStrictInput{}
	if err := json.NewDecoder(event.Request.Body).Decode(&input); err != nil {
		return appPlatformFailure(event, bodyRefusal(errAppInputInvalid, "strict mode choice", err))
	}
	if refused := appServerTenancyRefusal(event.App, input.TenancyKey,
		"every app on the server at once goes under strict mode with strictNetwork in PUT /admin/apps/settings"); refused != nil {
		return appPlatformFailure(event, refused)
	}
	// A key's call asks its person once the setting reads (user_key_acting_ask.go).
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	if err := setAppTenancyStrict(event.App, input.TenancyKey, user.Id, input.Strict); err != nil {
		return appPlatformFailure(event, err)
	}
	tenancies, err := appTenancies(event.App)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	return event.JSON(http.StatusOK, tenancies)
}
