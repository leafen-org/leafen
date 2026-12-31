package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/nothingdone"
	"leafen.org/leafen/internal/outbound"
)

// The tokens of an app's outside logins (oauth.go): kept as a login is
// connected, and renewed as a call outside needs one that ran out. Its person
// may disconnect the login, or connect another account, while the service is
// still answering a renewal, so what a renewal brings is kept only in place of
// what it was asked with: a login let go of stays so, and another account's is
// never written over by the one before.

// unconnected is a login that isn't there to use, which its person connects, or
// for one of the app's the administrator: not given yet, as an address isn't.
func unconnected(says string, provider outbound.Provider) error {
	return outbound.Named(reasonNotSet, fmt.Errorf("%w: "+says, errRelayDenied, provider.Named()))
}

// tokenRequest asks the provider's token address by a registration: the one a
// login began by, or its tokens came from, and no other's secret with it.
func (service *Service) tokenRequest(ctx context.Context, app *installed, provider outbound.Provider, client outbound.Client, form url.Values) (outbound.Tokens, error) {
	if service.outsideClosed(ctx) {
		return outbound.Tokens{}, errOutsideClosed
	}
	if client.TokenURL != provider.TokenURL {
		return outbound.Tokens{}, unconnected("the app's %s login is at another address now; connect it again", provider)
	}
	secret, entries := client.Secret, app.manifest.relayEntries()
	switch {
	case !client.Carried:
		secrets, err := service.secretValues(ctx, app.manifest.ID)
		if err != nil {
			return outbound.Tokens{}, err
		}
		idName, secretName := outbound.ClientNames(provider.Key)
		if secrets[idName] != client.ID {
			return outbound.Tokens{}, unconnected("the administrator changed the %s login's client; connect it again", provider)
		}
		secret = secrets[secretName]
	case provider.Client != nil && provider.Client.ID == client.ID:
		// As the app carries it now: its maker may have had to change it.
		secret = provider.Client.PublicSecret
	}
	if provider.Client != nil {
		// Such a login's token address needn't be among what the app reaches: Leafen alone asks it.
		entries = append(entries, outbound.Entry{URL: provider.TokenURL})
	}
	// A code is taken once.
	nothingdone.Did(ctx)
	return outbound.TokenRequest(ctx, entries, provider, client.ID, secret, form, relayErrors)
}

// loginAccount is whose a login is at its service (outbound.Tokens.Whose).
type loginAccount = outbound.Account

// connection is a login as its service answered it: the registration it went
// by, whose it is, and its tokens.
type connection struct {
	Client  outbound.Client
	Account loginAccount
	Tokens  outbound.Tokens
}

// sealedTokens are a login's tokens as they are kept.
type sealedTokens struct{ access, refresh, expires, client string }

// sealTokens seals what a service gave; no refresh token stays none.
func (service *Service) sealTokens(tokens outbound.Tokens, now time.Time) (sealed sealedTokens, err error) {
	if service.checks.Seal == nil {
		return sealed, errors.New("this server can't keep logins for apps")
	}
	if sealed.access, err = service.checks.Seal(tokens.AccessToken); err != nil {
		return sealed, err
	}
	if tokens.RefreshToken != "" {
		if sealed.refresh, err = service.checks.Seal(tokens.RefreshToken); err != nil {
			return sealed, err
		}
	}
	if at := tokens.Expires(now); !at.IsZero() {
		sealed.expires = at.Format(time.RFC3339)
	}
	return sealed, nil
}

// keepTokens keeps the tokens of a login just connected, encrypted, in place
// of any before. A service may give no refresh token to one that has it
// already: the old one is kept then, where it is of the same registration and,
// as far as is known, the same account.
func (service *Service) keepTokens(ctx context.Context, app *installed, provider outbound.Provider, holder string, came connection) error {
	now := time.Now().UTC()
	sealed, err := service.sealTokens(came.Tokens, now)
	if err != nil {
		return err
	}
	// Kept before whose a login is was kept, a row says none, as one whose service doesn't say does.
	_, err = service.db.ExecContext(ctx, `INSERT INTO oauth_tokens (app_id, provider, holder, access, refresh, expires_at, scope, connected_at, updated_at, client, account)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?8, ?9, ?10)
		ON CONFLICT (app_id, provider, holder) DO UPDATE SET access = excluded.access,
			refresh = CASE WHEN excluded.refresh <> '' THEN excluded.refresh
				WHEN ifnull(nullif(account, ''), '{}') = excluded.account AND (client = excluded.client OR client = '' AND ?11) THEN refresh ELSE '' END,
			expires_at = excluded.expires_at, scope = excluded.scope, updated_at = excluded.updated_at, connected_at = excluded.connected_at,
			client = excluded.client, account = excluded.account`,
		app.manifest.ID, provider.Named(), holder, sealed.access, sealed.refresh, sealed.expires, came.Tokens.Scope, now.Format(time.RFC3339),
		jsonOf(came.Client), jsonOf(came.Account), !came.Client.Carried)
	return err
}

