package app

import (
	"context"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1066: a Sprints database made before its sprints started from a template
// has the "New sprint" template one made now has, named in its owner's
// language. Every sprint made there came with that body, whatever template
// was chosen; without this the next one would be an empty page. It is the
// default only where the database has none, after the templates its people
// made, which stay as they are, as do the sprints already made.

const nativeSprintDatabaseTemplatesChecksum = "227705c6d0524a5a0d9abfddc729858ad8c61c65ae945ebfd4b36be689b0b45b"

func giveSprintDatabasesTheirTemplate(app core.App) error {
	taskSourceIDs := []string{}
	if err := app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_sprints}} ORDER BY [[data_source_id]]`).
		Column(&taskSourceIDs); err != nil {
		return err
	}
	for _, taskSourceID := range taskSourceIDs {
		stored, found, err := loadDatabaseSprints(app, taskSourceID)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		templateID, last := derivedPageID("sprint-template", stored.SprintsDataSourceID), ""
		there := 0
		if err := app.DB().NewQuery(`
			SELECT (SELECT COUNT(*) FROM {{leafen_data_sources}} WHERE [[id]] = {:source})
					- (SELECT COUNT(*) FROM {{leafen_pages}} WHERE [[id]] = {:template}),
				(SELECT COALESCE(MAX([[position]]), '') FROM {{leafen_database_templates}} WHERE [[data_source_id]] = {:source})
		`).Bind(dbx.Params{"source": stored.SprintsDataSourceID, "template": templateID}).Row(&there, &last); err != nil {
			return err
		}
		if there != 1 {
			continue // The Sprints database is gone for good, or has it already.
		}
		chosen, err := databaseDefaultTemplateID(app, stored.SprintsDataSourceID)
		if err != nil {
			return err
		}
		if err := makeDatabaseSprintTemplate(context.Background(), app, stored, stored.Owner, last+"m", chosen == ""); err != nil {
			return err
		}
	}
	return nil
}

func validateSprintDatabaseTemplates(app core.App) error {
	for _, table := range []string{databaseSprintsTable, "leafen_database_templates"} {
		if !app.HasTable(table) {
			return errors.New("sprint databases' templates: the table " + table + " is missing")
		}
	}
	return nil
}
