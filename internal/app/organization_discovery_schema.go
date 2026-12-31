package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	organizationDiscoveryExportsTable = "leafen_organization_discovery_exports"
	organizationDiscoveryChunksTable  = "leafen_organization_discovery_export_chunks"
	organizationDiscoveryFoundTable   = "leafen_organization_discovery_found"
)

const (
	OrganizationDiscoveryExtentPage  = organizationDiscoveryExtentPage
	OrganizationDiscoveryExtentMatch = organizationDiscoveryExtentMatch
)

// Migration 1068 adds the pages a content search found, by its export, which
// then takes each of them whole (organization/organization_discovery_extent.go).
// They are there while the export is being made and go when it ends.

func ensureNativeOrganizationDiscoveryFoundSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`CREATE TABLE {{leafen_organization_discovery_found}} (
		[[export_id]] TEXT NOT NULL,
		[[page_id]] TEXT NOT NULL,
		PRIMARY KEY ([[export_id]], [[page_id]])
	) WITHOUT ROWID`).Execute(); err != nil {
		return err
	}
	return validateNativeOrganizationDiscoveryFoundSchema(app)
}

func validateNativeOrganizationDiscoveryFoundSchema(app core.App) error {
	var keys int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_organization_discovery_found')
		WHERE [[pk]] > 0 AND [[notnull]] = 1`).Row(&keys); err != nil {
		return err
	}
	if keys != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
