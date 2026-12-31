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

// A person of an SSO connection's directory (leafen_sso_people) — the
// SCIM user an identity provider knows by its id. The directory decides
// whether the server's account is on: a person it turns off is suspended on
// the server (suspendedUserSQL) until it turns them on again. It makes no
// app membership; an account it makes joins the documents by their own
// rule for its domain (leafen.JoinSSOArrivalWorkspaces).

type storedSSOPerson struct {
	ID           string `db:"id"`
	ConnectionID string `db:"connection_id"`
	UserID       string `db:"user_id"`
	ExternalID   string `db:"external_id"`
	// UserName is the userName the directory sent them by where that isn't
	// their email, "" where it is (enterprise_scim_user_name.go).
	UserName  string `db:"user_name"`
	Active    int    `db:"active"`
	CreatedAt int64  `db:"created_at"`
	UpdatedAt int64  `db:"updated_at"`
	// The person's place in the company and how they are reached, as the directory sent it (enterprise_scim_profile.go).
	scimProfile
}

const storedSSOPersonColumns = `[[id]], [[connection_id]], [[user_id]], [[external_id]], [[user_name]], [[active]], [[created_at]], [[updated_at]],
	[[title]], [[department]], [[division]], [[organization]], [[cost_center]], [[employee_number]], [[manager_id]], [[user_type]],
	[[work_phone]], [[mobile_phone]], [[email_type]], [[alternate_email]], [[alternate_email_type]]`

// outOfReach says whether an account stays out of the directory's reach
// (leafen.SSOProtectedAccountSQL): a server administrator, an administrator
// of the connection or the owner of an organization home to its people. The
// directory doesn't take them, nor turn off, rename or readdress one it sent
// before they became one; their turning off from before holds them no more.
func (handler *enterpriseSCIMUserHandler) outOfReach(app core.App, userID string) (bool, error) {
	return leafen.SSOAccountProtected(app, handler.connectionID, userID)
}

// scimOutOfReachDetail says why the directory doesn't change a user.
const scimOutOfReachDetail = "The server keeps this user out of the directory's reach: a server administrator, " +
	"an administrator of this connection or the owner of an organization its people join. " +
	"Change them on the server; the directory may still send their externalId or turn them on."

func (handler *enterpriseSCIMUserHandler) person(id string) (storedSSOPerson, error) {
	person := storedSSOPerson{}
	err := handler.app.DB().NewQuery(`SELECT ` + storedSSOPersonColumns + ` FROM {{leafen_sso_people}}
		WHERE [[id]] = {:id} AND [[connection_id]] = {:connectionId}`).
		Bind(dbx.Params{"id": id, "connectionId": handler.connectionID}).One(&person)
	if errors.Is(err, sql.ErrNoRows) {
		return person, scimErrors.ScimErrorResourceNotFound(id)
	}
	return person, err
}

func (handler *enterpriseSCIMUserHandler) resource(personID string) (scim.Resource, error) {
	return loadSCIMUserResource(handler.app, handler.connectionID, personID)
}
