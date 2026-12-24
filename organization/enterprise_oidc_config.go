package organization

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The settings of an SSO connection's OIDC login (internal/app/sso_oidc_providers.go),
// saved as its SAML ones are: a save changes what its request names, and
// what it leaves out stays as the login has it when the save is written —
// the client's secret, which is never shown again, when left empty too. So a
// screen sends only what was changed in it, and a setting another
// administrator changed meanwhile isn't put back to what that screen read
// (2026-12-22: a save of the scopes alone put the login button's name back).
// A connection signs its people in one way at a time, so turning this one on
// turns its SAML login off, and the other way round; what each was set to is
// kept for going back.
//
// Whom it signs in is bounded by who set it up. The connection's
// administrators hold their connection's domains and no more, so their login
// takes the people of its verified domains alone. One that takes whoever its
// provider vouches for can name any account on the server: only the server's
// administrators make one, and only they change it. So is where the server
// goes for it: an issuer the connection's administrators give is reached on
// the internet alone, and one on the server's own computer or network is the
// server's administrators' to give (internal/app/auth_provider_reach.go).

var errOIDCAnyoneAdministratorsOnly = errors.New(leafen.ErrorCodeOIDCAnyoneAdministratorsOnly)

// oidcSettings is what a save of a connection's OIDC login keeps.
type oidcSettings struct {
	Enabled         bool
	Name            string
	Issuer          string
	ClientID        string
	Secret          string // a new one, "" to keep the one stored
	Scopes          string
	People          string
	Enforcement     string
	AccountCreation string
	// ServerNetwork is whether the provider is reached on the server's own
	// computer and network too (leafen.OIDCServerNetworkToSave).
	ServerNetwork bool
}

// oidcSentFields is which of a save's always-held settings its request
// sent: one left out, or sent null, stays as the login has it, as the rules
// left out do.
type oidcSentFields struct {
	Enabled  *bool   `json:"enabled"`
	Issuer   *string `json:"issuer"`
	ClientID *string `json:"clientId"`
}

// oidcRequest is a save of a connection's OIDC login as its request asked it.
type oidcRequest struct {
	input leafen.OIDCConfigurationInput
	sent  oidcSentFields
}

// oidcIssuerAsked is the issuer a save asked its provider about, and the one
// to keep for it: the provider's own spelling.
type oidcIssuerAsked struct {
	typed string
	saved string
}

// oidcSettingsToSave reads a request's settings over the connection's as
// they are now, or refuses them, naming the field.
func oidcSettingsToSave(app core.App, access ssoConnectionAccess, request oidcRequest) (current leafen.StoredOIDCProvider, next oidcSettings, err error) {
	current, err = leafen.OIDCProviderOfConnection(app, access.ConnectionID)
	first := errors.Is(err, leafen.ErrAuthProviderNotFound)
	if err != nil && !first {
		return current, next, err
	}
	next, err = oidcSettingsOver(app, access, current, first, request)
	return current, next, err
}

