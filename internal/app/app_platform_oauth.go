package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/outbound"
)

// Outside sign-in for apps (docs/app-platform.md 8): a person connects an
// app to an outside account through the provider's own page. The server
// makes a one-time state and PKCE pair bound to the person, the install and
// the provider; the provider sends the person back to the server, which
// trades the code at the token address — under the app's relay entries and
// their connection rules — and keeps the tokens sealed with the settings
// key, each person's own or one for the app. The app never sees a token:
// the relay fills {{oauth:KEY}} into headers bound for the addresses that
// name the sign-in, renewing an expired token first.

const (
	appOAuthStatesTable  = "leafen_app_oauth_states"
	appOAuthTokensTable  = "leafen_app_oauth_tokens"
	appOAuthCallbackPath = "/apps/oauth/callback"
	appOAuthOwnerApp     = "app"
	appOAuthOwnerPerson  = "person"
)

var (
	errAppOAuthNotReady = errors.New(errorCodeAppOAuthNotReady)
	errAppOAuthFailed   = errors.New(errorCodeAppOAuthFailed)

	// A code or a renewal the token address refused, or that failed on its
	// way, is the sign-in's failure and the relay's, as the relay sent it.
	appOAuthTokenErrors = outbound.Errors{Denied: fmt.Errorf("%w: %w", errAppOAuthFailed, errAppRelayDenied),
		Failed: fmt.Errorf("%w: %w", errAppOAuthFailed, errAppRelayFailed)}
)

func appOAuthProvider(manifest appManifest, key string) (appManifestOAuth, bool) {
	for _, provider := range manifest.Network.OAuth {
		if provider.Key == key {
			return provider, true
		}
	}
	return appManifestOAuth{}, false
}

// appOAuthProviderUnknown refuses a sign-in the app doesn't declare by its
// name, not as a missing app: the app is there.
func appOAuthProviderUnknown(key string) error {
	return refuse(errAppInputInvalid, "the app has no login provider named %q", key)
}

// appOAuthHolder is whose token a sign-in keeps: the person's, or the app's.
func appOAuthHolder(provider appManifestOAuth, personID string) string {
	if provider.Owner == appOAuthOwnerApp {
		return ""
	}
	return personID
}

