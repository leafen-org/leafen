package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who a login through a connection's OIDC provider is, the same person
// whichever of the connection's ways told the server of them first:
//
//  1. the account linked to the provider's subject, from an earlier login;
//  2. the person the connection's directory sent over SCIM under that
//     subject as their externalId — or under the directory's object id, which
//     Microsoft's tokens give as "oid" beside a subject of their own;
//  3. the account holding the email the provider proves.
//
// A subject and an externalId are the connection's own names for a person,
// so the first two hold whatever the token says of the email. The third
// needs the email proven: the provider says it is verified, or says nothing
// of it and the address is on the connection's verified domains, whose
// addresses its provider gives out, as a SAML login's are taken. One the
// provider says isn't verified names no one, and an address an account holds
// without having proven it hands no account over: its person chooses
// (auth_provider_choice.go).
//
// A login for the connection's domains alone reaches only the accounts with
// an address on them, whoever its provider names; one that signs in whoever
// the provider vouches for is the server's administrators' to set
// (organization/enterprise_oidc_config.go).

var (
	errAuthProviderIdentityDenied  = errors.New(errorCodeAuthProviderIdentityDenied)
	errAuthProviderEmailUnverified = errors.New(errorCodeAuthProviderEmailUnverified)
)

// authProviderPerson is the account a login is known to be before its email
// is asked: linked to it already, or the directory's person under its
// subject. way is oidcTrialLinked or oidcTrialDirectory, "" for neither.
func authProviderPerson(app core.App, provider string, connection *storedOIDCProvider, claims authProviderClaims) (user *core.Record, way string, err error) {
	user, linked, err := findAuthProviderUser(app, provider, claims.Issuer, claims.Subject)
	if err != nil || connection == nil {
		if linked {
			way = oidcTrialLinked
		}
		return user, way, err
	}
	if linked {
		way = oidcTrialLinked
	} else if user, err = connectionDirectoryPerson(app, connection.ConnectionID, claims); err != nil {
		return nil, "", err
	} else if user != nil {
		way = oidcTrialDirectory
	}
	if user == nil || connection.People == oidcPeopleAnyone {
		return user, way, nil
	}
	var held int
	if err := app.DB().NewQuery(`SELECT EXISTS (` + ssoConnectionDomainsSQL("{:connection}") +
		` AND [[sso_domain]].[[domain]] IN (` + managedAccountDomainSQL("{:user}") + `))`).
		Bind(dbx.Params{"connection": connection.ConnectionID, "user": user.Id}).Row(&held); err != nil {
		return nil, "", err
	}
	if held == 0 {
		return nil, "", errAuthProviderIdentityDenied
	}
	return user, way, nil
}

