package organization

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The sign-in screen's "회사 계정으로 로그인": a person's
// work email names its domain, and the SSO connection the server's list
// gives that domain, when its SAML or OIDC sign-in is on, is where the sign-in
// starts — one connection a domain, so the answer is never a guess. Which domains a server has
// isn't told: an address with none gets the same one answer, and the tries
// are limited as sign-in's are (request_limits.go).

type samlFindInput struct {
	Email string `json:"email"`
}

// connectionLoginsSQL selects the logins that are on, SAML and OIDC alike: a
// connection has one at most (enterprise_oidc_config.go).
const connectionLoginsSQL = `SELECT [[connection_id]], 'saml' AS [[method]], [[id]], [[enforcement]]
		FROM {{leafen_saml_providers}} WHERE [[enabled]] = 1
	UNION ALL SELECT [[connection_id]], 'oidc', [[id]], [[enforcement]]
		FROM {{leafen_oidc_providers}} WHERE [[enabled]] = 1 AND [[client_id]] <> '' AND [[secret_cipher]] <> ''`

// findSAMLConnection answers with the SSO connection whose sign-in an
// email's domain starts, and which way it signs in.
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
	answer := leafen.SSOFindResponse{}
	err := event.App.DB().NewQuery(`
		SELECT [[login]].[[connection_id]], [[login]].[[method]], [[login]].[[id]] FROM {{leafen_server_domains}} [[domain]]
		JOIN (`+connectionLoginsSQL+`) [[login]] ON [[login]].[[connection_id]] = [[domain]].[[connection_id]]
		WHERE [[domain]].[[domain]] = {:domain} AND [[domain]].[[status]] = 'verified' LIMIT 1
	`).Bind(dbx.Params{"domain": domain}).Row(&answer.ConnectionID, &answer.Method, &answer.Provider)
	if errors.Is(err, sql.ErrNoRows) {
		return samlAPIError(event, errSAMLProviderNotFound, "find-domain")
	}
	if err != nil {
		return samlAPIError(event, err, "find-read")
	}
	// An app built before connections reads organizationId; the start
	// address takes the connection's id under either name. One built before
	// OIDC connections starts them at SAML's address, which leads on to
	// their own (beginSAMLSignIn).
	answer.OrganizationID = answer.ConnectionID
	if answer.Method == leafen.SSOMethodSAML {
		answer.Provider = ""
	}
	return event.JSON(http.StatusOK, answer)
}

// companySignInOffered says whether any SSO connection signs in by a
// verified domain, for the core's runtime settings, and whether one of them
// takes single sign-on only, which puts the company sign-in first on the
// sign-in screen. One with a button of its own there is first by that button
// (internal/app/sso_oidc_providers.go) and doesn't count; one with no
// verified domain, which the screen leads nobody to, is told of nowhere.
func companySignInOffered(app core.App) (offered, ssoOnly bool) {
	const byDomain = `SELECT 1 FROM {{leafen_server_domains}} [[domain]]
			JOIN (` + connectionLoginsSQL + `) [[login]] ON [[login]].[[connection_id]] = [[domain]].[[connection_id]]
			WHERE [[domain]].[[status]] = 'verified'`
	err := app.DB().NewQuery(`
		SELECT EXISTS (`+byDomain+`), EXISTS (`+byDomain+` AND [[login]].[[enforcement]] != 'optional'
			AND NOT EXISTS (SELECT 1 FROM {{leafen_oidc_providers}} [[button]]
				WHERE [[login]].[[method]] = 'oidc' AND [[button]].[[id]] = [[login]].[[id]] AND [[button]].[[people]] = {:anyone}))
	`).Bind(dbx.Params{"anyone": leafen.OIDCPeopleAnyone}).Row(&offered, &ssoOnly)
	// dropped read: an offer on the sign-in screen only; unread, company sign-in isn't offered this time
	return err == nil && offered, err == nil && ssoOnly
}
