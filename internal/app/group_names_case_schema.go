package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 950: a group's name is told apart from another's by its letters as they
// are written, case and all — "Design" and "design" are two names, the same
// name twice is still refused — for an organization's settings groups and a
// workspace's groups alike, as the company groups are from their first
// migration (sso_connections_groups_schema.go). Their unique indexes keyed
// the lowercase name; each now keys the name itself. The lowercase name
// stays, for the lists' order. No two groups held the same name before,
// since the lowercase one was stricter, so the new indexes go in as they are.

const (
	nativeGroupNamesCaseVersion = 950
	nativeGroupNamesCaseName    = "native_group_names_case"
)

var groupNamesCaseIndexes = []struct{ retired, made, create string }{
	{"idx_leafen_permission_groups_active_name", "idx_leafen_permission_groups_active_written_name",
		`CREATE UNIQUE INDEX [[idx_leafen_permission_groups_active_written_name]]
			ON {{leafen_workspace_permission_groups}} ([[workspace_id]], [[name]]) WHERE [[deleted_at]] IS NULL`},
	{"idx_leafen_organization_groups_name", "idx_leafen_organization_groups_written_name",
		`CREATE UNIQUE INDEX [[idx_leafen_organization_groups_written_name]]
			ON {{leafen_organization_groups}} ([[organization_id]], [[name]])`},
}

func ensureNativeGroupNamesCaseSchema(app core.App) error {
	for _, index := range groupNamesCaseIndexes {
		if _, err := app.DB().NewQuery(`DROP INDEX IF EXISTS [[` + index.retired + `]]`).Execute(); err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(index.create).Execute(); err != nil {
			return err
		}
	}
	return validateNativeGroupNamesCaseSchema(app)
}

func validateNativeGroupNamesCaseSchema(app core.App) error {
	for _, index := range groupNamesCaseIndexes {
		var made, retired int
		if err := app.DB().NewQuery(`SELECT
				(SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[name]] = {:made}),
				(SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[name]] = {:retired})`).
			Bind(dbx.Params{"made": index.made, "retired": index.retired}).Row(&made, &retired); err != nil {
			return err
		}
		if made != 1 || retired != 0 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid)
		}
	}
	return nil
}
