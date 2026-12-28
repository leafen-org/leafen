package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The server's own company groups: lists of the server's people that belong
// to no SSO connection, so a server whose people simply log in to it has
// groups as one with a company's directory does. The server's administrators
// make and keep them, and any account on the server can be on one; every
// service reads them with the others (service_company_groups.go).
//
// A group is kept under the connection its people come through, so these are
// kept under a row of the connections that isn't one: it signs no one in, has
// no domains, directory or administrators, and is there from the first such
// group on. Whatever lists the connections or takes one by its ID leaves it
// out (ssoConnectionRowSQL), and only a group's own routes take its ID.
const serverCompanyGroupsID = "server"

// ssoConnectionRowSQL is true of a row of the connections, named by the
// expression of its ID, that is a connection.
func ssoConnectionRowSQL(id string) string {
	return `(` + id + ` != '` + serverCompanyGroupsID + `')`
}

// keepServerCompanyGroups has the server's own groups their row, as the first
// of them is made.
func keepServerCompanyGroups(app core.App, actorID string) error {
	now := time.Now().UTC().UnixMilli()
	_, err := app.DB().NewQuery(`INSERT OR IGNORE INTO {{leafen_sso_connections}}
			([[id]], [[name]], [[revision]], [[created_by]], [[created_at]], [[updated_at]])
		VALUES ({:id}, 'Server', 1, {:actor}, {:now}, {:now})`).
		Bind(dbx.Params{"id": serverCompanyGroupsID, "actor": actorID, "now": now}).Execute()
	return err
}