// keepRenewed keeps what a renewal brought in place of the tokens it was asked
// with, and says whether they still stood; one without a new refresh token
// keeps the old. What a service answered is kept though the call it was
// renewed for has ended: the token before may be of no more use there.
func (service *Service) keepRenewed(ctx context.Context, app *installed, provider outbound.Provider, holder string, was sealedTokens, tokens outbound.Tokens) (bool, error) {
	now := time.Now().UTC()
	sealed, err := service.sealTokens(tokens, now)
	if err != nil {
		return false, err
	}
	kept, err := service.db.ExecContext(context.WithoutCancel(ctx), `UPDATE oauth_tokens SET access = ?, refresh = CASE WHEN ? <> '' THEN ? ELSE refresh END,
		expires_at = ?, scope = CASE WHEN ? <> '' THEN ? ELSE scope END, updated_at = ?
		WHERE app_id = ? AND provider = ? AND holder = ? AND access = ? AND refresh = ?`,
		sealed.access, sealed.refresh, sealed.refresh, sealed.expires, tokens.Scope, tokens.Scope, now.Format(time.RFC3339),
		app.manifest.ID, provider.Named(), holder, was.access, was.refresh)
	if err != nil {
		return false, err
	}
	rows, err := kept.RowsAffected()
	return rows > 0, err
}

// cameFrom is the registration a login's tokens came from: of one connected
// before it was kept, the administrator's as it is.
func (service *Service) cameFrom(ctx context.Context, app *installed, provider outbound.Provider, kept string) (outbound.Client, error) {
	client := outbound.Client{}
	if kept != "" {
		return client, json.Unmarshal([]byte(kept), &client)
	}
	client, err := service.registration(ctx, app, provider)
	if err == nil && client.Carried {
		err = unconnected("the administrator changed the %s login's client; connect it again", provider)
	}
	return client, err
}

// signIn is a run's token for one of the app's logins — the person's own, or
// the app's — renewed first when it ran out or nearly.
func (service *Service) signIn(app *installed, person account.Identity) func(context.Context, string) (string, error) {
	return func(ctx context.Context, key string) (string, error) {
		provider, declared := app.manifest.providerNamed(key)
		if no := app.keptShut("network.oauth"); no != nil {
			return "", no
		}
		if !declared {
			return "", fmt.Errorf("%w: the app has no login %s", errRelayDenied, key)
		}
		who := holder(provider, person.UserID)
		if who == "" && !provider.ForApp() {
			return "", fmt.Errorf("%w: only a run for a person carries their %s login", errRelayDenied, key)
		}
		access, _, err := service.standingToken(ctx, app, provider, who)
		if access != "" || err != nil {
			return access, err
		}
		// One renewal at a time: a service that turns its refresh tokens over refuses the second.
		done, err := service.renewing.Take(ctx, app.manifest.ID+"\x00"+provider.Named()+"\x00"+who)
		if err != nil {
			return "", err
		}
		defer done()
		return service.renewedToken(ctx, app, provider, who)
	}
}

// standingToken is a login's token that still works, or "" and what there is
// to renew it by.
func (service *Service) standingToken(ctx context.Context, app *installed, provider outbound.Provider, who string) (string, sealedTokens, error) {
	kept := sealedTokens{}
	err := service.db.QueryRowContext(ctx, `SELECT access, refresh, expires_at, client FROM oauth_tokens WHERE app_id = ? AND provider = ? AND holder = ?`,
		app.manifest.ID, provider.Named(), who).Scan(&kept.access, &kept.refresh, &kept.expires, &kept.client)
	if errors.Is(err, sql.ErrNoRows) {
		return "", kept, unconnected("connect the %s login first", provider)
	}
	if err != nil {
		return "", kept, err
	}
	at, _ := time.Parse(time.RFC3339, kept.expires)
	if kept.expires == "" || at.After(time.Now().Add(time.Minute)) {
		plain, err := service.checks.Unseal(kept.access)
		if err != nil {
			return "", kept, unconnected("the %s login can't be read here; connect it again", provider)
		}
		return plain, kept, nil
	}
	if kept.refresh == "" {
		return "", kept, unconnected("the %s login ran out; connect it again", provider)
	}
	return "", kept, nil
}

// renewedToken renews a login that ran out, in its turn: another call may have
// renewed it while this one waited, and its person let go of it, or connected
// another account, while the service answered.
func (service *Service) renewedToken(ctx context.Context, app *installed, provider outbound.Provider, who string) (string, error) {
	access, was, err := service.standingToken(ctx, app, provider, who)
	if access != "" || err != nil {
		return access, err
	}
	renewal, err := service.checks.Unseal(was.refresh)
	if err != nil {
		return "", unconnected("the %s login can't be read here; connect it again", provider)
	}
	client, err := service.cameFrom(ctx, app, provider, was.client)
	if err != nil {
		return "", err
	}
	tokens, err := service.tokenRequest(ctx, app, provider, client, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {renewal}})
	if err != nil {
		return "", err
	}
	kept, err := service.keepRenewed(ctx, app, provider, who, was, tokens)
	if err != nil {
		return "", err
	}
	if kept {
		return tokens.AccessToken, nil
	}
	// The login is as its person left it meanwhile: gone, or another account's.
	if access, _, err = service.standingToken(ctx, app, provider, who); access == "" && err == nil {
		err = unconnected("the %s login ran out; connect it again", provider)
	}
	return access, err
}
