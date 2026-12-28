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

// The tokens of page plugins' outside sign-ins (app_platform_oauth.go): kept
// as one is connected, and renewed as a call outside needs one that ran out.
// Its person may disconnect it, or connect another account, while the
// provider is still answering a renewal, so what a renewal brings is kept
// only in place of what it was asked with, as the app platform's are
// (internal/platform/oauth_tokens.go).

// appOAuthRenewals has each sign-in renewed by one call at a time: a provider
// that turns its refresh tokens over refuses the second.
var appOAuthRenewals outbound.InTurn

// appOAuthKept is a sign-in's tokens as they are kept, sealed.
type appOAuthKept struct {
	Access    string `db:"access"`
	Refresh   string `db:"refresh"`
	ExpiresAt int64  `db:"expires_at"`
}

// sealAppOAuthTokens seals what a provider gave; no refresh token stays none.
func sealAppOAuthTokens(app core.App, answer outbound.Tokens, now time.Time) (sealed appOAuthKept, err error) {
	if sealed.Access, err = encryptAdministratorSetting(app, cipherAppOAuthToken, answer.AccessToken); err != nil {
		return sealed, err
	}
	if answer.RefreshToken != "" {
		if sealed.Refresh, err = encryptAdministratorSetting(app, cipherAppOAuthToken, answer.RefreshToken); err != nil {
			return sealed, err
		}
	}
	if expires := answer.Expires(now); !expires.IsZero() {
		sealed.ExpiresAt = expires.UnixMilli()
	}
	return sealed, nil
}

// saveAppOAuthTokens keeps the tokens of a sign-in just connected with the
// app's client in place of any before. A provider may give no refresh token to
// one that has it already: the old one is kept then, where it is of the same
// client and, as far as is known, the same account, as the app platform's
// (internal/platform keepTokens). Another account's would bring back the one
// before as it is renewed.
func saveAppOAuthTokens(app core.App, installID string, provider appManifestOAuth, holder string, answer outbound.Tokens) error {
	now := time.Now()
	sealed, err := sealAppOAuthTokens(app, answer, now)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`INSERT INTO {{leafen_app_oauth_tokens}}
		([[install_id]], [[provider]], [[person_id]], [[access]], [[refresh]], [[expires_at]], [[scope]], [[connected_at]], [[updated_at]], [[client]], [[account]])
		VALUES ({:install}, {:provider}, {:person}, {:access}, {:refresh}, {:expires}, {:scope}, {:now}, {:now}, {:client}, {:account})
		ON CONFLICT ([[install_id]], [[provider]], [[person_id]]) DO UPDATE SET [[access]] = excluded.[[access]],
			[[refresh]] = CASE WHEN excluded.[[refresh]] <> '' THEN excluded.[[refresh]]
				WHEN [[account]] = excluded.[[account]] AND [[client]] IN ('', excluded.[[client]]) THEN [[refresh]] ELSE '' END,
			[[expires_at]] = excluded.[[expires_at]], [[scope]] = excluded.[[scope]], [[updated_at]] = excluded.[[updated_at]],
			[[connected_at]] = excluded.[[connected_at]], [[client]] = excluded.[[client]], [[account]] = excluded.[[account]]`).Bind(dbx.Params{
		"install": installID, "provider": provider.Key, "person": holder, "access": sealed.Access, "refresh": sealed.Refresh,
		"expires": sealed.ExpiresAt, "scope": answer.Scope, "now": now.UnixMilli(),
		"client": appOAuthClientID(app, installID, provider.Key), "account": answer.Whose().Subject,
	}).Execute()
	return err
}

// keepRenewedAppOAuthTokens keeps what a renewal brought in place of the
// tokens it was asked with, and says whether they still stood; one without a
// new refresh token keeps the old.
func keepRenewedAppOAuthTokens(app core.App, installID, provider, holder string, was appOAuthKept, answer outbound.Tokens) (bool, error) {
	now := time.Now()
	sealed, err := sealAppOAuthTokens(app, answer, now)
	if err != nil {
		return false, err
	}
	kept, err := app.DB().NewQuery(`UPDATE {{leafen_app_oauth_tokens}} SET [[access]] = {:access},
		[[refresh]] = CASE WHEN {:refresh} <> '' THEN {:refresh} ELSE [[refresh]] END, [[expires_at]] = {:expires},
		[[scope]] = CASE WHEN {:scope} <> '' THEN {:scope} ELSE [[scope]] END, [[updated_at]] = {:now}
		WHERE [[install_id]] = {:install} AND [[provider]] = {:provider} AND [[person_id]] = {:person}
			AND [[access]] = {:wasAccess} AND [[refresh]] = {:wasRefresh}`).Bind(dbx.Params{
		"install": installID, "provider": provider, "person": holder, "access": sealed.Access, "refresh": sealed.Refresh,
		"expires": sealed.ExpiresAt, "scope": answer.Scope, "now": now.UnixMilli(), "wasAccess": was.Access, "wasRefresh": was.Refresh,
	}).Execute()
	if err != nil {
		return false, err
	}
	rows, err := kept.RowsAffected()
	return rows > 0, err
}