// oidcSettingsOver is a request's settings over the login as it is
// (current, none yet when first), or why they are refused, naming the field.
func oidcSettingsOver(app core.App, access ssoConnectionAccess, current leafen.StoredOIDCProvider, first bool, request oidcRequest) (next oidcSettings, err error) {
	input, sent := request.input, request.sent
	kept := func(given, stored, fallback string) string {
		if given = strings.TrimSpace(given); given != "" {
			return given
		}
		if stored != "" {
			return stored
		}
		return fallback
	}
	next = oidcSettings{
		Enabled: current.Enabled == 1, Issuer: current.Issuer, ClientID: current.ClientID, Secret: input.ClientSecret,
		Enforcement:     kept(input.Enforcement, current.Enforcement, leafen.SAMLEnforcementOptional),
		AccountCreation: kept(input.AccountCreation, current.AccountCreation, leafen.SAMLAccountCreationOff),
	}
	if sent.Enabled != nil {
		next.Enabled = *sent.Enabled
	}
	if sent.Issuer != nil {
		next.Issuer = strings.TrimSpace(*sent.Issuer)
	}
	if sent.ClientID != nil {
		next.ClientID = strings.TrimSpace(*sent.ClientID)
	}
	if first {
		// What the connection requires already goes on with this login.
		required, err := connectionSSOEnforcement(app, access.ConnectionID)
		if err != nil {
			return next, err
		}
		next.Enforcement = kept(input.Enforcement, required, leafen.SAMLEnforcementOptional)
	}
	// Turned off, it requires nothing, unless the request says otherwise.
	if !next.Enabled && strings.TrimSpace(input.Enforcement) == "" {
		next.Enforcement = leafen.SAMLEnforcementOptional
	}
	if next.Scopes, err = oidcScopes(input.Scopes, current.Scopes); err != nil {
		return next, err
	}
	if next.Name = kept(input.Name, current.Name, ""); next.Name == "" {
		if err := app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_sso_connections}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": access.ConnectionID}).Row(&next.Name); err != nil {
			return next, err
		}
	}
	if next.People, err = oidcPeople(app, access, strings.TrimSpace(input.People), current); err != nil {
		return next, err
	}
	next.ServerNetwork = leafen.OIDCServerNetworkToSave(current, next.Issuer, access.Administrator)
	return next, checkOIDCSettings(current, next)
}

// oidcPeople is whom the login takes: as asked, else as it was; a first one
// of a connection with domains takes their people, and one the server's
// administrator makes without any takes whoever its provider vouches for.
func oidcPeople(app core.App, access ssoConnectionAccess, asked string, current leafen.StoredOIDCProvider) (string, error) {
	switch {
	case asked != "":
		return asked, nil
	case current.People != "":
		return current.People, nil
	case !access.Administrator:
		return leafen.OIDCPeopleDomains, nil
	}
	held, err := leafen.SSOConnectionHoldsAnyDomain(app, access.ConnectionID)
	if err != nil || held {
		return leafen.OIDCPeopleDomains, err
	}
	return leafen.OIDCPeopleAnyone, nil
}

// oidcScopes is the scopes asked of the provider, as a request lists them;
// none listed keeps the stored ones.
func oidcScopes(given []string, stored string) (string, error) {
	if len(given) == 0 {
		if stored != "" {
			return stored, nil
		}
		return "openid email profile", nil
	}
	refused := ssoRefused(leafen.ErrorCodeOIDCScopesInvalid, "Give the OIDC scopes, with openid among them.")
	seen, scopes, openID := map[string]bool{}, []string{}, false
	for _, scope := range given {
		scope = strings.TrimSpace(scope)
		if scope == "" || len(scope) > leafen.MaxOIDCScopeLength || strings.ContainsAny(scope, " \t\r\n") {
			return "", refused
		}
		if !seen[scope] {
			seen[scope], scopes = true, append(scopes, scope)
		}
		openID = openID || scope == "openid"
	}
	if !openID || len(scopes) > leafen.MaxOIDCScopes {
		return "", refused
	}
	return strings.Join(scopes, " "), nil
}

