package app

import (
	"context"
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// A file nothing holds and no cleanup waits for is looked for again among
// those whose upload the server has a record of
// (product_file_unattached_cleanup_schema.go). One a Notion import brought has
// no such record, and what let go of it without a word — a database's page
// deleted for good, with a row's files — left it on the disk for good: in its
// workspace's file list with a button to delete it, and its room counted.
//
// So those are looked for too, as the server starts and once a day, by the
// same holders and the records naming files. It deletes files nobody asked to
// have deleted, and so leaves alone whatever it isn't sure of: a file brought
// less than a day ago; all of a workspace while something is brought into it,
// copied, moved or taken out of it, and of every workspace while the whole
// server is; and, where any of it can't be read, everything. What it finds
// waits as any other let go of does, and is asked about again before it goes.

const (
	// productFilesLookedEvery is how long it is from one look to the next.
	productFilesLookedEvery = 24 * time.Hour
	// productFilesLookedWaiting is how long, where a workspace was left alone.
	productFilesLookedWaiting = time.Hour
	// productFilesLookedAtOnce is how many files a turn looks at.
	productFilesLookedAtOnce = 2000
)

// productFileBringingJobs are the jobs that make files before anything holds
// them, or read those of a workspace or the server as they were when they
// began.
var productFileBringingJobs = []string{
	notionImportJobKind, workspaceImportJobKind, pageDuplicationJobKind, rowPageDatabaseCopyJobKind, blockMoveJobKind,
	pageWorkspaceMoveJobKind, movedOwnSettingsJobKind, workspaceExportJobKind, instanceProductExportJobKind, administratorBackupJobKind,
}

// productFilesLook is where a look at the files without an upload is, and when
// the next begins.
type productFilesLook struct {
	next time.Time
	// under is one that began and hasn't ended.
	under   bool
	after   productFileLooked
	waiting bool
}

type productFileLooked struct {
	Workspace string `db:"workspace"`
	ID        string `db:"id"`
	Created   string `db:"created"`
}

// turn looks at the next of the files, and says whether there are more. One
// that can't look leaves them all for the next.
func (look *productFilesLook) turn(ctx context.Context, app core.App, now time.Time) (more bool, err error) {
	if !look.under {
		if now.Before(look.next) {
			return false, nil
		}
		*look = productFilesLook{under: true}
	}
	ended, err := look.on(ctx, app, now)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err != nil {
		app.Logger().Warn("leafen: the files nothing uses couldn't be looked for, and stay", "error", err)
		ended, look.waiting = true, true
	}
	if !ended {
		return true, nil
	}
	every := productFilesLookedEvery
	if look.waiting {
		every = productFilesLookedWaiting
	}
	*look = productFilesLook{next: now.Add(every)}
	return false, nil
}

func (look *productFilesLook) on(ctx context.Context, app core.App, now time.Time) (ended bool, err error) {
	kinds, err := json.Marshal(productFileBringingJobs)
	if err != nil {
		return false, err
	}
	busy := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[workspace_id]] FROM {{leafen_jobs}}
		WHERE [[status]] = {:queued} AND [[kind]] IN (SELECT [[value]] FROM json_each({:kinds}))`).WithContext(ctx).
		Bind(dbx.Params{"queued": durableJobStatusQueued, "kinds": string(kinds)}).Column(&busy); err != nil {
		return false, err
	}
	left := map[string]bool{}
	for _, workspaceID := range busy {
		if workspaceID == "" {
			// The whole server's.
			look.waiting = true
			return true, nil
		}
		left[workspaceID] = true
	}
	files := []productFileLooked{}
	if err := app.DB().NewQuery(`SELECT [[workspace]], [[id]], [[created]] FROM {{leafen_files}}
		WHERE ([[workspace]], [[id]]) > ({:workspace}, {:id}) ORDER BY [[workspace]], [[id]] LIMIT {:limit}`).WithContext(ctx).Bind(dbx.Params{
		"workspace": look.after.Workspace, "id": look.after.ID, "limit": productFilesLookedAtOnce,
	}).All(&files); err != nil {
		return false, err
	}
	if len(files) == 0 {
		return true, nil
	}
	before := now.Add(-time.Duration(fileUnattachedRetentionSeconds+fileReferenceDeleteGraceSeconds) * time.Second).UTC().Format(types.DefaultDateLayout)
	asked := make([]string, 0, len(files))
	for _, file := range files {
		if left[file.Workspace] {
			look.waiting = true
		} else if file.Created != "" && file.Created < before {
			asked = append(asked, file.ID)
		}
	}
	if err := letGoOfHeldByNothing(ctx, app, asked, now); err != nil {
		return false, err
	}
	look.after = files[len(files)-1]
	return len(files) < productFilesLookedAtOnce, nil
}

// letGoOfHeldByNothing has those of the files that nothing holds and no
// record names, and whose upload no record is of, wait for their cleanup.
func letGoOfHeldByNothing(ctx context.Context, app core.App, fileIDs []string, now time.Time) error {
	if len(fileIDs) == 0 {
		return nil
	}
	encoded, err := json.Marshal(fileIDs)
	if err != nil {
		return err
	}
	free := []productFileLooked{}
	if err := app.DB().NewQuery(`SELECT [[file]].[[workspace]], [[file]].[[id]]
		FROM json_each({:files}) AS [[asked]] CROSS JOIN {{leafen_files}} AS [[file]] ON [[file]].[[id]] = [[asked]].[[value]]
		WHERE [[file]].[[workspace]] != '' AND [[file]].[[authority_state]] = {:authority}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_file_uploads}} AS [[upload]] WHERE [[upload]].[[file_id]] = [[file]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_file_delete_receipts}} AS [[deletion]]
				WHERE [[deletion]].[[file_id]] = [[file]].[[id]] AND [[deletion]].[[status]] = {:deleting})
			AND NOT EXISTS (SELECT 1 FROM {{leafen_file_reference_cleanups}} AS [[cleanup]] WHERE [[cleanup]].[[file_id]] = [[file]].[[id]])
			AND NOT ` + productFileHeldSQL("[[file]].[[id]]", "'"+productFilePresentationPrefix+"' || [[file]].[[id]]", "[[file]].[[workspace]]", true)).
		WithContext(ctx).Bind(dbx.Params{"files": string(encoded), "authority": fileAuthorityWorkspace, "deleting": fileDeleteStatusPending}).
		All(&free); err != nil {
		return err
	}
	named := newProductFileNamedReader(ctx, app)
	for _, file := range free {
		if kept, err := named.names(file.Workspace, file.ID); err != nil {
			return err
		} else if kept {
			continue
		}
		if _, err := app.DB().NewQuery(productFileCleanupInsert + `
			SELECT [[id]], [[workspace]], {:pending}, {:due}, 0, '', {:now}, {:now} FROM {{leafen_files}} WHERE [[id]] = {:id}`).WithContext(ctx).
			Bind(dbx.Params{"pending": fileReferenceCleanupStatusPending, "due": productFileReleaseDueAt(), "now": now.UnixMilli(), "id": file.ID}).
			Execute(); err != nil {
			return err
		}
	}
	return nil
}

const productFileCleanupInsert = `INSERT OR IGNORE INTO {{leafen_file_reference_cleanups}} ([[file_id]], [[workspace_id]], [[status]],
	[[cleanup_due_at]], [[cleanup_attempts]], [[cleanup_error_code]], [[created_at]], [[updated_at]])`

// letGoOfPagesFiles has the files that pages going for good hold wait for
// their cleanup, but for one another page holds too: their references go with
// the pages, a row's files among them, and say nothing of it. pages is SQL
// giving the pages' IDs, params its own. Each is asked about again before it
// goes.
func letGoOfPagesFiles(app core.App, workspaceID, pages string, params dbx.Params) error {
	bound := dbx.Params{"letGoWorkspace": workspaceID, "letGoPending": fileReferenceCleanupStatusPending,
		"letGoDue": productFileReleaseDueAt(), "letGoNow": time.Now().UTC().UnixMilli()}
	for name, value := range params {
		bound[name] = value
	}
	_, err := app.DB().NewQuery(productFileCleanupInsert + `
		SELECT DISTINCT [[file]].[[id]], [[file]].[[workspace]], {:letGoPending}, {:letGoDue}, 0, '', {:letGoNow}, {:letGoNow}
		FROM (` + pages + `) AS [[going]] CROSS JOIN {{leafen_file_references}} AS [[reference]]
			ON [[reference]].[[workspace_id]] = {:letGoWorkspace} AND [[reference]].[[page_id]] = [[going]].[[id]]
		CROSS JOIN {{leafen_files}} AS [[file]] ON [[file]].[[id]] = [[reference]].[[file_id]]
		WHERE NOT EXISTS (SELECT 1 FROM {{leafen_file_references}} AS [[other]]
			WHERE [[other]].[[file_id]] = [[file]].[[id]] AND [[other]].[[page_id]] != [[reference]].[[page_id]])`).Bind(bound).Execute()
	return err
}
