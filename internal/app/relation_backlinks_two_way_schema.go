package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A relation's cells hold its pages as their backlinks while it relates one
// way (relationTwoWaySQL), and that is all a property's own change decides of
// its cells' backlinks: a cell's words hold theirs whatever its property, and
// a property whose type changes to or from a relation has each of its cells
// written again by its conversion, a turn of cells at a time, each cell's
// write reading its backlinks again (leafen_page_backlinks_cell_update). So a
// relation turned two-way or one-way reads its relation cells' backlinks
// again, and no other change of a property reads any. Until this migration
// every change of a relation's type or pair read every cell's backlinks of
// the property again, in the change's one write: of 20,000 cells, a third of
// a second that held everyone's saving.

const (
	nativeRelationBacklinksTwoWayVersion = 1018
	nativeRelationBacklinksTwoWayName    = "native_relation_backlinks_two_way"
	relationPropertyBacklinksTrigger     = "leafen_page_backlinks_relation_property"
)

// relationPropertyBacklinksStatements remake the trigger that reads a
// relation's cells' backlinks again as it turns two-way or one-way.
func relationPropertyBacklinksStatements() []string {
	cells := `[[cell]].[[owner]] = NEW.[[owner]] AND [[cell]].[[page_id]] = NEW.[[page_id]] AND [[cell]].[[property_id]] = NEW.[[id]]`
	return []string{
		`DROP TRIGGER IF EXISTS [[` + relationPropertyBacklinksTrigger + `]]`,
		`CREATE TRIGGER [[` + relationPropertyBacklinksTrigger + `]]
		AFTER UPDATE OF [[type]], [[config]] ON {{leafen_database_properties}}
		WHEN OLD.[[type]] = 'relation' AND NEW.[[type]] = 'relation'
			AND ` + relationTwoWaySQL("OLD") + ` IS NOT ` + relationTwoWaySQL("NEW") + ` BEGIN
			DELETE FROM {{leafen_block_page_references}} WHERE [[block_id]] IN (
				SELECT ` + pageFieldCellKeySQL("[[cell]]") + ` FROM {{leafen_database_row_values}} [[cell]]
				WHERE ` + cells + ` AND [[cell]].[[type]] = 'relation');` +
			pageFieldReferencesSQL(relationCellTargetsSQL("[[cell]]", "{{leafen_database_row_values}} [[cell]], ", cells)) + `
		END`,
	}
}

func ensureNativeRelationBacklinksTwoWaySchema(app core.App) error {
	for _, statement := range relationPropertyBacklinksStatements() {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeRelationBacklinksTwoWaySchema(app)
}

// validateNativeRelationBacklinksTwoWaySchema says the trigger is there, for
// a relation staying one, and reads no cell's words.
func validateNativeRelationBacklinksTwoWaySchema(app core.App) error {
	held := ""
	if err := app.DB().NewQuery(`SELECT [[sql]] FROM [[sqlite_master]] WHERE [[type]] = 'trigger' AND [[name]] = '` +
		relationPropertyBacklinksTrigger + `'`).Row(&held); err != nil {
		return err
	}
	if !strings.Contains(held, "WHEN OLD.`type` = 'relation' AND NEW.`type` = 'relation'") || strings.Contains(held, "`spans`") {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
