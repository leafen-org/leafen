package app

import (
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The references of views', properties' and buttons' files
// (settings_file_references.go) go and move with their records by triggers,
// however a record goes — with its data source, its page's move or its
// workspace — and a file one lets go of waits for its cleanup, as one a page's
// versions let go of does. The records stored before had none: each file they
// name takes one where its uploader placed it, as far as that can be told
// (referenceSettingsFilesKept). The rest stays closed to all but its uploader,
// as it was, until someone who may give it writes the record again.

// settingsFileTriggers are the triggers, by name.
var settingsFileTriggers = func() map[string]string {
	triggers := map[string]string{
		"leafen_database_settings_files_DELETE": fileLetGoOfTriggerSQL("leafen_database_settings_files_DELETE",
			`OLD.[[owner_kind]] IN ('`+productFileReferenceOwnerDatabaseView+`', '`+productFileReferenceOwnerDatabaseProperty+`')`),
	}
	for table, kind := range settingsFileOwners {
		of := `[[workspace_id]] = OLD.[[workspace_id]] AND [[page_id]] = OLD.[[page_id]]
				AND [[owner_kind]] = '` + kind + `' AND [[owner_id]] = OLD.[[id]]`
		triggers[table+"_files_DELETE"] = `CREATE TRIGGER {{` + table + `_files_DELETE}} AFTER DELETE ON {{` + table + `}}
		BEGIN
			DELETE FROM {{leafen_file_references}} WHERE ` + of + `;
		END`
		triggers[table+"_files_UPDATE"] = `CREATE TRIGGER {{` + table + `_files_UPDATE}} AFTER UPDATE OF [[page_id]], [[workspace_id]] ON {{` + table + `}}
		WHEN NEW.[[page_id]] != OLD.[[page_id]] OR NEW.[[workspace_id]] != OLD.[[workspace_id]]
		BEGIN
			UPDATE OR REPLACE {{leafen_file_references}} SET [[workspace_id]] = NEW.[[workspace_id]], [[page_id]] = NEW.[[page_id]]
			WHERE ` + of + `;
		END`
	}
	return triggers
}()

func ensureNativeSettingsFileReferencesSchema(app core.App) error {
	names := make([]string, 0, len(settingsFileTriggers))
	for name := range settingsFileTriggers {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if _, err := app.DB().NewQuery(settingsFileTriggers[name]).Execute(); err != nil {
			return err
		}
	}
	return validateNativeSettingsFileReferencesSchema(app)
}

func validateNativeSettingsFileReferencesSchema(app core.App) error {
	for name := range settingsFileTriggers {
		var there int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'trigger' AND [[name]] = {:name}`).
			Bind(dbx.Params{"name": name}).Row(&there); err != nil {
			return err
		}
		if there != 1 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": the files of databases' settings don't go and move with them: " + name)
		}
	}
	return nil
}

// keptSettingsFile is a file a record stored before names where a file goes.
type keptSettingsFile struct {
	WorkspaceID, PageID, Kind, OwnerID, FileID string
}

// referenceSettingsFilesKept gives the files the records stored before name
// their references: a file of the page's own workspace whose uploader may
// change the page now, which no other page shows. A file several pages'
// records name was placed by its uploader on the pages they made; on any
// other it can't be told who named it.
func referenceSettingsFilesKept(app core.App) error {
	named, err := keptSettingsFiles(app)
	if err != nil || len(named) == 0 {
		return err
	}
	pages := map[string]map[string]struct{}{}
	for _, file := range named {
		if pages[file.FileID] == nil {
			pages[file.FileID] = map[string]struct{}{}
		}
		pages[file.FileID][file.PageID] = struct{}{}
	}
	judged := []keptSettingsFile{}
	for _, file := range named {
		uploader, placed := "", false
		found, err := queryRow(app.DB().NewQuery(`SELECT [[file]].[[created_by]],
				{:pages} = 1 OR [[page]].[[created_by]] = [[file]].[[created_by]]
			FROM {{leafen_files}} AS [[file]] JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = {:page}
			WHERE [[file]].[[id]] = {:file} AND [[file]].[[workspace]] = {:workspace} AND [[page]].[[workspace]] = {:workspace}
				AND [[file]].[[created_by]] != '' AND NOT EXISTS (SELECT 1 FROM {{leafen_file_references}} AS [[other]]
					WHERE [[other]].[[file_id]] = [[file]].[[id]] AND [[other]].[[page_id]] != [[page]].[[id]]
						AND [[other]].[[owner_kind]] != {:named})`).
			Bind(dbx.Params{"file": file.FileID, "page": file.PageID, "workspace": file.WorkspaceID, "pages": len(pages[file.FileID]),
				"named": productFileReferenceOwnerPageHistoryNamed}), &uploader, &placed)
		if err != nil {
			return err
		}
		if !found || !placed {
			continue
		}
		if whole, err := availableGraphFileRecords(app, file.WorkspaceID, []string{file.FileID}); err != nil {
			return err
		} else if len(whole) == 0 {
			continue
		}
		if _, err := authorizePageBody(app, uploader, file.PageID, permissionWorkspaceWrite); storageFailure(err) {
			return err
		} else if err != nil {
			continue
		}
		judged = append(judged, file)
	}
	for _, file := range judged {
		if err := insertProductFileReferences(app, file.WorkspaceID, file.PageID, file.Kind, file.OwnerID, "",
			graphFilesValue{{FileID: file.FileID}}); err != nil {
			return err
		}
	}
	return nil
}

// keptSettingsFiles are the files the stored records name where a file goes,
// those of the records whose text holds one of the workspace files' IDs.
func keptSettingsFiles(app core.App) ([]keptSettingsFile, error) {
	named := []keptSettingsFile{}
	for _, records := range []struct{ kind, query string }{
		{productFileReferenceOwnerDatabaseView, `SELECT [[id]], [[workspace_id]], [[page_id]], [[config]] FROM {{leafen_database_views}}`},
		{productFileReferenceOwnerDatabaseProperty, `SELECT [[id]], [[workspace_id]], [[page_id]], [[config]] FROM {{leafen_database_properties}}`},
		{productFileReferenceOwnerBlock, `SELECT [[block]].[[id]], [[page]].[[workspace]], [[block]].[[page_id]], [[block]].[[content]]
			FROM {{leafen_pages}} AS [[page]] CROSS JOIN {{leafen_blocks}} AS [[block]] INDEXED BY [[idx_leafen_blocks_search_projection]]
				ON [[block]].[[page_id]] = [[page]].[[id]] AND [[block]].[[type]] = '` + graphBlockTypeButton + `'`},
	} {
		if err := func() error {
			rows, err := app.DB().NewQuery(records.query).Rows()
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				file, text := keptSettingsFile{Kind: records.kind}, ""
				if err := rows.Scan(&file.OwnerID, &file.WorkspaceID, &file.PageID, &text); err != nil {
					return err
				}
				// Few name one: most texts end at the first look.
				if !strings.Contains(text, `"icon"`) && !strings.Contains(text, `"cover"`) && !strings.Contains(text, `"fileId"`) {
					continue
				}
				for _, file.FileID = range placedFileIDs(text) {
					named = append(named, file)
				}
			}
			return rows.Err()
		}(); err != nil {
			return nil, err
		}
	}
	return named, nil
}
