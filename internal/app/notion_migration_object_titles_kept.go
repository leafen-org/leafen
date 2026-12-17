package app

import (
	"database/sql"
	"errors"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move's link windows look names up among the same targets' rows by
// title, window after window (notion_migration_object_titles.go). What one
// window read, with the rows it made, is kept for the next, beside the
// workspace's content revision as its own writes left it: the next window
// takes it while the revision still stands there — nothing in the workspace,
// a target's rows and titles among it, changed since — and reads the rows
// again otherwise. A window that doesn't land keeps nothing, so the rows it
// made and took back are never found. Only the last few moves' are kept.

// keptObjectTitlesMost is how many targets' titles are kept, across moves.
const keptObjectTitlesMost = 8

type keptObjectTitles struct {
	jobID, dataSourceID, workspaceID string
	revision                         int64
	titles                           *notionObjectTitles
}

var objectTitlesKept struct {
	sync.Mutex
	entries []keptObjectTitles
}

// keptObjectTitlesWindow is what one link window takes of the kept titles
// and leaves for the next.
type keptObjectTitlesWindow struct {
	leaving []keptObjectTitles
}

// keptObjectTitles takes the titles a window of the same move kept of the
// data source, while nothing in its workspace has changed since; nil
// otherwise, for the rows to be read.
func (linker *notionImportLinker) keptObjectTitles(dataSourceID string) (*notionObjectTitles, error) {
	objectTitlesKept.Lock()
	kept, found := keptObjectTitles{}, false
	for index, entry := range objectTitlesKept.entries {
		if entry.jobID == linker.job.ID && entry.dataSourceID == dataSourceID {
			kept, found = entry, true
			// Taken: a window that doesn't land puts nothing back.
			objectTitlesKept.entries = append(objectTitlesKept.entries[:index:index], objectTitlesKept.entries[index+1:]...)
			break
		}
	}
	objectTitlesKept.Unlock()
	if !found {
		return nil, nil
	}
	revision, err := workspaceContentRevision(linker.app, kept.workspaceID)
	if err != nil || revision != kept.revision {
		return nil, err
	}
	if linker.objectRows == nil {
		linker.objectRows = map[string]*notionObjectTitles{}
	}
	linker.objectRows[dataSourceID] = kept.titles
	return kept.titles, nil
}

// close notes, at the end of the window's write, the titles it read and made
// with the workspace's revision as its writes leave it.
func (window *keptObjectTitlesWindow) close(app core.App, jobID string, read map[string]*notionObjectTitles) error {
	for dataSourceID, titles := range read {
		var workspaceID string
		err := app.DB().NewQuery(`SELECT [[workspace_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": dataSourceID}).Row(&workspaceID)
		if errors.Is(err, sql.ErrNoRows) {
			// A target gone in the window keeps nothing.
			continue
		}
		if err != nil {
			return err
		}
		revision, err := workspaceContentRevision(app, workspaceID)
		if err != nil {
			return err
		}
		window.leaving = append(window.leaving, keptObjectTitles{
			jobID: jobID, dataSourceID: dataSourceID, workspaceID: workspaceID, revision: revision, titles: titles,
		})
	}
	return nil
}

// keep keeps, once the window's write has landed, what it noted.
func (window *keptObjectTitlesWindow) keep() {
	if len(window.leaving) == 0 {
		return
	}
	objectTitlesKept.Lock()
	defer objectTitlesKept.Unlock()
	for _, entry := range window.leaving {
		objectTitlesKept.entries = append(objectTitlesKept.entries, entry)
	}
	if extra := len(objectTitlesKept.entries) - keptObjectTitlesMost; extra > 0 {
		objectTitlesKept.entries = append([]keptObjectTitles(nil), objectTitlesKept.entries[extra:]...)
	}
}

// workspaceContentRevision is the workspace's content revision, which every
// change to what it holds moves; 0 when none is kept yet.
func workspaceContentRevision(app core.App, workspaceID string) (int64, error) {
	var revision int64
	err := app.DB().NewQuery(`SELECT COALESCE((SELECT [[revision]] FROM {{leafen_workspace_content_revisions}}
		WHERE [[workspace_id]] = {:workspaceId}), 0)`).Bind(dbx.Params{"workspaceId": workspaceID}).Row(&revision)
	return revision, err
}
