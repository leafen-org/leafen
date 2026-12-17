package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 963: a group's members in the order they went in. The organization
// settings list a group's members a window at a time in that order
// (organizationSettingsGroupPage); with no index holding it, each window
// read every member of the group and sorted them to keep fifty, so reading a
// group to its end read it once a window. These indexes hold a group's
// links by the time each went in — a company group's by its generation
// first, as a window reads the one in use — so a window reads its own
// members and stops.

var organizationGroupMemberOrderIndexes = []struct{ name, create string }{
	{"idx_leafen_organization_group_members_added", `CREATE INDEX IF NOT EXISTS [[idx_leafen_organization_group_members_added]]
		ON {{leafen_organization_group_members}} ([[group_id]], [[created_at]], [[organization_member_id]])`},
	{"idx_leafen_company_group_members_added", `CREATE INDEX IF NOT EXISTS [[idx_leafen_company_group_members_added]]
		ON {{leafen_company_group_members}} ([[group_id]], [[generation]], [[created_at]], [[user_id]])`},
}

func ensureNativeOrganizationGroupMemberOrderSchema(app core.App) error {
	for _, index := range organizationGroupMemberOrderIndexes {
		if _, err := app.DB().NewQuery(index.create).Execute(); err != nil {
			return err
		}
	}
	return validateNativeOrganizationGroupMemberOrderSchema(app)
}

func validateNativeOrganizationGroupMemberOrderSchema(app core.App) error {
	for _, index := range organizationGroupMemberOrderIndexes {
		var made int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[name]] = {:name}`).
			Bind(dbx.Params{"name": index.name}).Row(&made); err != nil {
			return err
		}
		if made != 1 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid)
		}
	}
	return nil
}
