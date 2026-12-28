package app

import "ganigeorgiev.com/pocketbase/dbx"

// What a question about the server's sign-in is about, by name: which SSO
// connection, company group or domain an agent would delete or change. Its
// person was asked whether to "delete a company group" with the group's ID
// alone beside it. A connection's own administrators are told of theirs, as
// the page shows them to them.

const ssoConnectionAdministratorsOperation = "PUT /admin/sso/connections/{connectionId}/administrators"

func init() {
	for _, named := range []string{"ssoConnectionId", "companyGroupId", "domain", "groupId"} {
		mcpActionPathNamed[named] = true
	}
	mcpActionFieldAliases[ssoConnectionAdministratorsOperation] = map[string]string{
		"emails": "connectionAdministrators", "add": "connectionAdministratorsAdded", "remove": "connectionAdministratorsRemoved"}
	mcpActionFieldNames["connectionAdministrators"] = mcpWords{"관리자 모두", "All its administrators"}
	mcpActionFieldNames["connectionAdministratorsAdded"] = mcpWords{"추가할 관리자", "Administrators to add"}
	mcpActionFieldNames["connectionAdministratorsRemoved"] = mcpWords{"제외할 관리자", "Administrators to remove"}
}

// signInNamed names a connection, a company group or a domain for who runs
// the server or the connection it is under. A domain is its own name.
func (namer *mcpActionNamer) signInNamed(field, id string) (string, bool) {
	if field == "domain" {
		return id, true
	}
	return namer.remembered(field, id, func() (string, bool) {
		connection, query := id, `SELECT [[name]] FROM {{leafen_sso_connections}} WHERE [[id]] = {:id}`
		if field == "companyGroupId" {
			under, found := namer.column(`SELECT [[connection_id]] FROM {{leafen_company_groups}} WHERE [[id]] = {:id}`, id)
			if !found {
				return "", false
			}
			connection, query = under, `SELECT [[name]] FROM {{leafen_company_groups}} WHERE [[id]] = {:id}`
		}
		if !namer.admin && !namer.runsConnection(connection) {
			return "", false
		}
		return namer.column(query, id)
	})
}

func (namer *mcpActionNamer) runsConnection(connectionID string) bool {
	count := 0
	// dropped read: fails closed, as the namer's reads do.
	_, _ = queryRow(namer.app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_sso_connection_administrators}}
		WHERE [[connection_id]] = {:connection} AND [[user_id]] = {:person}`).
		Bind(dbx.Params{"connection": connectionID, "person": namer.personID}), &count)
	return count > 0
}
