package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A file only a record's text names, a form's cover, moves to another
// workspace with the page of that record as the page's own cover does, and one
// a record staying behind names stays with it
// (product_files_named_in_records.go). Before, a moved page's form left its
// cover behind, where nothing named it any longer.

// takePageWorkspaceMoveNamedFiles adds to a move's items the files its pages'
// records name and nothing staying holds, and leaves out those a record
// staying names; params are the plan's.
func takePageWorkspaceMoveNamedFiles(app core.App, params dbx.Params) error {
	moving, err := pageWorkspaceMoveNamedFileIDs(app, params, "IN")
	if err != nil {
		return err
	}
	staying, err := pageWorkspaceMoveNamedFileIDs(app, params, "NOT IN")
	if err != nil {
		return err
	}
	encodedStaying, err := json.Marshal(staying)
	if err != nil {
		return err
	}
	bound := dbx.Params{"stayingFiles": string(encodedStaying)}
	for key, value := range params {
		bound[key] = value
	}
	moving = slices.DeleteFunc(moving, func(fileID string) bool { return slices.Contains(staying, fileID) })
	encodedMoving, err := json.Marshal(moving)
	if err != nil {
		return err
	}
	bound["movingFiles"] = string(encodedMoving)
	keptStaying := " AND [[kept_property]].[[id]] NOT IN " + pageWorkspaceMoveInBundle(pageWorkspaceMoveItemProperty)
	for _, statement := range []string{`
		INSERT OR IGNORE INTO {{leafen_page_workspace_move_items}} ([[job_id]], [[kind]], [[item_id]])
		SELECT {:jobId}, 'file', [[file]].[[id]] FROM {{leafen_files}} AS [[file]]
		WHERE [[file]].[[id]] IN (SELECT [[value]] FROM json_each({:movingFiles})) AND [[file]].[[workspace]] = {:workspaceId}
			AND NOT EXISTS (
				SELECT 1 FROM {{leafen_file_references}} AS [[other]]
				WHERE [[other]].[[file_id]] = [[file]].[[id]] AND [[other]].[[owner_kind]] != '` + productFileReferenceOwnerPageHistoryNamed + `'
					AND [[other]].[[page_id]] NOT IN ` + pageWorkspaceMoveInBundle(pageWorkspaceMoveItemPage) + `)
			AND NOT EXISTS (SELECT 1 FROM {{leafen_custom_emojis}} AS [[emoji]] WHERE [[emoji]].[[file_id]] = [[file]].[[id]])
			AND NOT ` + fileHeldWithoutReferenceSQL("{:workspaceId}", "[[file]].[[id]]") + `
			AND NOT ` + databaseRowKeptFileSQL("[[file]].[[id]]", "{:workspaceId}", keptStaying), `
		DELETE FROM {{leafen_page_workspace_move_items}} WHERE [[job_id]] = {:jobId} AND [[kind]] = 'file'
			AND [[item_id]] IN (SELECT [[value]] FROM json_each({:stayingFiles}))`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(bound).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// pageWorkspaceMoveNamedFileIDs are the files named by the records whose page
// is among the move's (in "IN") or not ("NOT IN").
func pageWorkspaceMoveNamedFileIDs(app core.App, params dbx.Params, in string) ([]string, error) {
	named := []string{}
	for _, records := range productFileNamingPageRecords() {
		texts := []string{}
		if err := app.DB().NewQuery(records.selectSQL(records.text, "{:workspaceId}") + ` AND [[naming]].[[page_id]] ` + in + ` ` +
			pageWorkspaceMoveInBundle(pageWorkspaceMoveItemPage)).Bind(params).Column(&texts); err != nil {
			return nil, err
		}
		for _, text := range texts {
			named = append(named, recordNamedFileIDs(text)...)
		}
	}
	return uniqueStrings(named), nil
}
