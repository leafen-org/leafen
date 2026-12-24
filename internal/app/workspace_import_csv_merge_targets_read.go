package app

import (
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The file windows' and "CSV와 병합"'s list of databases a person may add rows
// to (listWorkspaceCSVMergeTargets) is read from the workspace's databases
// most recently changed first, each admitted by the import's own judgment.
// It read one scan of them and answered what that scan admitted: a guest a
// database is shared with to edit, or a member, whose databases were older
// than the first scan of ones they may not add rows to — another's private
// pages' — got none and the next scan's cursor, which no list read on, and
// so saw an empty list, and a search by a common word missed theirs (seen
// 2026-12-01: a guest's and a member's list and search empty below 130
// newer databases of the owner's private page). It now reads on, scan after
// scan, until its page is full or the databases end, for a while at most,
// answering where it stopped as the next cursor; a list given no database
// yet reads on from there (workspaceImportApi.ts).

const (
	// workspaceCSVMergeTargetsLimit is the most databases one answer lists.
	workspaceCSVMergeTargetsLimit = 25
	// workspaceCSVMergeTargetsScanLimit is how many databases one read of
	// the workspace's takes, before each is admitted.
	workspaceCSVMergeTargetsScanLimit = 100
	// workspaceCSVMergeTargetsReadBudget is how long one answer reads on
	// past the databases it doesn't admit, as the app's search checks
	// (workspaceSearchCheckBudget).
	workspaceCSVMergeTargetsReadBudget = 400 * time.Millisecond
)

// csvMergeTargetsAsked is what a list of databases is asked for: those whose
// title holds query, or on one page, after the cursor's database.
type csvMergeTargetsAsked struct {
	query, pageID string
	afterUpdated  int64
	afterID       string
}

type csvMergeTargetCandidate struct {
	ID        string `db:"id"`
	PageID    string `db:"page_id"`
	Title     string `db:"title"`
	PageTitle string `db:"page_title"`
	Updated   int64  `db:"updated"`
}

// readWorkspaceCSVMergeTargets lists the databases of the workspace the
// person may add rows to, as asked, reading scan after scan until the list
// is full, the databases end, or its time is up; its next cursor is the last
// database it read, for a list to go on from.
func readWorkspaceCSVMergeTargets(
	app core.App, principalID string, workspace workspaceAuthorization, asked csvMergeTargetsAsked,
) (workspaceCSVMergeTargetList, error) {
	list := workspaceCSVMergeTargetList{Items: []workspaceCSVMergeTargetSummary{}}
	started := time.Now()
	// The judgment is its page's, read once for the databases sharing a page.
	admitted := map[string]bool{}
	afterUpdated, afterID := asked.afterUpdated, asked.afterID
	for {
		candidates, err := scanWorkspaceCSVMergeTargets(app, workspace, asked, afterUpdated, afterID)
		if err != nil || len(candidates) == 0 {
			return list, err
		}
		// Named as the person reads them, and found by those words alone.
		names := newListedNames()
		for index := range candidates {
			names.source(candidates[index].ID, &candidates[index].Title)
			names.page(candidates[index].PageID, &candidates[index].PageTitle)
		}
		names.asRead(app, principalID)
		for index, candidate := range candidates[:min(len(candidates), workspaceCSVMergeTargetsScanLimit)] {
			afterUpdated, afterID = candidate.Updated, candidate.ID
			take, known := admitted[candidate.PageID]
			if !known {
				// A database under a page in the trash takes no rows (workspace_import_target_gone.go).
				// dropped read: a listing only; unread, the database isn't offered this time
				_, err := admitWorkspaceImportTarget(app, principalID, workspace.WorkspaceID, candidate.PageID, "")
				take = err == nil
				admitted[candidate.PageID] = take
			}
			// One its page refuses may be edited alone by its own shares (authorizeImportedDatabaseAlone),
			// listed without the name of the page closed to them.
			pageTitle := candidate.PageTitle
			if !take {
				// dropped read: a listing only; unread, the database isn't offered this time
				_, err := admitWorkspaceImportTarget(app, principalID, workspace.WorkspaceID, candidate.PageID, candidate.ID)
				take, pageTitle = err == nil, ""
			}
			if take && strings.Contains(foldSearchText(candidate.Title), foldSearchText(asked.query)) {
				list.Items = append(list.Items, workspaceCSVMergeTargetSummary{
					DataSourceID: candidate.ID, PageID: candidate.PageID, Title: candidate.Title, PageTitle: pageTitle,
				})
			}
			// The databases end here; else the list is full, or its time is up,
			// or the next scan reads on after this one.
			if index+1 == len(candidates) {
				return list, nil
			}
			if len(list.Items) == workspaceCSVMergeTargetsLimit || time.Since(started) >= workspaceCSVMergeTargetsReadBudget {
				list.NextCursor = strconv.FormatInt(afterUpdated, 10) + ":" + afterID
				return list, nil
			}
		}
	}
}

// scanWorkspaceCSVMergeTargets reads the workspace's databases that take
// added rows after the given one, as asked, one more than a scan holds, so
// a scan that fills says there are more.
func scanWorkspaceCSVMergeTargets(
	app core.App, workspace workspaceAuthorization, asked csvMergeTargetsAsked, afterUpdated int64, afterID string,
) ([]csvMergeTargetCandidate, error) {
	candidates := []csvMergeTargetCandidate{}
	err := app.DB().NewQuery(`
		SELECT [[source]].[[id]], [[source]].[[page_id]], [[source]].[[title]], [[source]].[[updated]],
			[[page]].[[title]] AS [[page_title]]
		FROM {{leafen_data_sources}} AS [[source]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[source]].[[page_id]]
		WHERE [[source]].[[owner]] = {:owner} AND [[source]].[[workspace_id]] = {:workspaceId}
			AND [[page]].[[in_trash]] = FALSE AND [[page]].[[notion_import_staging]] = FALSE
			AND ` + databaseSourceTakesAddedRowsSQL("[[source]].[[id]]") + `
			AND ({:pageId} = '' OR [[source]].[[page_id]] = {:pageId})
			AND ({:query} = '' OR instr(leafen_folded([[source]].[[title]]), leafen_folded({:query})) > 0)
			AND ({:afterId} = '' OR [[source]].[[updated]] < {:afterUpdated}
				OR ([[source]].[[updated]] = {:afterUpdated} AND [[source]].[[id]] < {:afterId}))
			AND NOT EXISTS (
				SELECT 1 FROM {{leafen_database_container_sources}} AS [[membership]]
				JOIN {{leafen_database_container_trash}} AS [[trash]]
					ON [[trash]].[[container_id]] = [[membership]].[[container_id]]
				WHERE [[membership]].[[data_source_id]] = [[source]].[[id]]
					AND [[membership]].[[source_container_id]] = ''
			)
		ORDER BY [[source]].[[updated]] DESC, [[source]].[[id]] DESC LIMIT {:limit}
	`).Bind(dbx.Params{
		"owner": workspace.OwnerID, "workspaceId": workspace.WorkspaceID, "pageId": asked.pageID, "query": asked.query,
		"afterUpdated": afterUpdated, "afterId": afterID, "limit": workspaceCSVMergeTargetsScanLimit + 1,
	}).All(&candidates)
	return candidates, err
}
