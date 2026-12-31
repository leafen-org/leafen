package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The app passwords' routes, in every build: the apps' passwords where the
// app platform is, the services' wherever a service takes them
// (service_app_passwords.go).
func registerAppPasswordRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+appPlatformPersonPasswordsPath, listAppPasswordsRoute)
	event.Router.POST(apiRoot+appPlatformPersonPasswordCreatePath, createAppPasswordRoute).Bind(requestBodyLimit(appPlatformInputMaxBytes))
	event.Router.DELETE(apiRoot+appPlatformPersonPasswordDeletePath, deleteAppPasswordRoute)
}

// appPasswordPerson is the person behind the request — signed in or through
// their key; an app's token can't make or read app passwords.
func appPasswordPerson(event *core.RequestEvent) (*core.Record, bool) {
	user, ok := authenticatedUser(event)
	if !ok {
		_ = apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		return nil, false
	}
	if appTokenCall(event) {
		_ = apiError(event, http.StatusForbidden, errorCodeAppRelayDenied, "An app can't make or read app passwords.")
		return nil, false
	}
	return user, true
}

func appPasswordFailure(event *core.RequestEvent, err error) error {
	switch {
	case errors.Is(err, errAppPasswordInvalid):
		return apiError(event, http.StatusBadRequest, errorCodeAppPasswordInvalid, "Name the password in up to 100 characters on one line.")
	case errors.Is(err, errAppPasswordLimit):
		return apiError(event, http.StatusConflict, errorCodeAppPasswordLimit,
			"An app or a service can have up to 20 passwords; revoke one you don't use.")
	case errors.Is(err, errAppNotUsable), errors.Is(err, sql.ErrNoRows):
		return apiError(event, http.StatusNotFound, errorCodeAppInstallNotFound, "Not found.")
	}
	return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeAppPlatformFailed, "Couldn't change the app.",
		"app.platform", "response", errorCodeAppPlatformFailed, err)
}

func appPasswordList(event *core.RequestEvent, userID string) (appPasswordListResponse, error) {
	origin, err := outwardServerOrigin(event.Request)
	if err != nil {
		return appPasswordListResponse{}, err
	}
	return listAppPasswords(event.Request.Context(), event.App, userID, origin)
}

func listAppPasswordsRoute(event *core.RequestEvent) error {
	user, ok := appPasswordPerson(event)
	if !ok {
		return nil
	}
	response, err := appPasswordList(event, user.Id)
	if err != nil {
		return appPasswordFailure(event, err)
	}
	return event.JSON(http.StatusOK, response)
}

func createAppPasswordRoute(event *core.RequestEvent) error {
	user, ok := appPasswordPerson(event)
	if !ok {
		return nil
	}
	input := appPasswordCreateInput{}
	if event.BindBody(&input) != nil {
		return appPasswordFailure(event, errAppPasswordInvalid)
	}
	// Its name, whichever it signs in to.
	if strings.TrimSpace(input.Name) == "" {
		return apiError(event, http.StatusBadRequest, errorCodeAppPasswordInvalid, "Name the password in up to 100 characters on one line.")
	}
	// The app a password signs in to is named, or the service: one left out
	// is the request's to fix, not an app missing (2026-11-26, an agent asked
	// for a password without one was told "Not found.").
	service := strings.TrimSpace(input.Service)
	if service == "" && (strings.TrimSpace(input.InstallID) == "" || strings.TrimSpace(input.Tenancy) == "") ||
		service != "" && (input.InstallID != "" || input.Tenancy != "") {
		return apiError(event, http.StatusBadRequest, errorCodeAppPasswordInvalid,
			"Check the app password: installId and tenancy name the app it logs in to, or service the service, "+
				"as GET /account/app-passwords lists them.")
	}
	var password appPasswordWire
	var secret string
	by, err := letInByOf(event)
	if err != nil {
		return appPasswordFailure(event, err)
	}
	if service != "" {
		password, secret, err = createServiceAppPassword(event.Request.Context(), event.App, user.Id, service, input.Name, by)
	} else {
		password, secret, err = createAppPassword(event.App, user.Id, input.InstallID, input.Tenancy, input.Name, by)
	}
	if errors.Is(err, errLetInByEnded) {
		return letInByEndedAnswer(event)
	}
	if err != nil {
		return appPasswordFailure(event, err)
	}
	// The name an app signs in with: the person's email, or the password's ID
	// where they have none (appEndpointSignIn takes either).
	username := user.Email()
	if username == "" {
		username = password.ID
	}
	return event.JSON(http.StatusCreated, appPasswordCreateResponse{Password: password, Secret: secret, Username: username})
}

func deleteAppPasswordRoute(event *core.RequestEvent) error {
	user, ok := appPasswordPerson(event)
	if !ok {
		return nil
	}
	passwordID := event.Request.PathValue("passwordId")
	// An app signed in with it stops, as the screen's confirmation says: a
	// key's call asks its person once the password is found (user_key_acting_ask.go).
	remove := func(txApp core.App) error { return deleteAppPassword(txApp, user.Id, passwordID) }
	if err := rehearseBeforeAsking(event, remove); err != nil {
		return appPasswordFailure(event, err)
	}
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	if err := remove(event.App); err != nil {
		return appPasswordFailure(event, err)
	}
	response, err := appPasswordList(event, user.Id)
	if err != nil {
		return appPasswordFailure(event, err)
	}
	return event.JSON(http.StatusOK, response)
}
