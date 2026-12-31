package organization

import (
	"database/sql"
	"errors"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/elimity-com/scim"
	scimErrors "github.com/elimity-com/scim/errors"
)

// Someone the directory deleted or turned off, and makes again: rehired, or
// deleted there by mistake. It forgot the id it knew them by, so it sends
// them as someone new, under an externalId of its own making, and a person it
// deleted is no duplicate of the one it sends (RFC 7644, 3.6). An address is
// one account here, so they are the same person, on again as they are sent
// now; what they had stays theirs, and the logins that ended stay ended.

// personOff is the connection's person of an address, where the directory has
// them off; sql.ErrNoRows for none.
func (handler *enterpriseSCIMUserHandler) personOff(email string) (person storedSSOPerson, user *core.Record, err error) {
	if user, err = leafen.FindAccountByEmail(handler.app, email); err != nil {
		return person, nil, err
	}
	err = handler.app.DB().NewQuery(`SELECT ` + storedSSOPersonColumns + ` FROM {{leafen_sso_people}}
		WHERE [[connection_id]] = {:connection} AND [[user_id]] = {:user} AND [[active]] = 0`).
		Bind(dbx.Params{"connection": handler.connectionID, "user": user.Id}).One(&person)
	return person, user, err
}

// scimUserSent is what a create says of a person, beside their addresses.
type scimUserSent struct {
	UserName, Name, ExternalID string
	Active                     bool
	Profile                    scimProfile
}

// sendAgain takes the person a create names that the directory has off, true
// when there was one.
func (handler *enterpriseSCIMUserHandler) sendAgain(email string, sent scimUserSent, attributes scim.ResourceAttributes) (scim.Resource, bool, error) {
	// Nearly every create is of someone new, told without the write.
	if _, _, err := handler.personOff(email); errors.Is(err, sql.ErrNoRows) {
		return scim.Resource{}, false, nil
	} else if err != nil {
		return scim.Resource{}, false, handler.storageError("user-create-again", err)
	}
	resource, again := scim.Resource{}, false
	err := handler.app.RunInTransaction(func(txApp core.App) error {
		inside := handler.in(txApp)
		person, user, err := inside.personOff(email)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		again = true
		if err := inside.freeUserName(sent.UserName, person.ID); err != nil {
			return err
		}
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_sso_people}} SET [[user_name]] = {:userName} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"userName": sent.UserName, "id": person.ID}).Execute(); err != nil {
			return err
		}
		person.UserName = sent.UserName
		var emailPlan *scimEmailPlan
		if value, present := attributes["emails"]; present {
			if emailPlan, err = inside.emailPlan(user, attributes["userName"], value); err != nil {
				return err
			}
		}
		sent.Profile.keepEmails(person.scimSentEmails, emailPlan)
		if _, err := inside.updatePerson(&person, user, sent.Active, sent.Name, sent.ExternalID, emailPlan); err != nil {
			return err
		}
		if _, err := inside.saveProfile(&person, sent.Profile); err != nil {
			return err
		}
		resource, err = inside.resource(person.ID)
		return err
	})
	if err != nil {
		return scim.Resource{}, again, handler.storageError("user-create-again", err)
	}
	return resource, again, nil
}

// freeUserName lets the person of an id, "" for someone new, be sent by a
// userName: refused where the directory calls someone else by it, and taken
// off one it has off, whose name it was before.
func (handler *enterpriseSCIMUserHandler) freeUserName(userName, personID string) error {
	if userName == "" {
		return nil
	}
	called, err := handler.personCalled(userName)
	if errors.Is(err, sql.ErrNoRows) || err == nil && called == personID {
		return nil
	}
	if err != nil {
		return err
	}
	result, err := handler.app.DB().NewQuery(`UPDATE {{leafen_sso_people}} SET [[user_name]] = '' WHERE [[id]] = {:id} AND [[active]] = 0`).
		Bind(dbx.Params{"id": called}).Execute()
	if err != nil {
		return err
	}
	if freed, err := result.RowsAffected(); err != nil || freed == 1 {
		return err
	}
	return scimRefusal(scimErrors.ScimErrorUniqueness, "The directory already sent a user with this userName.")
}