// checkOIDCSettings names the first field the settings miss.
func checkOIDCSettings(current leafen.StoredOIDCProvider, next oidcSettings) error {
	switch {
	case !leafen.ValidOIDCIssuer(next.Issuer) || len(next.Issuer) > leafen.MaxOIDCSettingsTextLength:
		return ssoRefused(leafen.ErrorCodeOIDCIssuerInvalid, "Give the OIDC provider's https issuer address.")
	case !next.ServerNetwork && leafen.OIDCAddressInside(next.Issuer):
		return ssoRefused(leafen.ErrorCodeOIDCIssuerAdministratorsOnly,
			"An OIDC provider on the server's own computer or network is the server administrators' to set up: give its issuer on the internet.")
	case next.ClientID == "" || len(next.ClientID) > leafen.MaxOIDCSettingsTextLength:
		return ssoRefused(leafen.ErrorCodeOIDCClientIDRequired, "Give the OIDC client ID.")
	case next.Enabled && next.Secret == "" && current.SecretCipher == "", len(next.Secret) > leafen.MaxOIDCSecretLength:
		return ssoRefused(leafen.ErrorCodeOIDCSecretRequired, "Give the OIDC client secret.")
	case next.Name != current.Name && utf8.RuneCountInString(next.Name) > 100:
		return ssoRefused(leafen.ErrorCodeOIDCConfigurationInvalid, "name, the login button's words, is at most 100 characters.")
	case next.People != leafen.OIDCPeopleAnyone && next.People != leafen.OIDCPeopleDomains:
		return ssoRefused(leafen.ErrorCodeOIDCConfigurationInvalid, "people is anyone (whoever the provider vouches for) or domains (the people of the connection's verified domains).")
	case next.AccountCreation != leafen.SAMLAccountCreationAutomatic && next.AccountCreation != leafen.SAMLAccountCreationOff:
		return ssoRefused(leafen.ErrorCodeOIDCConfigurationInvalid, "accountCreation is automatic or off.")
	case !validSAMLEnforcement(next.Enforcement):
		return ssoRefused(leafen.ErrorCodeOIDCConfigurationInvalid,
			"enforcement is optional, required_for_verified_domains or required_for_all_members.")
	case !next.Enabled && next.Enforcement != leafen.SAMLEnforcementOptional:
		return ssoRefused(leafen.ErrorCodeSAMLEnforcementNeedsSSO, "Turn single sign-on on before requiring it.")
	}
	return nil
}

// oidcChanges names what a save changes, as samlAuditChanges does.
func oidcChanges(app core.App, current leafen.StoredOIDCProvider, next oidcSettings) ([]map[string]any, error) {
	before := map[string]any{
		"enabled": current.Enabled == 1, "name": current.Name, "issuer": current.Issuer, "clientId": current.ClientID,
		"scopes": current.Scopes, "people": current.People, "enforcement": current.Enforcement, "accountCreation": current.AccountCreation,
	}
	after := map[string]any{
		"enabled": next.Enabled, "name": next.Name, "issuer": next.Issuer, "clientId": next.ClientID,
		"scopes": next.Scopes, "people": next.People, "enforcement": next.Enforcement, "accountCreation": next.AccountCreation,
	}
	changes := leafen.OrganizationSettingsChanges(before, after)
	if next.Secret == "" {
		return changes, nil
	}
	if current.SecretCipher != "" {
		kept, err := leafen.DecryptAdministratorSetting(app, current.SecretCipher)
		if err != nil {
			return nil, err
		}
		if kept == next.Secret {
			return changes, nil
		}
	}
	return append(changes, map[string]any{"setting": "clientSecret"}), nil
}

