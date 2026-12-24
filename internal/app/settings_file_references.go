package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A view's and a property's settings and a button's steps show pictures and
// files too: a form's cover and icon, a property's icon, what a button puts
// in. Whoever sees the record sees them, by a reference of the record's own as
// a page's cover has one: a view's to whoever may read its page and whoever
// its form opens to (form_picture_files.go), a property's to whoever reads its
// page and is shown the property, a button's to whoever reads the page it
// stands on, as its block's other files.
//
// The reference is made as the record is written, of the files its settings
// name where a file goes (workspace_file_names.go), and only by someone who
// may give the file (given_file_access.go), who is refused any other. Naming
// a file in a setting's words — an option's name, a filter's value — makes
// none, and a record naming one its writer couldn't open, kept from before it
// was asked, holds the file and opens it to nobody.
// Before, a form's pictures were opened by their name standing anywhere in a
// view's settings, and a property's and a button's opened to their uploader
// alone.
const (
	productFileReferenceOwnerDatabaseView     = "database_view"
	productFileReferenceOwnerDatabaseProperty = "database_property"
)

// settingsFileOwners are the tables whose settings name files, each with its
// references' owner.
var settingsFileOwners = map[string]string{
	"leafen_database_views":      productFileReferenceOwnerDatabaseView,
	"leafen_database_properties": productFileReferenceOwnerDatabaseProperty,
}

// placedFileIDs are the files a record's JSON names where a file goes, by
// their IDs or addresses. A word may look like an ID, so a caller asks for
// the files.
func placedFileIDs(text string) []string {
	record := map[string]any{}
	if text == "" || json.Unmarshal([]byte(text), &record) != nil {
		return nil
	}
	placed := []string{}
	mapWorkspaceFileNames(record, func(name workspaceFileName) (string, bool) {
		if fileID, managed := name.fileID(); managed && !slices.Contains(placed, fileID) {
			placed = append(placed, fileID)
		}
		return name.Text, true
	})
	return placed
}

// newlyPlacedFileIDs are the workspace's files a record's JSON names where a
// file goes and the stored one doesn't: a record written again with a file it
// names already gives nothing.
func newlyPlacedFileIDs(app core.App, workspaceID, text, stored string) ([]string, error) {
	placed := placedFileIDs(text)
	if len(placed) == 0 {
		return nil, nil
	}
	held := placedFileIDs(stored)
	placed = slices.DeleteFunc(placed, func(fileID string) bool { return slices.Contains(held, fileID) })
	if len(placed) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(placed)
	if err != nil {
		return nil, err
	}
	files := []string{}
	err = app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_files}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[workspace]] = {:workspace}`).
		Bind(dbx.Params{"ids": string(encoded), "workspace": workspaceID}).Column(&files)
	return files, err
}

// settingsGivenFileIDs are the files a write newly gives a view's or a
// property's settings (table and its id).
func settingsGivenFileIDs(app core.App, table, workspaceID, id string, config json.RawMessage) ([]string, error) {
	if len(placedFileIDs(string(config))) == 0 {
		return nil, nil
	}
	stored := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[config]] FROM {{`+table+`}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": id}), &stored); err != nil {
		return nil, err
	}
	return newlyPlacedFileIDs(app, workspaceID, string(config), stored)
}

// buttonGivenFileIDs are the files a write newly gives a button.
func buttonGivenFileIDs(app core.App, workspaceID string, block *graphBlock) ([]string, error) {
	if len(placedFileIDs(string(block.Content))) == 0 {
		return nil, nil
	}
	stored := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[content]] FROM {{leafen_blocks}} WHERE [[id]] = {:id} AND [[type]] = {:type}`).
		Bind(dbx.Params{"id": block.ID, "type": graphBlockTypeButton}), &stored); err != nil {
		return nil, err
	}
	return newlyPlacedFileIDs(app, workspaceID, string(block.Content), stored)
}

// recordFileWriter is who writes a record that may take references to the
// files it names; Stored says it brings in a record already stored, made from
// a template say, whoever its actor is.
type recordFileWriter struct {
	ActorID string
	Stored  bool
}

// recordTakesFiles are those of the files a record's write makes references
// to: whole in the workspace and the writer's to give, or another button's,
// view's or property's own that a stored record is made from, or one a copy
// under way brings.
func recordTakesFiles(app core.App, giver fileGiver, stored bool, fileIDs []string) ([]string, error) {
	if len(fileIDs) == 0 {
		return nil, nil
	}
	whole, err := availableGraphFileRecords(app, giver.WorkspaceID, fileIDs)
	if err != nil {
		return nil, err
	}
	taken := []string{}
	for _, fileID := range fileIDs {
		takes := false
		if _, there := whole[fileID]; !there {
			takes, err = fileComesWithCopy(app, giver.WorkspaceID, fileID)
		} else if giver.PrincipalID != "" {
			takes, err = mayGiveFile(app, giver, fileID)
		}
		if err == nil && !takes && stored {
			takes, err = recordOwnsFile(app, giver.WorkspaceID, fileID)
		}
		if err != nil {
			return nil, err
		}
		if takes {
			taken = append(taken, fileID)
		}
	}
	return taken, nil
}

