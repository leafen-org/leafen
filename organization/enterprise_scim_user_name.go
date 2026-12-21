package organization

import (
	"database/sql"
	"errors"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/elimity-com/scim"
	scimErrors "github.com/elimity-com/scim/errors"
)

// A person's account is their email address, and a directory may call them by
// something else: authentik sends the login name it keeps, Microsoft Entra ID
// a principal name on a domain that takes no mail. Their address then is the
// one their emails give, and the userName is kept as sent, given back and
// found by, so the directory meets them again by it.

// scimUserAddress is the address a user's attributes name an account by, and
// the userName to keep beside it, "" where that is the address. The userName
// is the address where it is one on the connection's domains; else the primary
// of the user's emails, or the only one, is.
func scimUserAddress(app core.App, connectionID string, attributes scim.ResourceAttributes) (email, userName string, err error) {
	sent, ok := scimStringAttribute(attributes, "userName")
	if !ok {
		return "", "", scimRefusal(scimErrors.ScimErrorInvalidValue, "userName is required.")
	}
	named, isAddress := leafen.NormalizeEmailIdentity(sent)
	if isAddress {
		err := requireConnectionDomain(app, connectionID, named)
		if err == nil || !errors.Is(err, errConnectionDomainNotVerified) {
			return named, "", err
		}
	}
	addresses := []leafen.AccountEmailAddress{}
	if value, present := attributes["emails"]; present && value != nil {
		if addresses, err = parseSCIMEmails(value); err != nil {
			return "", "", err
		}
	}
	for _, address := range addresses {
		if address.Primary || len(addresses) == 1 {
			email = address.Email
		}
	}
	if email == "" || email == named {
		if isAddress {
			return "", "", scimRefusal(scimErrors.ScimErrorInvalidValue, scimUnverifiedDomainDetail(named))
		}
		return "", "", scimRefusal(scimErrors.ScimErrorInvalidValue,
			"userName isn't an email address, so emails must name the user's primary one.")
	}
	if err := requireConnectionDomain(app, connectionID, email); errors.Is(err, errConnectionDomainNotVerified) {
		return "", "", scimRefusal(scimErrors.ScimErrorInvalidValue, scimUnverifiedDomainDetail(email))
	} else if err != nil {
		return "", "", err
	}
	return email, sent, nil
}

// calledBy says whether a userName is the person's: the one the directory
// sent them by, or their email address.
func (person storedSSOPerson) calledBy(userName string, user *core.Record) bool {
	userName = strings.TrimSpace(userName)
	return person.UserName != "" && strings.EqualFold(userName, person.UserName) || strings.EqualFold(userName, user.Email())
}

// scimUserNameStays refuses a change of it.
const scimUserNameStays = "userName can't change; it is what the directory calls this user by, or their email address."

// personCalled is the id of the connection's person of a userName, sent as it
// is or as their address; sql.ErrNoRows for none.
func (handler *enterpriseSCIMUserHandler) personCalled(userName string) (id string, err error) {
	err = handler.app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_sso_people}}
		WHERE [[connection_id]] = {:connection} AND [[user_name]] <> '' AND lower([[user_name]]) = lower({:userName})`).
		Bind(dbx.Params{"connection": handler.connectionID, "userName": strings.TrimSpace(userName)}).Row(&id)
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	email, valid := leafen.NormalizeEmailIdentity(userName)
	if !valid {
		return "", sql.ErrNoRows
	}
	user, err := leafen.FindAccountByEmail(handler.app, email)
	if err != nil {
		return "", err
	}
	err = handler.app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_sso_people}}
		WHERE [[connection_id]] = {:connection} AND [[user_id]] = {:userId}`).
		Bind(dbx.Params{"connection": handler.connectionID, "userId": user.Id}).Row(&id)
	return id, err
}
