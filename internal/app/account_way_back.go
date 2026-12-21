package app

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// accountWayBack is whether a person signing out of the browser they ask
// from can sign in again without it: a password with an email to sign in
// by, a reset link the server mails to their email, a passkey, a sign-in
// provider their server offers and their email answers, another device still
// signed in, or, as the server's administrator, a code made on the server's
// own computer. Signing out without any asks first, saying what is lost and
// how to come back (the app's sign-out question); with one, it goes at once.
func accountWayBack(app core.App, user *core.Record, currentSessionID string, passwordSet bool) (bool, error) {
	email := strings.TrimSpace(user.Email())
	if email != "" && passwordSet {
		return true, nil
	}
	if administrator, err := isAdministrator(app, user.Id); err != nil || administrator {
		return administrator, err
	}
	if email != "" {
		settings, err := loadAdministratorSettings(app)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		// Settings never saved have no mail or provider set.
		mail := settings.SMTPEnabled && settings.SMTPHost != "" && settings.SenderAddress != ""
		google := settings.GoogleEnabled && settings.GoogleClientID != "" && settings.GoogleSecretCipher != ""
		if mail || google {
			return true, nil
		}
		// A connection's login takes whoever its provider vouches for, or the
		// people of its domains.
		connections, err := oidcProvidersSigningIn(app)
		if err != nil {
			return false, err
		}
		for _, connection := range connections {
			onDomain, err := ssoConnectionHoldsAddress(app, connection.ConnectionID, email)
			if err != nil || onDomain || connection.People == oidcPeopleAnyone {
				return err == nil, err
			}
		}
	}
	held := 0
	if err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM {{leafen_passkeys}} WHERE [[user_id]] = {:user}) +
		(SELECT COUNT(*) FROM {{leafen_auth_sessions}} WHERE [[owner_id]] = {:user} AND [[revoked_at]] = 0
			AND [[expires_at]] > {:now} AND [[id]] <> {:current})`).
		Bind(dbx.Params{"user": user.Id, "now": time.Now().UTC().UnixMilli(), "current": currentSessionID}).Row(&held); err != nil {
		return false, err
	}
	return held > 0, nil
}