// saveOIDCConfiguration keeps the connection's OIDC login; settings it has
// already change nothing, with no new revision and no audit line. The
// request is read over the login as it is in the save's own transaction:
// what it left out is what the login holds then, a change another
// administrator made while the provider was asked included, and the issuer
// asked about is kept as its provider spells it.
func saveOIDCConfiguration(app core.App, access ssoConnectionAccess, request oidcRequest, asked oidcIssuerAsked) (leafen.StoredOIDCProvider, error) {
	saved := leafen.StoredOIDCProvider{}
	err := app.RunInTransaction(func(txApp core.App) error {
		current, err := leafen.OIDCProviderOfConnection(txApp, access.ConnectionID)
		first := errors.Is(err, leafen.ErrAuthProviderNotFound)
		if err != nil && !first {
			return err
		}
		next, err := oidcSettingsOver(txApp, access, current, first, request)
		if err != nil {
			return err
		}
		if next.Issuer == asked.typed {
			next.Issuer = asked.saved
		}
		changes, err := oidcChanges(txApp, current, next)
		if err != nil {
			return err
		}
		if saved = current; current.ID != "" && len(changes) == 0 {
			return nil
		}
		if !access.Administrator && (next.People == leafen.OIDCPeopleAnyone || current.People == leafen.OIDCPeopleAnyone) {
			return errOIDCAnyoneAdministratorsOnly
		}
		// Read again with the login as it is now, for the save's own reach.
		serverNetwork := leafen.OIDCServerNetworkToSave(current, next.Issuer, access.Administrator)
		required, err := connectionSSOEnforcement(txApp, access.ConnectionID)
		if err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		if current.ID == "" {
			current = leafen.StoredOIDCProvider{ID: leafen.OIDCProviderIDFor(access.ConnectionID), ConnectionID: access.ConnectionID, CreatedAt: now}
		}
		cipher := current.SecretCipher
		if next.Secret != "" {
			if cipher, err = leafen.EncryptAdministratorSetting(txApp, leafen.CipherOIDCProvider, next.Secret); err != nil {
				return err
			}
		}
		saved = leafen.StoredOIDCProvider{
			ID: current.ID, ConnectionID: access.ConnectionID, Enabled: leafen.BoolInt(next.Enabled), Name: next.Name,
			Issuer: next.Issuer, ClientID: next.ClientID, SecretCipher: cipher, Scopes: next.Scopes, People: next.People,
			Enforcement: next.Enforcement, AccountCreation: next.AccountCreation, Revision: current.Revision + 1,
			CreatedAt: current.CreatedAt, UpdatedAt: now, ServerNetwork: leafen.BoolInt(serverNetwork),
		}
		if _, err := txApp.DB().NewQuery(`
			INSERT INTO {{leafen_oidc_providers}} ([[id]], [[connection_id]], [[enabled]], [[name]], [[issuer]], [[client_id]],
				[[secret_cipher]], [[scopes]], [[people]], [[enforcement]], [[account_creation]], [[revision]], [[created_at]], [[updated_at]],
				[[server_network]])
			VALUES ({:id}, {:connection}, {:enabled}, {:name}, {:issuer}, {:client}, {:cipher}, {:scopes}, {:people}, {:enforcement},
				{:creation}, {:revision}, {:created}, {:updated}, {:network})
			ON CONFLICT ([[connection_id]]) DO UPDATE SET
				[[enabled]] = excluded.[[enabled]], [[name]] = excluded.[[name]], [[issuer]] = excluded.[[issuer]],
				[[client_id]] = excluded.[[client_id]], [[secret_cipher]] = excluded.[[secret_cipher]], [[scopes]] = excluded.[[scopes]],
				[[people]] = excluded.[[people]], [[enforcement]] = excluded.[[enforcement]],
				[[account_creation]] = excluded.[[account_creation]], [[revision]] = excluded.[[revision]], [[updated_at]] = excluded.[[updated_at]],
				[[server_network]] = excluded.[[server_network]]
		`).Bind(dbx.Params{
			"id": saved.ID, "connection": saved.ConnectionID, "enabled": saved.Enabled, "name": saved.Name, "issuer": saved.Issuer,
			"client": saved.ClientID, "cipher": saved.SecretCipher, "scopes": saved.Scopes, "people": saved.People,
			"enforcement": saved.Enforcement, "creation": saved.AccountCreation, "revision": saved.Revision,
			"created": saved.CreatedAt, "updated": saved.UpdatedAt, "network": saved.ServerNetwork,
		}).Execute(); err != nil {
			return err
		}
		if next.Enabled {
			if err := turnOffConnectionLogin(txApp, access, "leafen_saml_providers", "organization.saml.updated", "saml_provider"); err != nil {
				return err
			}
		}
		if err := recordConnectionAudit(txApp, access.ConnectionID, access.PrincipalID, "organization.oidc.updated",
			"oidc_provider", saved.ID+":"+strconv.Itoa(saved.Revision), map[string]any{"changes": changes, "name": next.Issuer}); err != nil {
			return err
		}
		return endAccessForNewEnforcement(txApp, access.ConnectionID, required)
	})
	return saved, err
}

func publicOIDCProviderResponse(provider leafen.StoredOIDCProvider) leafen.OIDCProviderResponse {
	return leafen.OIDCProviderResponse{
		ID: provider.ID, ConnectionID: provider.ConnectionID, Enabled: provider.Enabled == 1, Name: provider.Name,
		Issuer: provider.Issuer, ClientID: provider.ClientID, SecretConfigured: provider.SecretCipher != "",
		Scopes: strings.Fields(provider.Scopes), People: provider.People, Enforcement: provider.Enforcement,
		AccountCreation: provider.AccountCreation, Revision: provider.Revision,
	}
}
