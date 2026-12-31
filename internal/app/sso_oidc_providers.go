package app

import (
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An SSO connection's OpenID Connect login (leafen_oidc_providers): one a
// connection, beside its SAML settings, of which one at most is on. The
// login itself is the sign-in providers' (auth_provider_http.go), with the
// connection's provider in Google's place; who it signs in is
// sso_oidc_people.go's, and what it requires of the connection's people the
// organization module's, as with SAML.
//
// A provider's id stands in its return address, which an identity provider
// is given before anything is saved here, so it comes from the connection's
// id; the login the server's settings held keeps its own ("oidc").

// storedOIDCProvider is a connection's OIDC login.
type storedOIDCProvider struct {
	ID           string `db:"id"`
	ConnectionID string `db:"connection_id"`
	Enabled      int    `db:"enabled"`
	// Name is the words its button on the login screen gives.
	Name         string `db:"name"`
	Issuer       string `db:"issuer"`
	ClientID     string `db:"client_id"`
	SecretCipher string `db:"secret_cipher"`
	Scopes       string `db:"scopes"`
	// People: whoever the provider vouches for ("anyone"), its button on
	// the login screen, or the people of the connection's verified domains
	// alone ("domains"), whom their work email leads there.
	People          string `db:"people"`
	Enforcement     string `db:"enforcement"`
	AccountCreation string `db:"account_creation"`
	Revision        int    `db:"revision"`
	CreatedAt       int64  `db:"created_at"`
	UpdatedAt       int64  `db:"updated_at"`
	// ServerNetwork is 1 when a server administrator gave the issuer: the
	// server then reaches the provider on its own computer and network too,
	// and one a connection's administrators gave on the internet alone
	// (auth_provider_reach.go).
	ServerNetwork int `db:"server_network"`
}

const storedOIDCProviderColumns = `[[id]], [[connection_id]], [[enabled]], [[name]], [[issuer]], [[client_id]], [[secret_cipher]],
	[[scopes]], [[people]], [[enforcement]], [[account_creation]], [[revision]], [[created_at]], [[updated_at]], [[server_network]]`

// signsIn says whether the login is on with all it needs.
func (provider storedOIDCProvider) signsIn() bool {
	return provider.Enabled == 1 && provider.ClientID != "" && provider.SecretCipher != ""
}

// oidcProviderIDFor is the id a connection's first OIDC login takes.
func oidcProviderIDFor(connectionID string) string { return "oidc-" + connectionID }

func loadOIDCProvider(app core.App, predicate, value string) (storedOIDCProvider, error) {
	provider := storedOIDCProvider{}
	err := app.DB().NewQuery(`SELECT ` + storedOIDCProviderColumns + ` FROM {{leafen_oidc_providers}} WHERE ` + predicate).
		Bind(dbx.Params{"value": value}).One(&provider)
	if errors.Is(err, sql.ErrNoRows) {
		return provider, errAuthProviderNotFound
	}
	return provider, err
}

// oidcProviderByID is the login a sign-in address names, by its own id or its
// connection's.
func oidcProviderByID(app core.App, id string) (storedOIDCProvider, error) {
	provider, err := loadOIDCProvider(app, "[[id]] = {:value}", id)
	if errors.Is(err, errAuthProviderNotFound) {
		return loadOIDCProvider(app, "[[connection_id]] = {:value}", id)
	}
	return provider, err
}

// oidcProviderOfConnection is a connection's OIDC login, errAuthProviderNotFound without one.
func oidcProviderOfConnection(app core.App, connectionID string) (storedOIDCProvider, error) {
	return loadOIDCProvider(app, "[[connection_id]] = {:value}", connectionID)
}

// oidcProvidersSigningIn lists the connections' OIDC logins that are on, by
// the names their buttons give.
func oidcProvidersSigningIn(app core.App) ([]storedOIDCProvider, error) {
	stored, on := []storedOIDCProvider{}, []storedOIDCProvider{}
	err := app.DB().NewQuery(`SELECT ` + storedOIDCProviderColumns + ` FROM {{leafen_oidc_providers}}
		WHERE [[enabled]] = 1 ORDER BY lower([[name]]), [[id]]`).All(&stored)
	for _, provider := range stored {
		if provider.signsIn() {
			on = append(on, provider)
		}
	}
	return on, err
}

// oidcLoginButtons are the logins the login screen shows a button for: those
// that sign in whoever their provider vouches for. One for a connection's
// domains alone is found by a work email instead, as SAML is, so the screen
// doesn't name the companies a server keeps. One that takes single sign-on
// only says so, and no more of its rule: its button then comes first
// (web/src/components/auth/SignInWays.tsx).
func oidcLoginButtons(app core.App) ([]authProviderSummary, error) {
	providers, err := oidcProvidersSigningIn(app)
	buttons := []authProviderSummary{}
	for _, provider := range providers {
		if provider.People == oidcPeopleAnyone {
			buttons = append(buttons, authProviderSummary{
				ID: provider.ID, Name: provider.Name, SSOOnly: provider.Enforcement != samlEnforcementOptional,
			})
		}
	}
	return buttons, err
}

// config is what a sign-in through the login goes by.
func (provider storedOIDCProvider) config(app core.App) (authProviderConfig, error) {
	config := authProviderConfig{
		ID: provider.ID, Name: provider.Name, Issuer: provider.Issuer, ClientID: provider.ClientID,
		Scopes: strings.Fields(provider.Scopes), SettingsRevision: provider.Revision, Connection: &provider,
		OnNetwork: provider.ServerNetwork == 1,
	}
	secret, err := decryptAdministratorSetting(app, provider.SecretCipher)
	config.ClientSecret = secret
	return config, err
}

// ssoConnectionHoldsAnyDomain says whether a domain on the server's list,
// verified or not yet, is the connection's.
func ssoConnectionHoldsAnyDomain(app core.App, connectionID string) (bool, error) {
	var held int
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_server_domains}} WHERE [[connection_id]] = {:connection})`).
		Bind(dbx.Params{"connection": connectionID}).Row(&held)
	return held == 1, err
}
