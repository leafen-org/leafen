package organization

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/elimity-com/scim"
	scimErrors "github.com/elimity-com/scim/errors"
	filterParser "github.com/scim2/filter-parser/v2"
)

// A connection's directory sends people: each a person of the connection
// (leafen_sso_people), its account and whether it is active (scim_people.go).
// A person turned off has every way in ended and stays suspended on the
// server. SCIM does not create a parallel account, role, session or policy
// authority.
type enterpriseSCIMUserHandler struct {
	app                 core.App
	connectionID        string
	diagnosticReference string
}

func (handler *enterpriseSCIMUserHandler) Create(
	request *http.Request,
	attributes scim.ResourceAttributes,
) (scim.Resource, error) {
	ctx := context.Background()
	if request != nil {
		ctx = request.Context()
	}
	email, userName, err := scimUserAddress(handler.app, handler.connectionID, attributes)
	if err != nil {
		return scim.Resource{}, err
	}
	name := scimDisplayName(attributes)
	externalID, _ := scimStringAttribute(attributes, "externalId")
	active := scimBoolAttribute(attributes, "active", true)
	profile, err := readSCIMProfile(attributes)
	if err != nil {
		return scim.Resource{}, err
	}
	var emailAddresses []scimEmail
	if value, present := attributes["emails"]; present {
		var err error
		emailAddresses, err = parseSCIMEmails(value)
		if err != nil {
			return scim.Resource{}, err
		}
	}
	sent := scimUserSent{UserName: userName, Name: name, ExternalID: externalID, Active: active, Profile: profile}
	if resource, again, err := handler.sendAgain(email, sent, attributes); again || err != nil {
		return resource, err
	}
	personID := ""
	unknown := scimUnknownPassword(handler.app, email)
	err = handler.app.RunInTransaction(func(txApp core.App) error {
		existing, err := leafen.FindAccountByEmail(txApp, email)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		user, err := findOrCreateSCIMUser(txApp, email, name, unknown)
		if err != nil {
			return err
		}
		made := existing == nil || existing.Id != user.Id
		// One the directory sent already is a duplicate; whoever the
		// connection keeps out of its reach (outOfReach) stays as they are.
		var held int
		if err := txApp.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_sso_people}} WHERE [[connection_id]] = {:connectionId} AND [[user_id]] = {:userId}`).
			Bind(dbx.Params{"connectionId": handler.connectionID, "userId": user.Id}).Row(&held); err != nil {
			return err
		}
		protected, err := handler.outOfReach(txApp, user.Id)
		if err != nil {
			return err
		}
		if held > 0 {
			return scimRefusal(scimErrors.ScimErrorUniqueness, "The directory already sent this user.")
		}
		if protected {
			return scimRefusal(scimErrors.ScimErrorUniqueness, scimOutOfReachDetail)
		}
		if emailAddresses != nil {
			state, err := leafen.AccountEmailSnapshot(txApp, user)
			if err != nil {
				return err
			}
			named := ""
			if userName == "" {
				named = email
			}
			plan := &scimEmailPlan{Revision: state.Revision}
			if plan.Addresses, plan.Said, err = handler.in(txApp).takenEmails(leafen.NormalizePageShareEmail(user.Email()), named, emailAddresses); err != nil {
				return err
			}
			if err := handler.applyEmails(txApp, user, plan); err != nil {
				return err
			}
			profile.keepEmails(profile.scimSentEmails, plan)
		}
		if name != "" && user.GetString("name") != name {
			if _, err := leafen.MutateAccountProfileAuthority(
				txApp, user, name, user.GetString("profile_avatar"),
			); err != nil {
				return err
			}
		}
		if personID, err = newSCIMRecordID("lcp_"); err != nil {
			return err
		}
		if err := handler.in(txApp).freeUserName(userName, ""); err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		row := dbx.Params{"id": personID, "connection_id": handler.connectionID, "user_id": user.Id, "user_name": userName,
			"external_id": externalID, "active": leafen.BoolInt(active), "created_at": now, "updated_at": now}
		for column, value := range profile.columns() {
			row[column] = value
		}
		if _, err := txApp.DB().Insert(leafen.SSOPeopleTable, row).Execute(); err != nil {
			return err
		}
		if err := leafen.ActivateSCIMListResource(
			ctx, txApp, handler.connectionID, leafen.SCIMListAccessResourceTypeUser,
			leafen.SCIMListAccessAllFilterKey, "", personID,
		); err != nil {
			return err
		}
		if !active {
			// Deprovisioned: every way in ends, its AI connections too.
			if _, err := leafen.EndAccountAccess(txApp, user.Id); err != nil {
				return err
			}
		} else if made {
			// A newcomer the directory sent joins the documents as a first
			// single sign-on does, by their own rule for the domain.
			if err := leafen.JoinSSOArrivalWorkspaces(txApp, user.Id, email); err != nil {
				return err
			}
		}
		// Whoever the directory brings is in their company groups where they joined.
		groups, err := leafen.CompanyGroupsOfPeople(txApp, []string{user.Id})
		if err != nil {
			return err
		}
		if err := leafen.CompanyPeopleChanged(txApp, []string{user.Id}, groups, now); err != nil {
			return err
		}
		return recordConnectionAudit(txApp, handler.connectionID, "scim", "scim.user.created", "user", user.Id, nil)
	})
	if errors.Is(err, errSCIMAddressHeldUnproven) {
		// The refusal says why, and the server's audit log keeps it with the account that holds the address.
		if holder, findErr := leafen.FindAccountByEmail(handler.app, email); findErr == nil {
			_ = recordConnectionAudit(handler.app, handler.connectionID, "scim", "scim.user.held_unproven", "user", holder.Id, nil)
		}
		return scim.Resource{}, scimRefusal(scimErrors.ScimErrorUniqueness, scimHeldUnprovenDetail(email))
	}
	if err != nil {
		return scim.Resource{}, handler.storageError("user-create", err)
	}
	return handler.resource(personID)
}

// scimHeldUnprovenDetail says why an address an account holds unproven isn't
// provisioned yet, and what lets it be.
func scimHeldUnprovenDetail(email string) string {
	return "An account on the server holds " + email + " without having proven it. Its person keeps that account: " +
		"once they log in through this connection's single sign-on and choose that account (or a new one), " +
		"send this user again and it joins the account they chose."
}

func (handler *enterpriseSCIMUserHandler) Get(_ *http.Request, id string) (scim.Resource, error) {
	person, err := handler.person(id)
	if err != nil {
		return scim.Resource{}, handler.storageError("user-get", err)
	}
	return handler.resource(person.ID)
}

func (handler *enterpriseSCIMUserHandler) GetAll(
	_ *http.Request,
	params scim.ListRequestParams,
) (scim.Page, error) {
	if params.FilterValidator != nil {
		resource, found, err := handler.filteredUser(params.FilterValidator.GetFilter())
		if err != nil {
			return scim.Page{}, err
		}
		resources := []scim.Resource{}
		if found && params.Count > 0 && params.StartIndex <= 1 {
			resources = append(resources, resource)
		}
		return scim.Page{TotalResults: leafen.BoolInt(found), Resources: resources}, nil
	}
	page, err := loadSCIMUserList(handler.app, handler.connectionID, params)
	if err != nil {
		return scim.Page{}, handler.storageError("user-list", err)
	}
	return page, nil
}

func (handler *enterpriseSCIMUserHandler) Replace(
	_ *http.Request,
	id string,
	attributes scim.ResourceAttributes,
) (scim.Resource, error) {
	person, err := handler.person(id)
	if err != nil {
		return scim.Resource{}, handler.storageError("user-replace-load", err)
	}
	user, err := handler.app.FindRecordById("users", person.UserID)
	if err != nil {
		return scim.Resource{}, handler.storageError("user-replace-account", err)
	}
	if sent, ok := scimStringAttribute(attributes, "userName"); !ok || !person.calledBy(sent, user) {
		return scim.Resource{}, scimRefusal(scimErrors.ScimErrorMutability, scimUserNameStays)
	}
	name := scimDisplayName(attributes)
	externalID, _ := scimStringAttribute(attributes, "externalId")
	active := scimBoolAttribute(attributes, "active", true)
	profile, err := readSCIMProfile(attributes)
	if err != nil {
		return scim.Resource{}, err
	}
	var emailPlan *scimEmailPlan
	if value, present := attributes["emails"]; present {
		emailPlan, err = handler.emailPlan(user, attributes["userName"], value)
		if err != nil {
			return scim.Resource{}, err
		}
	}
	profile.keepEmails(person.scimSentEmails, emailPlan)
	changed, err := handler.updatePerson(&person, user, active, name, externalID, emailPlan)
	if err != nil {
		return scim.Resource{}, err
	}
	if placed, err := handler.saveProfile(&person, profile); err != nil {
		return scim.Resource{}, err
	} else if placed {
		changed = true
	}
	if !changed {
		return scim.Resource{}, nil
	}
	return handler.resource(person.ID)
}

func (handler *enterpriseSCIMUserHandler) Delete(_ *http.Request, id string) error {
	person, err := handler.person(id)
	if err != nil {
		return handler.storageError("user-delete-load", err)
	}
	user, err := handler.app.FindRecordById("users", person.UserID)
	if err != nil {
		return handler.storageError("user-delete-account", err)
	}
	_, err = handler.updatePerson(&person, user, false, user.GetString("name"), person.ExternalID)
	return err
}

// updatePerson keeps what a replace, a patch or a delete changes of a
// person — whether they are active, their name, the directory's id for them
// and their addresses — at once, true when something changed.
func (handler *enterpriseSCIMUserHandler) updatePerson(
	person *storedSSOPerson,
	user *core.Record,
	active bool,
	name string,
	externalID string,
	emailPlans ...*scimEmailPlan,
) (bool, error) {
	var emailPlan *scimEmailPlan
	if len(emailPlans) > 0 {
		emailPlan = emailPlans[0]
	}
	// None given (a replace without one, displayName removed) leaves the
	// name a proof of the address gives, as when SCIM makes the account.
	name = leafen.ProvenAccountName(name, user.Email())
	externalID = strings.TrimSpace(externalID)
	wasActive := person.Active == 1
	changed := wasActive != active || person.ExternalID != externalID || user.GetString("name") != name || emailPlan != nil
	if !changed {
		return false, nil
	}
	err := handler.app.RunInTransaction(func(txApp core.App) error {
		// Someone out of the directory's reach is neither turned off,
		// renamed nor readdressed by it; its own id for them, and turning
		// them on, still go through.
		if (wasActive && !active) || user.GetString("name") != name || emailPlan != nil {
			protected, err := handler.outOfReach(txApp, user.Id)
			if err != nil {
				return err
			}
			if protected {
				return scimRefusal(scimErrors.ScimErrorMutability, scimOutOfReachDetail)
			}
		}
		storedUser, err := txApp.FindRecordById("users", user.Id)
		if err != nil {
			return err
		}
		if err := handler.applyEmails(txApp, storedUser, emailPlan); err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_sso_people}}
			SET [[active]] = {:active}, [[external_id]] = {:externalId}, [[updated_at]] = {:now}
			WHERE [[id]] = {:id}`).Bind(dbx.Params{
			"active": leafen.BoolInt(active), "externalId": externalID, "now": now, "id": person.ID,
		}).Execute(); err != nil {
			return err
		}
		if _, err := leafen.MutateAccountProfileAuthority(
			txApp, storedUser, name, storedUser.GetString("profile_avatar"),
		); err != nil {
			return err
		}
		if !active && wasActive {
			// Deprovisioned: every way in ends, its AI connections too.
			if _, err := leafen.EndAccountAccess(txApp, user.Id); err != nil {
				return err
			}
		}
		// Turned off or on, they go out of their company groups or come back;
		// a new name or address moves them in none.
		var groups []string
		if wasActive != active {
			if err := leafen.PeopleMembershipChangedEverywhere(txApp, user.Id, "scim"); err != nil {
				return err
			}
			if groups, err = leafen.CompanyGroupsOfPeople(txApp, []string{user.Id}); err != nil {
				return err
			}
		}
		if err := leafen.CompanyPeopleChanged(txApp, []string{user.Id}, groups, now); err != nil {
			return err
		}
		// The line names whom it changed and, when it turned them off or
		// on, the status it went to.
		action := "scim.user.updated"
		if wasActive != active {
			action += "." + scimMembershipStatus(active)
		}
		return recordConnectionAudit(txApp, handler.connectionID, "scim", action, "user", storedUser.Id, nil)
	})
	if err != nil {
		return false, handler.storageError("user-update", err)
	}
	refreshed, err := handler.person(person.ID)
	if err == nil {
		*person = refreshed
	}
	return true, err
}