// fileComesWithCopy is whether a copy under way brings the file into the
// workspace: what the copy writes names it before it is there.
func fileComesWithCopy(app core.App, workspaceID, fileID string) (bool, error) {
	comes := 0
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_page_duplication_jobs}} AS [[copy]]
			CROSS JOIN {{leafen_page_duplication_files}} AS [[copied]] ON [[copied]].[[job_id]] = [[copy]].[[job_id]]
			WHERE [[copy]].[[workspace_id]] = {:workspace} AND [[copy]].[[phase]] IN ('discovering', 'copying', 'publishing')
				AND [[copied]].[[target_file_id]] = {:file})
		OR EXISTS (SELECT 1 FROM {{leafen_block_move_jobs}} AS [[copy]]
			CROSS JOIN {{leafen_block_copy_files}} AS [[copied]] ON [[copied]].[[job_id]] = [[copy]].[[job_id]]
			WHERE [[copy]].[[workspace_id]] = {:workspace} AND [[copy]].[[phase]] IN ('discovering', 'moving')
				AND [[copied]].[[target_file_id]] = {:file})`).
		Bind(dbx.Params{"file": fileID, "workspace": workspaceID}).Row(&comes)
	return comes == 1, err
}

// recordOwnsFile is whether a view, a property or a button of the workspace
// has a reference to the file, made by someone who might give it.
func recordOwnsFile(app core.App, workspaceID, fileID string) (bool, error) {
	owns := 0
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_file_references}} AS [[reference]]
		WHERE [[reference]].[[file_id]] = {:file} AND +[[reference]].[[workspace_id]] = {:workspace}
			AND ([[reference]].[[owner_kind]] IN ({:view}, {:property}) OR [[reference]].[[owner_kind]] = {:block} AND EXISTS (
				SELECT 1 FROM {{leafen_blocks}} AS [[button]] WHERE [[button]].[[id]] = [[reference]].[[owner_id]]
					AND [[button]].[[type]] = {:button})))`).
		Bind(dbx.Params{"file": fileID, "workspace": workspaceID, "view": productFileReferenceOwnerDatabaseView,
			"property": productFileReferenceOwnerDatabaseProperty, "block": productFileReferenceOwnerBlock,
			"button": graphBlockTypeButton}).Row(&owns)
	return owns == 1, err
}

// placeSettingsFiles fits a view's or a property's references to the files
// its settings name where a file goes: one no longer named is let go of, as a
// cover changed is, and one named now takes its reference from someone who
// may give it.
func placeSettingsFiles(app core.App, giver fileGiver, kind, ownerID, before, after string) error {
	had, has := placedFileIDs(before), placedFileIDs(after)
	if len(had)+len(has) == 0 {
		return nil
	}
	held, err := settingsHeldFiles(app, giver.WorkspaceID, giver.PageID, kind, ownerID)
	if err != nil {
		return err
	}
	gone := slices.DeleteFunc(slices.Clone(held), func(fileID string) bool { return slices.Contains(has, fileID) })
	if err := letGoOfSettingsFiles(app, giver.WorkspaceID, giver.PageID, kind, ownerID, gone); err != nil {
		return err
	}
	given, err := recordTakesFiles(app, giver, false, slices.DeleteFunc(has, func(fileID string) bool { return slices.Contains(held, fileID) }))
	if err != nil || len(given) == 0 {
		return err
	}
	files := make(graphFilesValue, len(given))
	for index, fileID := range given {
		files[index] = graphFileValueItem{FileID: fileID}
	}
	return insertProductFileReferences(app, giver.WorkspaceID, giver.PageID, kind, ownerID, "", files)
}

// settingsHeldFiles are the files a view or a property has references to.
func settingsHeldFiles(app core.App, workspaceID, pageID, kind, ownerID string) ([]string, error) {
	held := []string{}
	err := app.DB().NewQuery(`SELECT [[file_id]] FROM {{leafen_file_references}}
		WHERE [[workspace_id]] = {:workspace} AND [[page_id]] = {:page} AND [[owner_kind]] = {:kind} AND [[owner_id]] = {:owner}
		ORDER BY [[file_id]]`).
		Bind(dbx.Params{"workspace": workspaceID, "page": pageID, "kind": kind, "owner": ownerID}).Column(&held)
	return held, err
}

