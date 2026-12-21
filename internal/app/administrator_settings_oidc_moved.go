package app

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The generic OIDC login is an SSO connection's, kept on its own routes
// (organization/enterprise_oidc.go), not a server setting any more. The
// settings go on answering the one they used to hold, with its connection,
// for an app's window of an earlier release, which draws this server's data
// with the screens it carries and saves every setting it read: sent back as
// it was it changes nothing, and a change to it is refused with where it is
// kept now rather than left out without a word.

// movedOIDCSettings is the login the settings used to hold, as they answered
// it, none when the server has none.
func movedOIDCSettings(app core.App) (storedOIDCProvider, error) {
	provider, err := loadOIDCProvider(app, "[[id]] = {:value}", movedOIDCProviderID)
	if errors.Is(err, errAuthProviderNotFound) {
		return storedOIDCProvider{Name: "OIDC", Scopes: "openid email profile"}, nil
	}
	return provider, err
}

func projectMovedOIDCSettings(app core.App, origin string) administratorOIDCSettings {
	// dropped read: shown to an earlier release's screen only; unread, it shows none.
	provider, _ := movedOIDCSettings(app)
	redirect := authProviderRedirectURI(origin, movedOIDCProviderID)
	registered, added := projectAuthProviderReturn(app, movedOIDCProviderID, provider.ClientID, redirect)
	return administratorOIDCSettings{
		Enabled: provider.Enabled == 1, Name: provider.Name, Issuer: provider.Issuer, ClientID: provider.ClientID,
		SecretConfigured: provider.SecretCipher != "", Scopes: strings.Fields(provider.Scopes), RedirectURI: redirect,
		RegisteredRedirectURI: registered, RedirectAdded: added, ConnectionID: provider.ConnectionID,
	}
}

// refuseMovedOIDCSettings answers a settings change that would change the
// moved login; one that sends it back as it is goes on.
func refuseMovedOIDCSettings(event *core.RequestEvent, sent *administratorOIDCSettingsInput) (bool, error) {
	if sent == nil {
		return false, nil
	}
	kept, err := movedOIDCSettings(event.App)
	if err != nil {
		return true, apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the administrator settings.", err)
	}
	// Off where there is none changes nothing, however the rest is written.
	same := kept.ID == "" && !sent.Enabled || sent.Enabled == (kept.Enabled == 1) && strings.TrimSpace(sent.Name) == kept.Name &&
		strings.TrimSpace(sent.Issuer) == kept.Issuer && strings.TrimSpace(sent.ClientID) == kept.ClientID &&
		sent.ClientSecret == nil && !sent.ClearSecret && slices.Equal(sent.Scopes, strings.Fields(kept.Scopes))
	if same {
		return false, nil
	}
	return true, apiError(event, http.StatusConflict, errorCodeAdministratorOIDCMoved,
		"OIDC login is an SSO connection's now, not a server setting: GET /admin/sso lists the connections, and "+
			"PUT /admin/sso/connections/{connectionId}/oidc sets one's OIDC login. Leave providers.oidc out here.")
}
