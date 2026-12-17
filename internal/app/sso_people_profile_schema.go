package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person's place in the company, as their directory sends it over SCIM
// (organization/enterprise_scim_profile.go): the core User's title and the
// enterprise extension's employee number, cost center, organization,
// division, department and manager, kept with the person of the connection.

// ssoPeopleProfileColumns are the columns migration 972 adds to leafen_sso_people.
var ssoPeopleProfileColumns = []string{"title", "department", "division", "organization", "cost_center", "employee_number", "manager_id"}

func ensureNativeSCIMEnterpriseProfileSchema(app core.App) error {
	for _, column := range ssoPeopleProfileColumns {
		if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_sso_people}} ADD COLUMN [[` + column + `]]
			TEXT NOT NULL DEFAULT '' CHECK (length([[` + column + `]]) <= 1024)`).Execute(); err != nil {
			return err
		}
	}
	return validateNativeSCIMEnterpriseProfileSchema(app)
}

func validateNativeSCIMEnterpriseProfileSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_sso_people')
		WHERE [[name]] IN ('title', 'department', 'division', 'organization', 'cost_center', 'employee_number', 'manager_id')
		AND [[notnull]] = 1 AND [[dflt_value]] = ''''''`).Row(&columns); err != nil {
		return err
	}
	if columns != len(ssoPeopleProfileColumns) {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
