package app

import (
	"errors"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an app's run did is taken back once, whichever way it is — by Leafen,
// page by page, from what the app did or a page's history, or by the app's
// own undo — and whoever does it. An app's undo finds what to take back by
// itself: run on a run already taken back, it took away what someone else
// had written since. So a run taken back is written down
// (leafen_app_run_undos), and neither way runs on it again: not from another
// window, an agent or another person's.
//
// The app's undo is itself a run, and what it came to says where the run it
// undoes stands: undone while it goes on and once it ends well; as it was
// when it ended having changed nothing, and may be tried again; and taken
// back in part when it broke off after a change of its own — the app isn't
// asked twice, and what is left is taken back page by page, by Leafen.
//
// Taken back and put back again, a run is as it was, to take back once more:
// a line here says only which revert, or which run, took it back, and what
// stands is read from that — the revert's receipt, whose undoing leaves one
// after it, and whether the undo's own changes were reverted in turn.

var (
	// errAppRunTakenBack refuses to take back a run that was, or is being.
	errAppRunTakenBack = errors.New("the run was undone already")
	// errAppRunBeingReverted refuses an app's undo while a revert is taking
	// back what the run did.
	errAppRunBeingReverted = errors.New("the run is being undone")
)

// appRunRevertStandsSQL holds for a line of a run taken back on a page while
// that revert is the last word there: not undone since, and done to its last
// step (pageHistoryRevertUnfinishedPrefix); and, for one of the version that
// made the page, while the page is in the trash, where undoing it there sent
// it (app_platform_run_made_pages.go).
func appRunRevertStandsSQL(line string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_page_history_versions}} AS [[making]] JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[making]].[[page_id]]
		WHERE [[making]].[[id]] = ` + line + `.[[version_id]] AND [[making]].[[source]] = '` + pageHistoryVersionBaseline + `' AND [[making]].[[version_cursor]] = 0
			AND [[page]].[[in_trash]] = 1)
		OR COALESCE((SELECT [[receipt]].[[request_hash]] LIKE 'revert:%' FROM {{leafen_page_history_restore_receipts}} AS [[receipt]]
		WHERE [[receipt]].[[page_id]] = ` + line + `.[[page_id]] AND [[receipt]].[[restored_version_id]] = ` + line + `.[[version_id]]
			AND ([[receipt]].[[request_hash]] LIKE 'revert:%' OR [[receipt]].[[request_hash]] LIKE 'revert-undone:%')
		ORDER BY [[receipt]].[[created_at]] DESC, [[receipt]].[[revision]] DESC LIMIT 1), 0))`
}

// appRunRevertPartStandsSQL holds for a line of a run of which a revert there
// took back some items alone, and hasn't all of them put back: each such
// revert leaves a receipt, and its undoing another.
func appRunRevertPartStandsSQL(line string) string {
	return `(SELECT COALESCE(SUM(CASE WHEN [[receipt]].[[request_hash]] LIKE 'revert-part:%' THEN 1 ELSE -1 END), 0) > 0
		FROM {{leafen_page_history_restore_receipts}} AS [[receipt]]
		WHERE [[receipt]].[[page_id]] = ` + line + `.[[page_id]] AND [[receipt]].[[restored_version_id]] = ` + line + `.[[version_id]]
			AND ([[receipt]].[[request_hash]] LIKE 'revert-part:%' OR [[receipt]].[[request_hash]] LIKE 'revert-part-undone:%'))`
}

// appRunUndoStandsSQL holds for an app's undo, named by its run's ID, that
// goes on, ended well, or changed something before it broke off — and whose
// own changes stand: reverted on every page but its database's rows' own,
// which come back with the database's, they left the run as it was.
func appRunUndoStandsSQL(undoRunID string) string {
	changed := `SELECT 1 FROM {{leafen_app_run_versions}} AS [[changed]] WHERE [[changed]].[[run_id]] = ` + undoRunID
	page := changed + ` AND NOT EXISTS (SELECT 1 FROM {{leafen_database_rows}} AS [[row]] WHERE [[row]].[[id]] = [[changed]].[[page_id]])`
	return `(EXISTS (SELECT 1 FROM {{leafen_app_runs}} AS [[undo]] WHERE [[undo]].[[id]] = ` + undoRunID + ` AND ([[undo]].[[status]] IN ('running', 'ok')
			OR [[undo]].[[writes]] > 0 OR EXISTS (` + changed + `)))
		AND (NOT EXISTS (` + page + `) OR EXISTS (` + page + ` AND NOT EXISTS (SELECT 1 FROM {{` + appRunUndosTable + `}} AS [[back]]
			WHERE [[back]].[[run_id]] = ` + undoRunID + ` AND [[back]].[[page_id]] = [[changed]].[[page_id]] AND ` + appRunRevertStandsSQL("[[back]]") + `))))`
}

// How a run stands with its app's undo.
const (
	appRunUndoneNot    = ""
	appRunUndoneGoing  = "running"
	appRunUndone       = "done"
	appRunUndonePartly = "partly"
)

// appRunUndoneByApp is how a run stands with its app's own undo.
func appRunUndoneByApp(app core.App, runID string) (string, error) {
	var status string
	found, err := queryRow(app.DB().NewQuery(`SELECT [[by]].[[status]] FROM {{`+appRunUndosTable+`}} AS [[undone]]
		JOIN {{leafen_app_runs}} AS [[by]] ON [[by]].[[id]] = [[undone]].[[undo_run_id]]
		WHERE [[undone]].[[run_id]] = {:run} AND [[undone]].[[page_id]] = '' AND `+appRunUndoStandsSQL("[[undone]].[[undo_run_id]]")).
		Bind(dbx.Params{"run": runID}), &status)
	switch {
	case err != nil || !found:
		return appRunUndoneNot, err
	case status == "running":
		return appRunUndoneGoing, nil
	case status == "ok":
		return appRunUndone, nil
	}
	return appRunUndonePartly, nil
}

// appRunRevertedPages are the pages a run's changes were taken back on.
func appRunRevertedPages(app core.App, runID string) (map[string]bool, error) {
	ids := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[line]].[[page_id]] FROM {{` + appRunUndosTable + `}} AS [[line]]
		WHERE [[line]].[[run_id]] = {:run} AND [[line]].[[page_id]] != '' AND ` + appRunRevertStandsSQL("[[line]]")).
		Bind(dbx.Params{"run": runID}).Column(&ids); err != nil {
		return nil, err
	}
	pages := make(map[string]bool, len(ids))
	for _, id := range ids {
		pages[id] = true
	}
	return pages, nil
}