// connectionDirectoryPerson is the account of the person the connection's
// directory sent under the login's subject, or object id, nil without one.
func connectionDirectoryPerson(app core.App, connectionID string, claims authProviderClaims) (*core.Record, error) {
	for _, externalID := range []string{claims.Subject, claims.ObjectID} {
		if externalID == "" {
			continue
		}
		var userID string
		err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_sso_people}}
			WHERE [[connection_id]] = {:connection} AND ` + partialIndexKey(`[[external_id]]`, ` = {:externalId}`)).
			Bind(dbx.Params{"connection": connectionID, "externalId": externalID}).Row(&userID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return app.FindRecordById("users", userID)
	}
	return nil, nil
}

// ssoConnectionHoldsAddress says whether an email is on a verified domain of
// the connection.
func ssoConnectionHoldsAddress(app core.App, connectionID, email string) (bool, error) {
	var held int
	err := app.DB().NewQuery(`SELECT EXISTS (` + ssoConnectionDomainsSQL("{:connection}") + ` AND [[sso_domain]].[[domain]] = {:domain})`).
		Bind(dbx.Params{"connection": connectionID, "domain": emailDomain(email)}).Row(&held)
	return held == 1, err
}

// requireProvenLoginEmail holds a login no account is known by to an email
// that may name one, and says whether the connection holds its domain.
func requireProvenLoginEmail(app core.App, connection *storedOIDCProvider, claims authProviderClaims) (onDomain bool, err error) {
	if connection != nil && claims.Email != "" {
		if onDomain, err = ssoConnectionHoldsAddress(app, connection.ConnectionID, claims.Email); err != nil {
			return false, err
		}
	}
	switch {
	case claims.Email == "" || (!claims.EmailVerified && (claims.EmailDenied || !onDomain)):
		return false, errAuthProviderEmailUnverified
	case connection != nil && connection.People == oidcPeopleDomains && !onDomain:
		return false, errAuthProviderIdentityDenied
	}
	return onDomain, nil
}

// authorizeProviderNewcomer says whether a login may make an account for
// someone new: one on a verified domain of a connection that makes accounts,
// as the company's own single sign-on, whatever the server's sign-up policy;
// anyone else by that policy — an address an invitation or a workspace's
// allowed domain admits where sign-up is closed (signup_invitations.go), the
// invitation in the admission's Join.
func authorizeProviderNewcomer(app core.App, connection *storedOIDCProvider, claims authProviderClaims, onDomain bool, asked serviceInvitationsAsked) (signupAdmission, error) {
	if connection != nil && onDomain && connection.AccountCreation == samlAccountCreationAutomatic {
		return signupAdmission{}, nil
	}
	admission := signupAdmission{Away: asked.err}
	var err error
	if admission.Invited, err = signupAddressAdmitted(app, claims.Email, asked); err != nil {
		return signupAdmission{}, err
	}
	if admission.Invited {
		if admission.Join, err = admittedAddressJoin(app, claims.Email, asked); err != nil {
			return signupAdmission{}, err
		}
	}
	_, err = authorizeSelfServiceAccountCreation(app, admission)
	return admission, err
}

// keepProviderNewcomer keeps how someone a login made an account for came:
// by the invitation that admitted them, as a sign-up's is, and as one of the
// company's by a connection's login on its domain, or where anyone may sign
// up, else from outside by an invitation to a page or a service's own. That
// service isn't told of them, who came without its link (account.Arrival):
// it can't say they are from outside, so it is kept here.
func keepProviderNewcomer(app core.App, userID string, onDomain bool, admission signupAdmission, asked serviceInvitationsAsked, now time.Time) error {
	company, err := ofCompany(context.Background(), app, userID)
	if err != nil {
		return err
	}
	switch {
	case onDomain:
		err = KeepAccountOfCompanyLogin(app, userID)
	case !admission.Invited:
		err = keepAccountBelonging(app, userID, accountOfCompany, accountBelongsBySignUp, "")
	case admission.Join.Service != "" && !company:
		err = keepAccountBelonging(app, userID, accountFromOutside, accountBelongsByServiceInvitation, admission.Join.InviterID)
	}
	if err != nil {
		return err
	}
	join, err := asked.lettingIn(app, admission.Join)
	if err != nil {
		return err
	}
	return recordAccountJoin(app, userID, join, now)
}

// connectionOfLogin is the connection whose login a provider id names, nil
// for the server's Google login.
func connectionOfLogin(app core.App, provider string) (*storedOIDCProvider, error) {
	if provider == authProviderGoogle {
		return nil, nil
	}
	stored, err := loadOIDCProvider(app, "[[id]] = {:value}", provider)
	if err != nil {
		return nil, err
	}
	return &stored, nil
}

// followConnectionLogin is what a connection keeps of a person from each
// login of theirs, in the login's own transaction once its account is known
// and linked; claims.Raw is everything their provider said of them.
func followConnectionLogin(app core.App, connection *storedOIDCProvider, user *core.Record, claims authProviderClaims, now time.Time) error {
	if connection == nil {
		return nil
	}
	return takeLoginGroups(app, connection.ConnectionID, user.Id, claims, now)
}

// maxKeptLoginClaims bounds what is kept of a login's claims while its
// person chooses an account; more than that is left for their next login.
const maxKeptLoginClaims = 64 << 10

// keptLoginClaims is a login's claims as kept with its choice.
func keptLoginClaims(claims authProviderClaims) string {
	encoded, err := json.Marshal(claims.Raw)
	if err != nil || len(encoded) > maxKeptLoginClaims {
		return ""
	}
	return string(encoded)
}

func readKeptLoginClaims(kept string) map[string]any {
	raw := map[string]any{}
	if json.Unmarshal([]byte(kept), &raw) != nil {
		return map[string]any{}
	}
	return raw
}

// emailVerifiedClaim reads a token's email_verified: whether it says yes, and
// whether it says no. Some providers write it as text.
func emailVerifiedClaim(value any) (verified, denied bool) {
	switch said := value.(type) {
	case bool:
		return said, !said
	case string:
		yes, err := strconv.ParseBool(said)
		return err == nil && yes, err != nil || !yes
	case nil:
		return false, false
	}
	return false, true
}
