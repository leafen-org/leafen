package organization

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The sign-in screen's "회사 계정으로 로그인": a person's
// work email names its domain, and the SSO connection the server's list
// gives that domain, when its SAML sign-in is on, is where the sign-in
// starts — one connection a domain, so the answer is never a guess. Which domains a server has
// isn't told: an address with none gets the same one answer, and the tries
// are limited as sign-in's are (request_limits.go).

type samlFindInput struct {
	Email string `json:"email"`
}

// findSAMLConnection answers with the SSO connection whose SAML sign-in an
// email's domain starts.
func findSAMLConnection(event *core.RequestEvent) error {
	input := samlFindInput{}
	if err := event.BindBody(&input); err != nil {
		return samlAPIError(event, errSAMLProviderNotFound, "find-bind")
	}
	email := strings.TrimSpace(input.Email)
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 || len(email) > 320 {
		return samlAPIError(event, errSAMLProviderNotFound, "find-email")
	}
	domain := strings.ToLower(strings.TrimSuffix(email[at+1:], "."))
	var connectionID string
	err := event.App.DB().NewQuery(`
		SELECT [[provider]].[[connection_id]] FROM {{leafen_server_domains}} [[domain]]
		JOIN {{leafen_saml_providers}} [[provider]] ON [[provider]].[[connection_id]] = [[domain]].[[connection_id]]
		WHERE [[domain]].[[domain]] = {:domain} AND [[domain]].[[status]] = 'verified' AND [[provider]].[[enabled]] = 1
	`).Bind(dbx.Params{"domain": domain}).Row(&connectionID)
	if errors.Is(err, sql.ErrNoRows) {
		return samlAPIError(event, errSAMLProviderNotFound, "find-domain")
	}
	if err != nil {
		return samlAPIError(event, err, "find-read")
	}
	// An app built before connections reads organizationId; the start
	// address takes the connection's id under either name.
	return event.JSON(http.StatusOK, map[string]string{"connectionId": connectionID, "organizationId": connectionID})
}

// companySignInAvailable says whether any SSO connection signs in with SAML
// by a verified domain, for the core's runtime settings.
func companySignInAvailable(app core.App) bool {
	var found int
	err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_server_domains}} [[domain]]
			JOIN {{leafen_saml_providers}} [[provider]] ON [[provider]].[[connection_id]] = [[domain]].[[connection_id]]
			WHERE [[domain]].[[status]] = 'verified' AND [[provider]].[[enabled]] = 1)
	`).Row(&found)
	// dropped read: an offer on the sign-in screen only; unread, company sign-in isn't offered this time
	return err == nil && found == 1
}