func (handler *enterpriseSCIMUserHandler) filteredUser(expression filterParser.Expression) (scim.Resource, bool, error) {
	attribute, ok := expression.(*filterParser.AttributeExpression)
	if !ok || attribute.Operator != filterParser.EQ {
		return scim.Resource{}, false, scimRefusal(scimErrors.ScimErrorTooMany, "The filter takes one eq comparison.")
	}
	value, ok := attribute.CompareValue.(string)
	if !ok {
		return scim.Resource{}, false, scimRefusal(scimErrors.ScimErrorInvalidFilter, "The filter compares with a string.")
	}
	var personID string
	var err error
	switch attribute.AttributePath.AttributeName {
	case "id":
		var person storedSSOPerson
		person, err = handler.person(value)
		personID = person.ID
	case "externalId":
		if value == "" {
			// An empty externalId finds no user.
			return scim.Resource{}, false, nil
		}
		err = handler.app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_sso_people}}
			WHERE [[connection_id]] = {:connectionId} AND ` + leafen.PartialIndexKey(`[[external_id]]`, ` = {:externalId}`)).
			Bind(dbx.Params{"connectionId": handler.connectionID, "externalId": value}).Row(&personID)
	case "userName":
		personID, err = handler.personCalled(value)
	default:
		return scim.Resource{}, false, scimRefusal(scimErrors.ScimErrorTooMany, "The filter takes id, userName or externalId.")
	}
	if errors.Is(err, sql.ErrNoRows) {
		return scim.Resource{}, false, nil
	}
	if err != nil {
		return scim.Resource{}, false, handler.storageError("user-filter", err)
	}
	resource, err := handler.resource(personID)
	return resource, err == nil, err
}

// in is the handler reading and writing in a transaction.
func (handler *enterpriseSCIMUserHandler) in(app core.App) *enterpriseSCIMUserHandler {
	inside := *handler
	inside.app = app
	return &inside
}

func (handler *enterpriseSCIMUserHandler) storageError(stage string, err error) error {
	return normalizeSCIMStorageError(handler.app, handler.diagnosticReference, stage, err)
}