// letGoOfSettingsFiles takes back a view's or a property's references to the
// files, as its settings drop them or it is deleted.
func letGoOfSettingsFiles(app core.App, workspaceID, pageID, kind, ownerID string, fileIDs []string) error {
	if len(fileIDs) == 0 {
		return nil
	}
	encoded, err := json.Marshal(fileIDs)
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_file_references}}
		WHERE [[workspace_id]] = {:workspace} AND [[page_id]] = {:page} AND [[owner_kind]] = {:kind} AND [[owner_id]] = {:owner}
			AND [[file_id]] IN (SELECT [[value]] FROM json_each({:files}))`).
		Bind(dbx.Params{"workspace": workspaceID, "page": pageID, "kind": kind, "owner": ownerID, "files": string(encoded)}).
		Execute(); err != nil {
		return err
	}
	if err := noteReleasedFiles(app, pageID, fileIDs...); err != nil {
		return err
	}
	return reconcileProductFileReferenceLifecycle(app, workspaceID, fileIDs)
}

// letGoOfRecordFiles is letGoOfSettingsFiles of all a view or a property has,
// before it is deleted.
func letGoOfRecordFiles(app core.App, workspaceID, pageID, kind, ownerID string) error {
	held, err := settingsHeldFiles(app, workspaceID, pageID, kind, ownerID)
	if err != nil {
		return err
	}
	return letGoOfSettingsFiles(app, workspaceID, pageID, kind, ownerID, held)
}

// letGoOfDataSourceRecordFiles is letGoOfRecordFiles for every view and
// property of a data source, before they are deleted.
func letGoOfDataSourceRecordFiles(app core.App, workspaceID, pageID, sourceID string) error {
	for table, kind := range settingsFileOwners {
		owners := []string{}
		if err := app.DB().NewQuery(`SELECT DISTINCT [[owner_id]] FROM {{leafen_file_references}}
			WHERE [[workspace_id]] = {:workspace} AND [[page_id]] = {:page} AND [[owner_kind]] = {:kind}
				AND [[owner_id]] IN (SELECT [[id]] FROM {{` + table + `}} WHERE [[page_id]] = {:page} AND [[data_source_id]] = {:source})`).
			Bind(dbx.Params{"workspace": workspaceID, "page": pageID, "kind": kind, "source": sourceID}).Column(&owners); err != nil {
			return err
		}
		for _, ownerID := range owners {
			if err := letGoOfRecordFiles(app, workspaceID, pageID, kind, ownerID); err != nil {
				return err
			}
		}
	}
	return nil
}

// buttonTakenFiles are the files a button's block references as it is
// written: those it did before (held) and those its writer gives it.
func buttonTakenFiles(app core.App, giver fileGiver, stored bool, content json.RawMessage, held []string) ([]string, error) {
	placed := placedFileIDs(string(content))
	kept := slices.DeleteFunc(slices.Clone(placed), func(fileID string) bool { return !slices.Contains(held, fileID) })
	taken, err := recordTakesFiles(app, giver, stored, slices.DeleteFunc(placed, func(fileID string) bool { return slices.Contains(kept, fileID) }))
	return append(kept, taken...), err
}

// recordPropertyShown is whether the reader is shown the property a reference
// is of: one its access rules hide keeps its icon and what its button puts in
// to those who see it.
func recordPropertyShown(app core.App, principalID, propertyID string) (bool, error) {
	sourceID := ""
	if found, err := queryRow(app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": propertyID}), &sourceID); err != nil || !found {
		return false, err
	}
	reader, err := newDatabasePropertyAccessReader(app, principalID, []string{sourceID})
	if err != nil || reader == nil {
		return err == nil, err
	}
	return reader.propertyShown(sourceID, propertyID)
}

// databaseViewSourceShown is whether a view's data source is out of the trash.
func databaseViewSourceShown(app core.App, viewID string) (bool, error) {
	shown := 0
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_views}} AS [[view]]
		WHERE [[view]].[[id]] = {:id} AND ` + databaseSourceShownSQL("[[view]].[[data_source_id]]") + `)`).
		Bind(dbx.Params{"id": viewID}).Row(&shown)
	return shown == 1, err
}

// databaseShowsView is whether a view is one of a database's, by its block.
func databaseShowsView(app core.App, containerID, viewID string) (bool, error) {
	shows := 0
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_container_views}}
		WHERE [[container_id]] = {:container} AND [[view_id]] = {:view})`).
		Bind(dbx.Params{"container": containerID, "view": viewID}).Row(&shows)
	return shows == 1, err
}