// startAppOAuth makes a one-time state for the person and returns the
// provider's sign-in address, which sends them back to origin.
func startAppOAuth(app core.App, install storedAppInstall, manifest appManifest, key, personID, origin string) (string, error) {
	provider, ok := appOAuthProvider(manifest, key)
	if !ok {
		// The app is found; what isn't is a sign-in it doesn't declare,
		// refused by its name as the administrator's routes refuse it.
		return "", appOAuthProviderUnknown(key)
	}
	secrets, err := appSecretValues(app, install.ID)
	if err != nil {
		return "", err
	}
	idName, _ := outbound.ClientNames(key)
	clientID := secrets[idName]
	if clientID == "" {
		return "", errAppOAuthNotReady
	}
	if _, err := url.Parse(provider.AuthorizeURL); err != nil {
		return "", errAppOAuthNotReady
	}
	state, verifier := outbound.NewState()
	sealed, err := encryptAdministratorSetting(app, cipherAppOAuthState, verifier)
	if err != nil {
		return "", err
	}
	// After an address change the provider may hold only the old return
	// address, which forwards here (app_platform_address_change.go).
	redirect := authProviderReturnFor(app, authProviderConfig{ID: appOAuthReturnKey(install.ID, key), ClientID: clientID},
		origin+apiRoot+appOAuthCallbackPath)
	now := time.Now()
	if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_app_oauth_states}} WHERE [[expires_at]] < {:now}`).
		Bind(dbx.Params{"now": now.UnixMilli()}).Execute(); err != nil {
		return "", err
	}
	if _, err := app.DB().Insert(appOAuthStatesTable, dbx.Params{
		"state_hash": outbound.StateHash(state), "install_id": install.ID, "provider": key, "person_id": personID,
		"verifier": sealed, "redirect_uri": redirect, "expires_at": now.Add(appOAuthStateSeconds * time.Second).UnixMilli(),
	}).Execute(); err != nil {
		return "", err
	}
	return outbound.AuthorizeAddress(provider, clientID, redirect, state, verifier)
}

// completeAppOAuth takes the provider's answer: the state, once, then the
// code traded for tokens kept for the state's person.
func completeAppOAuth(ctx context.Context, app core.App, state, code string) (storedAppInstall, string, error) {
	row := struct {
		InstallID   string `db:"install_id"`
		Provider    string `db:"provider"`
		PersonID    string `db:"person_id"`
		Verifier    string `db:"verifier"`
		RedirectURI string `db:"redirect_uri"`
		ExpiresAt   int64  `db:"expires_at"`
	}{}
	hash := outbound.StateHash(state)
	err := app.DB().NewQuery(`SELECT [[install_id]], [[provider]], [[person_id]], [[verifier]], [[redirect_uri]], [[expires_at]]
		FROM {{leafen_app_oauth_states}} WHERE [[state_hash]] = {:hash}`).Bind(dbx.Params{"hash": hash}).One(&row)
	if err != nil {
		return storedAppInstall{}, "", refusedUnlessStorage(fmt.Errorf("%w: the login expired or was used; start again", errAppOAuthFailed), err)
	}
	if _, err := app.DB().Delete(appOAuthStatesTable, dbx.HashExp{"state_hash": hash}).Execute(); err != nil {
		return storedAppInstall{}, "", err
	}
	if row.ExpiresAt < time.Now().UnixMilli() || code == "" {
		return storedAppInstall{}, row.Provider, fmt.Errorf("%w: the login expired or was refused; start again", errAppOAuthFailed)
	}
	install, err := loadAppInstall(app, row.InstallID)
	if err != nil || install.Status != "active" || install.RemovedAt != 0 {
		return storedAppInstall{}, row.Provider, refusedUnlessStorage(errAppInstallNotFound, err)
	}
	_, manifest, err := loadAppPackage(app, install.PackageHash)
	if err != nil {
		return install, row.Provider, err
	}
	provider, ok := appOAuthProvider(manifest, row.Provider)
	if !ok {
		return install, row.Provider, errAppInstallNotFound
	}
	verifier, err := decryptAdministratorSetting(app, row.Verifier)
	if err != nil {
		return install, row.Provider, err
	}
	answer, err := appOAuthTokenRequest(ctx, app, install, manifest, provider, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {row.RedirectURI}, "code_verifier": {verifier},
	})
	if err != nil {
		return install, row.Provider, err
	}
	holder := appOAuthHolder(provider, row.PersonID)
	was := pluginHas(app, appOAuthTokensTable, dbx.HashExp{"install_id": install.ID, "provider": provider.Key, "person_id": holder})
	if err := saveAppOAuthTokens(app, install.ID, provider, holder, answer); err != nil {
		return install, row.Provider, err
	}
	notePluginLogin(app, install, provider, was, true, row.PersonID)
	keepAuthProviderReturn(app, authProviderConfig{ID: appOAuthReturnKey(install.ID, row.Provider),
		ClientID: appOAuthClientID(app, install.ID, row.Provider)}, row.RedirectURI)
	return install, row.Provider, nil
}

// appOAuthTokenRequest asks the provider's token address with the app's
// client, by the boundary apps on the app platform keep too: under the
// app's relay entries and their connection rules. A sign-in the
// administrator hasn't set up — no entry over its token address, no client
// ID — isn't asked.
func appOAuthTokenRequest(ctx context.Context, app core.App, install storedAppInstall, manifest appManifest,
	provider appManifestOAuth, form url.Values) (outbound.Tokens, error) {
	target, err := url.Parse(provider.TokenURL)
	if err != nil {
		return outbound.Tokens{}, errAppOAuthNotReady
	}
	entries := appRelayEntries(manifest)
	if _, ok := outbound.EntryFor(entries, target); !ok {
		return outbound.Tokens{}, errAppOAuthNotReady
	}
	secrets, err := appSecretValues(app, install.ID)
	if err != nil {
		return outbound.Tokens{}, err
	}
	idName, secretName := outbound.ClientNames(provider.Key)
	if secrets[idName] == "" {
		return outbound.Tokens{}, errAppOAuthNotReady
	}
	return outbound.TokenRequest(ctx, entries, provider, secrets[idName], secrets[secretName], form, appOAuthTokenErrors)
}

func listAppOAuthAccounts(app core.App, install storedAppInstall, manifest appManifest, personID string) ([]appOAuthAccountWire, error) {
	accounts := []appOAuthAccountWire{}
	for _, provider := range manifest.Network.OAuth {
		owner := appOAuthOwnerPerson
		if provider.Owner == appOAuthOwnerApp {
			owner = appOAuthOwnerApp
		}
		account := appOAuthAccountWire{Key: provider.Key, Owner: owner}
		var access string
		err := app.DB().NewQuery(`SELECT [[connected_at]], [[access]] FROM {{leafen_app_oauth_tokens}}
			WHERE [[install_id]] = {:install} AND [[provider]] = {:provider} AND [[person_id]] = {:person}`).Bind(dbx.Params{
			"install": install.ID, "provider": provider.Key, "person": appOAuthHolder(provider, personID),
		}).Row(&account.ConnectedAt, &access)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		// A sign-in sealed under another key can't be used: connect again.
		if _, openErr := decryptAdministratorSetting(app, access); err == nil && openErr != nil {
			account.ConnectedAt = 0
		}
		account.Connected = account.ConnectedAt > 0
		accounts = append(accounts, account)
	}
	return accounts, nil
}

func disconnectAppOAuth(app core.App, install storedAppInstall, manifest appManifest, key, personID string) error {
	provider, ok := appOAuthProvider(manifest, key)
	if !ok {
		return appOAuthProviderUnknown(key)
	}
	held := dbx.HashExp{"install_id": install.ID, "provider": key, "person_id": appOAuthHolder(provider, personID)}
	was := pluginHas(app, appOAuthTokensTable, held)
	if _, err := app.DB().Delete(appOAuthTokensTable, held).Execute(); err != nil {
		return err
	}
	notePluginLogin(app, install, provider, was, false, personID)
	return nil
}
