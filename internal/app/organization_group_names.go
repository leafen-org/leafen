package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's groups are one list to the people who pick them — for a
// share, a role, a teamspace — whether made in its settings or a company
// group its members are on, so no two of them go by one name: either way in
// refuses a name another group of the organization already has, as each
// way's own unique index refuses one of its own kind. A name is compared as
// written, case and all: "Design" and "design" are two names.

// OrganizationGroupNameTaken says whether a group of the organization other
// than exceptID — made in its settings or a company group it uses — already
// has the name.
func OrganizationGroupNameTaken(app core.App, organizationID, name, exceptID string) (bool, error) {
	var taken bool
	name = strings.TrimSpace(name)
	err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_organization_groups}}
				WHERE [[organization_id]]={:organizationId} AND [[name]]={:name} AND [[id]]!={:exceptId})
			OR EXISTS (SELECT 1 FROM {{leafen_company_groups}} [[company]]
				WHERE [[company]].[[display_name]]={:name} AND [[company]].[[deleted_at]]=0 AND [[company]].[[id]]!={:exceptId}
					AND ` + organizationCompanyGroupSQL("[[company]].[[id]]", "{:organizationId}") + `)
	`).Bind(dbx.Params{"organizationId": organizationID, "exceptId": exceptID, "name": name}).Row(&taken)
	return taken, err
}