// appRunRevertedAtAll says whether any of a run's changes were taken back on a
// page, a single row or value of them too: its app's undo, run on what is
// left, would find what someone else wrote in its place. Leafen takes back
// the rest.
func appRunRevertedAtAll(app core.App, runID string) (bool, error) {
	var reverted bool
	_, err := queryRow(app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{`+appRunUndosTable+`}} AS [[line]]
		WHERE [[line]].[[run_id]] = {:run} AND [[line]].[[page_id]] != ''
			AND (`+appRunRevertStandsSQL("[[line]]")+` OR `+appRunRevertPartStandsSQL("[[line]]")+`))`).
		Bind(dbx.Params{"run": runID}), &reverted)
	return reverted, err
}

// claimAppRunUndo takes a run for its app's undo, the run undoRunID, or
// refuses with errAppRunTakenBack: two of them started at once are one. The
// undo's own run is written in the same transaction.
func claimAppRunUndo(tx core.App, runID, undoRunID string) error {
	if appRunsReverting.has(runID) {
		return errAppRunBeingReverted
	}
	reverted, err := appRunRevertedAtAll(tx, runID)
	if err != nil {
		return err
	}
	if reverted {
		return errAppRunTakenBack
	}
	result, err := tx.DB().NewQuery(`INSERT INTO {{` + appRunUndosTable + `}} ([[run_id]], [[page_id]], [[version_id]], [[undo_run_id]], [[created_at]])
		VALUES ({:run}, '', '', {:undo}, {:at})
		ON CONFLICT ([[run_id]], [[page_id]], [[version_id]]) DO UPDATE SET [[undo_run_id]] = excluded.[[undo_run_id]], [[created_at]] = excluded.[[created_at]]
			WHERE NOT ` + appRunUndoStandsSQL("{{"+appRunUndosTable+"}}.[[undo_run_id]]")).
		Bind(dbx.Params{"run": runID, "undo": undoRunID, "at": time.Now().UnixMilli()}).Execute()
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return errors.Join(err, errAppRunTakenBack)
	}
	return nil
}

// appRunsBeingReverted are the runs whose changes a revert is taking back now,
// and by how many: a revert is several writes, its page's first and its
// database's rows after, and an app's undo waits for the next press.
type appRunsBeingReverted struct {
	sync.Mutex
	runs map[string]int
}

var appRunsReverting = appRunsBeingReverted{runs: map[string]int{}}

func (reverting *appRunsBeingReverted) has(runID string) bool {
	reverting.Lock()
	defer reverting.Unlock()
	return reverting.runs[runID] > 0
}

// hold keeps the runs from their app's undo until the returned release.
func (reverting *appRunsBeingReverted) hold(runs []string) func() {
	reverting.Lock()
	defer reverting.Unlock()
	for _, runID := range runs {
		reverting.runs[runID]++
	}
	return func() {
		reverting.Lock()
		defer reverting.Unlock()
		for _, runID := range runs {
			if reverting.runs[runID]--; reverting.runs[runID] <= 0 {
				delete(reverting.runs, runID)
			}
		}
	}
}

// appRunsWhollyReverted are the runs a revert from target takes back all of
// on the page (pageHistoryRevertPicks says which versions it does): the run
// that made it, when it is asked for what that run did; else each whose
// versions there are all from target on and of its connection, to through when
// given, or are target alone. A run that only made the page isn't one, as the
// page itself stays.
func appRunsWhollyReverted(app core.App, target storedPageHistoryVersion, input pageHistoryRevertRequest, ofRun string) ([]string, error) {
	runs := []string{}
	err := queryColumn(app.DB().NewQuery(`SELECT [[made]].[[run_id]] FROM {{leafen_app_run_versions}} AS [[made]]
		JOIN {{leafen_page_history_versions}} AS [[version]] ON [[version]].[[id]] = [[made]].[[version_id]]
		WHERE [[made]].[[page_id]] = {:page} AND [[made]].[[run_id]] IN (
			SELECT [[near]].[[run_id]] FROM {{leafen_page_history_versions}} AS [[after]]
			CROSS JOIN {{leafen_app_run_versions}} AS [[near]] ON [[near]].[[version_id]] = [[after]].[[id]]
			WHERE [[after]].[[page_id]] = {:page} AND [[after]].[[version_cursor]] >= {:from})
		GROUP BY [[made]].[[run_id]]
		HAVING MAX([[version]].[[source]] != {:baseline}) AND MIN([[version]].[[version_cursor]]) >= {:from} AND CASE
			WHEN {:run} != '' THEN [[made]].[[run_id]] = {:run}
			WHEN {:connection} THEN MIN([[version]].[[connection_id]] = {:its} AND ({:through} = 0 OR [[version]].[[created_at]] <= {:through}))
			ELSE MAX([[version]].[[version_cursor]]) = {:from} END`).
		Bind(dbx.Params{"page": target.PageID, "baseline": pageHistoryVersionBaseline, "from": target.VersionCursor, "run": ofRun,
			"connection": input.Connection, "its": target.ConnectionID, "through": input.Through}), &runs)
	return runs, err
}

// revertingAppRuns writes down the runs a revert takes back, which stand taken
// back once its receipt says it is done, and holds them from their apps' undo
// until the returned release. It refuses with errAppRunTakenBack a revert of
// what one run did (what the app did asks for it with the run's end, through)
// once that run was taken back there or by its app. Held first and read after:
// an undo that starts meanwhile finds the runs held or is found here.
func revertingAppRuns(app core.App, pageID, versionID string, input pageHistoryRevertRequest) (release func(), err error) {
	release = func() {}
	target, err := loadPageHistoryRevertTarget(app, pageID, versionID, input)
	if err != nil {
		// The revert itself says what is wrong with the version it names.
		return release, refusedUnlessStorage(nil, err)
	}
	runID := ""
	if input.Connection && input.Through > 0 {
		if runID, err = pageHistoryVersionAppRun(app, target.ID); err != nil {
			return release, err
		}
	}
	runs, err := appRunsWhollyReverted(app, target, input, runID)
	if err != nil {
		return release, err
	}
	release = appRunsReverting.hold(runs)
	// The undoing of a revert puts the runs back, and undone again takes them
	// back anew: its receipt alone says which (appRunRevertStandsSQL).
	if input.Undoes != "" {
		return release, nil
	}
	if runID != "" {
		reverted, err := appRunRevertedPages(app, runID)
		if err != nil {
			return release, err
		}
		undone, err := appRunUndoneByApp(app, runID)
		if err != nil {
			return release, err
		}
		if reverted[pageID] || undone == appRunUndone || undone == appRunUndoneGoing {
			return release, errAppRunTakenBack
		}
	}
	for _, runID := range runs {
		if _, err := app.DB().NewQuery(`INSERT INTO {{` + appRunUndosTable + `}} ([[run_id]], [[page_id]], [[version_id]], [[created_at]])
			SELECT {:run}, {:page}, {:version}, {:at} WHERE EXISTS (SELECT 1 FROM {{leafen_app_runs}} WHERE [[id]] = {:run})
			ON CONFLICT ([[run_id]], [[page_id]], [[version_id]]) DO NOTHING`).
			Bind(dbx.Params{"run": runID, "page": pageID, "version": versionID, "at": time.Now().UnixMilli()}).Execute(); err != nil {
			return release, err
		}
	}
	return release, nil
}
