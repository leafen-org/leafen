package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1082 keeps, with a person of a directory, how the directory says they are
// reached (organization/enterprise_scim_contact.go): their work and mobile
// phones, what it calls the address they log in with, another address of
// theirs and what it calls that; and what kind of employee they are.

// ssoPeopleContactColumns are the columns migration 1082 adds to leafen_sso_people.
var ssoPeopleContactColumns = []string{"user_type", "work_phone", "mobile_phone", "email_type", "alternate_email", "alternate_email_type"}

const nativeSCIMPeopleContactChecksum = "c1e57eb13802f55e50b153981753be013b46709984f455b2e4d2b07d3a07e780"

func ensureNativeSCIMPeopleContactSchema(app core.App) error {
	for _, column := range ssoPeopleContactColumns {
		if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_sso_people}} ADD COLUMN [[` + column + `]]
			TEXT NOT NULL DEFAULT '' CHECK (length([[` + column + `]]) <= 1024)`).Execute(); err != nil {
			return err
		}
	}
	return validateNativeSCIMPeopleContactSchema(app)
}

func validateNativeSCIMPeopleContactSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_sso_people')
		WHERE [[name]] IN ('user_type', 'work_phone', 'mobile_phone', 'email_type', 'alternate_email', 'alternate_email_type')
		AND [[notnull]] = 1 AND [[dflt_value]] = ''''''`).Row(&columns); err != nil {
		return err
	}
	if columns != len(ssoPeopleContactColumns) {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
