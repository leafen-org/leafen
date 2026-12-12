package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// "내 작업"'s cover is its person's, kept with its views as the page's own
// settings are (its first view's myTasksCover and myTasksCoverPosition), as
// its favorite is. An uploaded one is its file like a profile's cover: the
// views keep it by its ID or its address, no reference row does, so every
// rule asking who holds a file asks here too (fileHeldWithoutReferenceSQL) —
// the cleanup of files nothing holds lets it be, and it goes the usual way
// once no one's views show it. Its person reads it.

type myTaskCover struct {
	Cover    string
	Position int
}

// myTaskViewsCover reads the cover the first of the views gives, at its
// middle where it says no place.
func myTaskViewsCover(views []json.RawMessage) myTaskCover {
	cover := myTaskCover{Position: 50}
	if len(views) == 0 {
		return cover
	}
	first := struct {
		Config struct {
			Cover    *string `json:"myTasksCover"`
			Position *int    `json:"myTasksCoverPosition"`
		} `json:"config"`
	}{}
	if json.Unmarshal(views[0], &first) != nil {
		return cover
	}
	if first.Config.Cover != nil {
		cover.Cover = *first.Config.Cover
	}
	if first.Config.Position != nil {
		cover.Position = *first.Config.Position
	}
	return cover
}

// storedMyTaskCover reads the cover a person's views keep now.
func storedMyTaskCover(app core.App, ownerID, workspaceID string) (myTaskCover, error) {
	stored := "[]"
	err := app.DB().NewQuery(`SELECT [[views]] FROM {{leafen_my_task_views}} WHERE [[owner_id]] = {:owner} AND [[workspace_id]] = {:workspace}`).
		Bind(dbx.Params{"owner": ownerID, "workspace": workspaceID}).Row(&stored)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return myTaskCover{}, err
	}
	views := []json.RawMessage{}
	_ = json.Unmarshal([]byte(stored), &views)
	return myTaskViewsCover(views), nil
}

// checkMyTaskCoverChange refuses a cover its person may not give: a file
// not uploaded into the workspace, or one that is no picture (look_picture_files.go).
func checkMyTaskCoverChange(app core.App, ownerID, workspaceID string, shown, next myTaskCover) error {
	if next.Cover == shown.Cover {
		return nil
	}
	return checkGivenLookFiles(app, fileGiver{PrincipalID: ownerID, WorkspaceID: workspaceID}, givenCover("cover", &next.Cover, shown.Cover))
}

// myTaskCoverHeldSQL is whether a person's "내 작업" shows the file as its
// cover; workspaceID, fileID and address are SQL naming them.
func myTaskCoverHeldSQL(workspaceID, fileID, address string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_my_task_views}} AS [[my_tasks_cover]]
			WHERE [[my_tasks_cover]].[[workspace_id]] = ` + workspaceID + `
				AND json_extract([[my_tasks_cover]].[[views]], '$[0].config.myTasksCover') IN (` + fileID + `, ` + address + `))`
}

// myTaskCoverFileOpen says whether the file is the cover of the reader's own "내 작업".
func myTaskCoverFileOpen(app core.App, principalID, workspaceID, fileID string) (bool, error) {
	var open bool
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_my_task_views}}
		WHERE [[owner_id]] = {:owner} AND [[workspace_id]] = {:workspace}
			AND json_extract([[views]], '$[0].config.myTasksCover') IN ({:file}, {:address}))`).
		Bind(dbx.Params{"owner": principalID, "workspace": workspaceID, "file": fileID, "address": productFilePresentationPrefix + fileID}).Row(&open)
	return open, err
}
