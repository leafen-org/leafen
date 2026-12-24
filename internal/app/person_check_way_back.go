package app

import (
	"errors"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An account whose password no one knows, with no passkey for this address,
// that no company made — its person came in by the server's Google login, by
// their company's login to an account an administrator made, or by the link in
// an invitation's mail — is given its first password or passkey, once a few
// minutes have passed since they logged in, by going back the way they came
// (asksBeforeWayIn): whoever sat down at their open screen could else leave
// themselves a way in that stays. What there is to go back by is asked for
// in this order:
//
//   - the login the account is linked to, gone through again as a company's is
//     (person_check_sso.go);
//   - a 2-step code from before this sign-in (twoStepStanding);
//   - a code mailed to the account's own address, where the server proved it
//     and sends mail (person_check_mail.go). Whoever reads that mailbox could
//     choose the password by a reset's link anyway.
//
// It is only ever what works now, as far as the server can tell: a login
// that is off, a server that sends no mail, an address nobody proved — one an
// invitation's link copied from the screen gave — are no way back. An account
// with none of them is asked nothing, as it could answer nothing: one made by
// a name alone, or one whose passkeys were all made at another address, which
// a server takes no more once its own address is another. The latter is asked
// for its 2-step code alone where that stands, as it proves itself to a
// service by it.
//
// None of it is asked of a sign-in that is to choose the account's password
// before anything else (passwordStepAsked): that step has nothing beside it to
// confirm by, and leaving it unfinished opens nothing.

// wayBack is what an account's person can go back by, for giving it a way in.
type wayBack struct {
	// login is the login it is linked to, on now where linked says so.
	login  companyLogin
	linked bool
	// code says its 2-step code stands.
	code bool
	// mail is the address a code is mailed to, "" for none.
	mail string
}

// wayIn is the login's kind as a screen words it: the server's Google login,
// or a company's.
func (login companyLogin) wayIn() string {
	if login.Provider == authProviderGoogle {
		return accountWayInGoogle
	}
	return accountWayInCompany
}

// wayBackOf reads them, for one of the account's sign-ins. An account that
// has a passkey here is asked for that first, and has the mail beside it.
func wayBackOf(app core.App, user *core.Record, ways personCheckWays, sessionID string) (wayBack, error) {
	back := wayBack{}
	if ways.password || ways.companyMade {
		return back, nil
	}
	var err error
	if back.mail, err = provenAddressMailed(app, user); err != nil || ways.passkey {
		return back, err
	}
	if back.login, back.linked, err = linkedLoginOf(app, user); err != nil || !ways.code {
		return back, err
	}
	standing, err := twoStepStandingOf(app, user.Id, sessionID)
	back.code = standing.Stands
	return back, err
}

// asked says whether the account is asked for any of it: its 2-step code
// alone asks nothing but where its passkeys are all for other addresses.
func (back wayBack) asked(ways personCheckWays) bool {
	return back.linked || back.mail != "" || (back.code && ways.passkeyElsewhere())
}

// linkedLoginOf is the login on now that has let the account in: a
// connection's OIDC login or the server's Google login it is linked to, or
// the SAML login of the connection that holds its address's domain, where the
// log holds a login by one. A login that would let it in by its domain alone
// and never has is none: its company may not know the person. One another
// connection's required single sign-on refuses is none either.
func linkedLoginOf(app core.App, user *core.Record) (companyLogin, bool, error) {
	bySAML := false
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_auth_audit_events}} WHERE [[owner_id]] = {:owner}
		AND [[method]] = {:method} AND [[outcome]] = 'success')`).
		Bind(dbx.Params{"owner": user.Id, "method": authAuditMethodSAMLSignin}).Row(&bySAML); err != nil {
		return companyLogin{}, false, err
	}
	login, on, err := connectionLoginOf(app, user, func(login companyLogin) bool {
		return login.Linked || (bySAML && login.Method == ssoMethodSAML)
	})
	if err != nil || on {
		return login, on, err
	}
	linked := false
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{_externalAuths}}
		WHERE [[provider]] = {:google} AND [[collectionRef]] = {:users} AND [[recordRef]] = {:user})`).
		Bind(dbx.Params{"google": authProviderGoogle, "users": user.Collection().Id, "user": user.Id}).Row(&linked); err != nil || !linked {
		return companyLogin{}, false, err
	}
	settings, err := loadAdministratorSettings(app)
	if err != nil || !settings.GoogleEnabled || settings.GoogleClientID == "" || settings.GoogleSecretCipher == "" {
		return companyLogin{}, false, err
	}
	if err := authorizeEnterpriseSSOSignIn(app, user.Id, samlAuthenticationMethodOAuth, authProviderGoogle); err != nil {
		if errors.Is(err, errSAMLRequired) {
			err = nil
		}
		return companyLogin{}, false, err
	}
	return companyLogin{Method: ssoMethodOIDC, Provider: authProviderGoogle, Linked: true}, true, nil
}

// provenAddressMailed is the account's address a code can be mailed to: its
// own, or else another it holds, that the server proved, where the server
// sends mail; "" for none.
func provenAddressMailed(app core.App, user *core.Record) (string, error) {
	settings, err := loadAdministratorSettings(app)
	if err != nil || !notificationEmailConfigured(settings) {
		return "", err
	}
	addresses := []string{}
	err = app.DB().NewQuery(`SELECT [[address]].[[email]] FROM {{leafen_account_emails}} [[address]]
		WHERE [[address]].[[user_id]] = {:user} AND ` + provenAccountEmailSQL("[[address]].") + `
		ORDER BY [[address]].[[email]] <> {:own}, [[address]].[[email]] LIMIT 1`).
		Bind(dbx.Params{"user": user.Id, "own": normalizePageShareEmail(user.Email())}).Column(&addresses)
	if err != nil || len(addresses) == 0 {
		return "", err
	}
	return addresses[0], nil
}

// maskedAddress is an address as a screen anyone may be sitting at shows it:
// its first letter and its domain.
func maskedAddress(address string) string {
	name, domain, found := strings.Cut(address, "@")
	if !found || name == "" {
		return ""
	}
	_, first := utf8.DecodeRuneInString(name)
	return name[:first] + "•••@" + domain
}

// wayInOf is what the screen that gives the account a way in asks for, nil
// where a password, a passkey alone or its company's login is.
func wayInOf(app core.App, user *core.Record, ways personCheckWays, sessionID string) (*accountReauthWayIn, error) {
	back, err := wayBackOf(app, user, ways, sessionID)
	if err != nil || !back.asked(ways) {
		return nil, err
	}
	in := &accountReauthWayIn{Code: back.code, Mail: maskedAddress(back.mail)}
	if back.linked {
		in.Login = back.login.wayIn()
	}
	// What to do where none of it works is an administrator's own to do.
	in.Administrator, err = isAdministrator(app, user.Id)
	return in, err
}
