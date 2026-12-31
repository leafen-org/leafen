package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a run keeps for its report, as an answer gives it to the person whose
// migration it is.

// tellNotionMigrationRunReport leaves of a run's report, read to be told, what
// hearing may hear: the check's differences, the properties the plan moved
// aside with their values, and the places it wrote over or saw renamed.
func tellNotionMigrationRunReport(hearing *notionMigrationHearing, stored storedNotionMigration, report *notionMigrationRunReport) error {
	if report.Verify != nil && len(report.Verify.Remaining) > 0 {
		verify := report.Verify.toldTo(hearing)
		report.Verify = &verify
	}
	if len(report.Reported) > 0 {
		reported, err := notionMigrationReportedTold(hearing, stored, report.Reported)
		if err != nil {
			return err
		}
		report.Reported = reported
	}
	if report.Overwritten != nil {
		told := notionMigrationOverwritten{Count: report.Overwritten.Count, Places: []notionMigrationOverwrittenPlace{}}
		for _, place := range report.Overwritten.Places {
			if place.Column == "" && hearing.page(place.PageID) || place.Column != "" && hearing.cell(place.PageID, place.PropertyID) {
				told.Places = append(told.Places, place)
			}
		}
		report.Overwritten = &told
	}
	if len(report.Renamed) > 0 {
		report.Renamed = slices.DeleteFunc(slices.Clone(report.Renamed), func(page notionMigrationRenamedPage) bool {
			return !hearing.page(page.PageID) || !hearing.page(page.NewPageID)
		})
	}
	return hearing.err
}

// notionMigrationReportedTold are the properties a plan moved aside as they
// are told: one kept from those who hear it stands without its values, and
// without its name where that is kept from them too; a row's value is left
// out where the row is closed to them.
func notionMigrationReportedTold(
	hearing *notionMigrationHearing, stored storedNotionMigration, reported []notionMigrationReportedProperty,
) ([]notionMigrationReportedProperty, error) {
	told := make([]notionMigrationReportedProperty, 0, len(reported))
	for _, property := range reported {
		here, err := notionMigrationHere(hearing.app, stored.ImportJobID, stored.ID, notionPropertySourceID(property.DatabaseID, property.PropertyID), "property")
		if err != nil {
			return nil, err
		}
		source := hearing.propertySource(here)
		name, values := hearing.property(here)
		if source == "" {
			// Deleted for good, with its rules: as it last was, but to who
			// manages its database. What the run kept of it may be all there is.
			open := !property.Closed
			if !open && !hearing.onReport {
				if open, err = notionMigrationManagesHere(hearing, stored, property.DatabaseID); err != nil {
					return nil, err
				}
			}
			name, values = open, open
		}
		property.Closed = !values
		if !name {
			property.Name = ""
		}
		switch {
		case !values:
			property.Values = []notionMigrationReportedValue{}
		case source != "" && !hearing.sourceRows(source):
			rowIDs := make([]string, 0, len(property.Values))
			for _, value := range property.Values {
				rowIDs = append(rowIDs, value.RowID)
			}
			hearing.expect(rowIDs)
			property.Values = slices.DeleteFunc(slices.Clone(property.Values), func(value notionMigrationReportedValue) bool {
				return value.RowID != "" && !hearing.page(value.RowID)
			})
		}
		told = append(told, property)
	}
	return told, hearing.err
}

// notionMigrationManagesHere is whether the person has full access to the
// database a staged one became, whose every property is theirs to see.
func notionMigrationManagesHere(hearing *notionMigrationHearing, stored storedNotionMigration, databaseID string) (bool, error) {
	here, err := notionMigrationHere(hearing.app, stored.ImportJobID, stored.ID, databaseID, "data_source")
	if err != nil || here == "" {
		return false, err
	}
	role, err := databaseSourceRoleOf(hearing.app, hearing.readerID, here)
	return role.Role >= pageAccessRoleFullAccess, err
}

// notionMigrationHere is what a staged thing became: by the run's own
// mapping, or by what the migration keeps once that is let go.
func notionMigrationHere(app core.App, jobID, migrationID, sourceID, kind string) (string, error) {
	here := ""
	_, err := queryRow(app.DB().NewQuery(`
		SELECT [[native_id]] FROM (
			SELECT [[native_id]], 0 AS [[later]] FROM {{leafen_notion_import_mappings}}
				WHERE [[job_id]]={:jobId} AND [[source_id]]={:sourceId} AND [[kind]]={:kind}
			UNION ALL
			SELECT [[native_id]], 1 FROM {{leafen_notion_migration_ledger}}
				WHERE [[migration_id]]={:migrationId} AND [[source_id]]={:sourceId} AND [[kind]]={:kind})
		ORDER BY [[later]] LIMIT 1
	`).Bind(dbx.Params{"jobId": jobID, "migrationId": migrationID, "sourceId": sourceID, "kind": kind}), &here)
	return here, err
}
