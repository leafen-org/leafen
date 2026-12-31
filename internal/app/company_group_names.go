package app

// What a company group is called. A connection keeps each name once, but two
// connections, or one and the server's own groups, may each have a group of
// the same name, and people of both may be in one organization: a list, a
// share and an agent's question then named two groups alike, and nobody could
// tell which was which (2026-12-31). Where that is so, and only there, a
// group is called by its name and its connection's, "Sales (Okta)"; the
// server's own groups, which come through no connection, keep their name.
//
// It is so among the groups the reader has, not the server's: an
// organization with one of the two sees it by its name alone, and learns
// nothing of a group another company has.

// companyGroupCalledSQL is what the company group of an alias's row is called
// among the groups a condition on a group's ID is true of. Names are compared
// as written, as a connection's own are; each other connection is looked up
// by the index of its groups' names — the join is CROSS for that: read from
// the groups first, a list of two thousand took forty times as long —, and
// the condition asked only of a group that has the same one.
func companyGroupCalledSQL(group string, among func(id string) string) string {
	return `(` + group + `.[[display_name]] || CASE WHEN ` + ssoConnectionRowSQL(group+`.[[connection_id]]`) + ` AND EXISTS (
			SELECT 1 FROM {{leafen_sso_connections}} [[alike_through]]
			CROSS JOIN {{leafen_company_groups}} [[alike]] ON [[alike]].[[connection_id]] = [[alike_through]].[[id]]
				AND [[alike]].[[display_name]] = ` + group + `.[[display_name]] AND [[alike]].[[deleted_at]] = 0
			WHERE [[alike_through]].[[id]] != ` + group + `.[[connection_id]] AND ` + among(`[[alike]].[[id]]`) + `)
		THEN ' (' || (SELECT trim([[come_through]].[[name]]) FROM {{leafen_sso_connections}} [[come_through]]
			WHERE [[come_through]].[[id]] = ` + group + `.[[connection_id]]) || ')' ELSE '' END)`
}

// everyCompanyGroup is its condition for all of the server's.
func everyCompanyGroup(string) string { return `1` }

// companyGroupCalledInOrganizationSQL is that for the groups of an
// organization (organizationCompanyGroupSQL).
func companyGroupCalledInOrganizationSQL(group, organization string) string {
	return companyGroupCalledSQL(group, func(id string) string { return organizationCompanyGroupSQL(id, organization) })
}

// companyGroupCalledInWorkspaceSQL is that for the groups of a workspace
// (workspaceCompanyGroupSQL).
func companyGroupCalledInWorkspaceSQL(group, workspace string) string {
	return companyGroupCalledSQL(group, func(id string) string { return workspaceCompanyGroupSQL(workspace, id) })
}
