package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database template's uploaded icon is held by its template page, as a
// page's icon is (database_template_icon.go), so whoever reads the template
// reads it. Triggers on the template pages keep the reference, so every write
// of a template — made, edited, duplicated, copied or imported — keeps it;
// the migration references those stored already.

// databaseTemplateIconReferenceSQL inserts the reference of a template page's
// uploaded icon: the page's columns named by source, read from from ("" in a
// trigger, the pages for those stored).
func databaseTemplateIconReferenceSQL(source, from string) string {
	return `INSERT OR IGNORE INTO {{leafen_file_references}}
		([[workspace_id]],[[page_id]],[[owner_kind]],[[owner_id]],[[property_id]],[[file_id]])
	SELECT ` + source + `[[workspace]], ` + source + `[[id]], '` + productFileReferenceOwnerPageIcon + `', ` + source + `[[id]], '',
		{{leafen_files}}.[[id]]
	FROM ` + from + `{{leafen_files}}
	WHERE ` + source + `[[database_template]] AND ` + source + `[[icon_type]] = '` + graphDataSourceIconImage + `'
		AND {{leafen_files}}.[[id]] = ` + productFilePresentationSQL(source+"[[icon]]") + `
		AND {{leafen_files}}.[[workspace]] = ` + source + `[[workspace]]`
}

// databaseTemplateIconCleanupSQL takes back the scheduled deletion of the
// file a trigger just referenced.
const databaseTemplateIconCleanupSQL = `DELETE FROM {{leafen_file_reference_cleanups}}
	WHERE [[status]] = 'pending' AND [[file_id]] IN (SELECT [[file_id]] FROM {{leafen_file_references}}
		WHERE [[workspace_id]] = NEW.[[workspace]] AND [[page_id]] = NEW.[[id]]
			AND [[owner_kind]] = '` + productFileReferenceOwnerPageIcon + `')`

var databaseTemplateIconReferenceTriggers = []string{
	"leafen_database_template_icon_file_references_INSERT",
	"leafen_database_template_icon_file_references_UPDATE",
}

// ensureDatabaseTemplateIconReferences keeps the uploaded icons of database
// templates referenced.
func ensureDatabaseTemplateIconReferences(app core.App) error {
	for _, statement := range []string{
		`CREATE TRIGGER IF NOT EXISTS {{leafen_database_template_icon_file_references_INSERT}}
		AFTER INSERT ON {{leafen_pages}} WHEN NEW.[[database_template]]
		BEGIN ` + databaseTemplateIconReferenceSQL("NEW.", "") + `; ` + databaseTemplateIconCleanupSQL + `; END`,
		`CREATE TRIGGER IF NOT EXISTS {{leafen_database_template_icon_file_references_UPDATE}}
		AFTER UPDATE OF [[icon]], [[icon_type]] ON {{leafen_pages}}
		WHEN NEW.[[database_template]] AND (NEW.[[icon]] IS NOT OLD.[[icon]] OR NEW.[[icon_type]] IS NOT OLD.[[icon_type]])
		BEGIN DELETE FROM {{leafen_file_references}}
			WHERE [[workspace_id]] = NEW.[[workspace]] AND [[page_id]] = NEW.[[id]]
				AND [[owner_kind]] = '` + productFileReferenceOwnerPageIcon + `'; ` +
			databaseTemplateIconReferenceSQL("NEW.", "") + `; ` + databaseTemplateIconCleanupSQL + `; END`,
		databaseTemplateIconReferenceSQL("{{leafen_pages}}.",
			"{{leafen_database_templates}} CROSS JOIN {{leafen_pages}} ON {{leafen_pages}}.[[id]] = {{leafen_database_templates}}.[[id]] CROSS JOIN "),
		`DELETE FROM {{leafen_file_reference_cleanups}} WHERE [[status]] = 'pending' AND EXISTS (
			SELECT 1 FROM {{leafen_file_references}} [[reference]]
			JOIN {{leafen_database_templates}} [[template]] ON [[template]].[[id]] = [[reference]].[[page_id]]
			WHERE [[reference]].[[file_id]] = {{leafen_file_reference_cleanups}}.[[file_id]]
				AND [[reference]].[[owner_kind]] = '` + productFileReferenceOwnerPageIcon + `')`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return nil
}

func validateDatabaseTemplateIconReferences(app core.App) error {
	for _, name := range databaseTemplateIconReferenceTriggers {
		found := 0
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'trigger'
			AND [[name]] = '` + name + `'`).Row(&found); err != nil {
			return err
		}
		if found != 1 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid)
		}
	}
	return nil
}

// keptTemplatePageIcon is the uploaded icon a template page holds, for a write
// of the page's files that names no icon of it — a change of a template's
// cover alone: none for another page, or an icon that isn't a whole file of
// the workspace.
func keptTemplatePageIcon(app core.App, workspaceID, pageID string) (string, string, error) {
	var icon string
	err := app.DB().NewQuery(`SELECT [[icon]] FROM {{leafen_pages}}
		WHERE [[id]] = {:page} AND [[workspace]] = {:workspace} AND [[database_template]] AND [[icon_type]] = {:image}`).
		Bind(dbx.Params{"page": pageID, "workspace": workspaceID, "image": graphDataSourceIconImage}).Row(&icon)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	fileID, managed := productFilePresentationID(icon)
	if !managed {
		return "", "", nil
	}
	files, err := availableGraphFileRecords(app, workspaceID, []string{fileID})
	if err != nil {
		return "", "", err
	}
	if _, whole := files[fileID]; !whole {
		return "", "", nil
	}
	return icon, graphDataSourceIconImage, nil
}

// letGoTemplateIconFile gives the file a template's icon showed before a
// change the wait any file a page lets go of gets.
func letGoTemplateIconFile(app core.App, workspaceID, templateID, before, after string) error {
	fileID, managed := productFilePresentationID(before)
	if now, _ := productFilePresentationID(after); !managed || now == fileID {
		return nil
	}
	var kept int
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_files}}
		WHERE [[id]] = {:id} AND [[workspace]] = {:workspace})`).
		Bind(dbx.Params{"id": fileID, "workspace": workspaceID}).Row(&kept); err != nil || kept != 1 {
		return err
	}
	if err := noteReleasedFiles(app, templateID, fileID); err != nil {
		return err
	}
	return reconcileProductFileReferenceLifecycle(app, workspaceID, []string{fileID})
}