// appOAuthAccessToken is the person's (or the app's) token for a sign-in,
// renewed first when it has run out or nearly.
func appOAuthAccessToken(ctx context.Context, app core.App, install storedAppInstall, manifest appManifest, key, personID string) (string, error) {
	provider, ok := appOAuthProvider(manifest, key)
	if !ok {
		return "", fmt.Errorf("%w: the app has no login %s", errAppRelayDenied, key)
	}
	holder := appOAuthHolder(provider, personID)
	access, _, err := standingAppOAuthToken(app, install.ID, key, holder)
	if access != "" || err != nil {
		return access, err
	}
	done, err := appOAuthRenewals.Take(ctx, app.DataDir()+"\x00"+install.ID+"\x00"+key+"\x00"+holder)
	if err != nil {
		return "", err
	}
	defer done()
	return renewedAppOAuthToken(ctx, app, install, manifest, provider, holder)
}

// standingAppOAuthToken is a sign-in's token that still works, or "" and what
// there is to renew it by.
func standingAppOAuthToken(app core.App, installID, key, holder string) (string, appOAuthKept, error) {
	kept := appOAuthKept{}
	err := app.DB().NewQuery(`SELECT [[access]], [[refresh]], [[expires_at]] FROM {{leafen_app_oauth_tokens}}
		WHERE [[install_id]] = {:install} AND [[provider]] = {:provider} AND [[person_id]] = {:person}`).Bind(dbx.Params{
		"install": installID, "provider": key, "person": holder,
	}).One(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		return "", kept, fmt.Errorf("%w: log in to %s first", errAppRelayDenied, key)
	}
	if err != nil {
		return "", kept, err
	}
	if kept.ExpiresAt == 0 || kept.ExpiresAt > time.Now().Add(time.Minute).UnixMilli() {
		access, err := decryptAdministratorSetting(app, kept.Access)
		if err != nil {
			return "", kept, fmt.Errorf("%w: the %s login can't be read here; log in again", errAppRelayDenied, key)
		}
		return access, kept, nil
	}
	if kept.Refresh == "" {
		return "", kept, fmt.Errorf("%w: the %s login ran out; log in again", errAppRelayDenied, key)
	}
	return "", kept, nil
}

// renewedAppOAuthToken renews a sign-in that ran out, in its turn: another
// call may have renewed it while this one waited, and its person let go of
// it, or connected another account, while the provider answered.
func renewedAppOAuthToken(ctx context.Context, app core.App, install storedAppInstall, manifest appManifest, provider appManifestOAuth, holder string) (string, error) {
	access, was, err := standingAppOAuthToken(app, install.ID, provider.Key, holder)
	if access != "" || err != nil {
		return access, err
	}
	refresh, err := decryptAdministratorSetting(app, was.Refresh)
	if err != nil {
		return "", fmt.Errorf("%w: the %s login can't be read here; log in again", errAppRelayDenied, provider.Key)
	}
	answer, err := appOAuthTokenRequest(ctx, app, install, manifest, provider, url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {refresh},
	})
	if err != nil {
		return "", err
	}
	kept, err := keepRenewedAppOAuthTokens(app, install.ID, provider.Key, holder, was, answer)
	if err != nil {
		return "", err
	}
	if kept {
		return answer.AccessToken, nil
	}
	// The sign-in is as its person left it meanwhile: gone, or another account's.
	if access, _, err = standingAppOAuthToken(app, install.ID, provider.Key, holder); access == "" && err == nil {
		err = fmt.Errorf("%w: the %s login ran out; log in again", errAppRelayDenied, provider.Key)
	}
	return access, err
}
