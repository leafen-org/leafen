package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A batch whose pages go into or under a page deleted for good while it runs
// has nowhere left to put its files: that page is out of everyone's sight
// behind its fence for its 30 days (page_deletion_hold.go), and nothing goes
// into it meanwhile. Such a batch ends at once, failed, in words saying the
// page was deleted for good and that the files left weren't imported, as an
// import whose page is deleted for good does (workspace_import_target_gone.go);
// what came in stays where it went, with that page. A page in the trash only
// is not this: the batch goes on, as before (2026-12-06: a ZIP's top page
// deleted for good at 8 of 300 left the batch running for good, its
// documents' imports waiting out the 30 days to take out what they had put
// in, and the window saying "가져오는 중…").

// workspaceImportBatchPlaceGone reports whether everything a batch has left
// goes into or under a page deleted for good: the page the batch went under,
// or each page the batch made at its top that something left goes into or
// under. A file left at the private or teamspace top with no page of its own
// made yet still has a place.
func workspaceImportBatchPlaceGone(app core.App, job storedJob, payload workspaceImportJobPayload) (bool, error) {
	// The pages it could stand on, read first: while none is gone, which
	// files are left under which is never read. A top item is one at -1, the
	// lowest parent_position, which migration 980 finds by.
	made := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]] FROM {{leafen_workspace_import_batch_items}}
		WHERE [[job_id]] = {:jobId} AND [[parent_position]] = -1 AND [[page_ready]] = 1 AND [[page_id]] <> ''
	`).Bind(dbx.Params{"jobId": job.ID}).Column(&made); err != nil {
		return false, err
	}
	asked := made
	if payload.ParentPageID != "" {
		asked = append([]string{payload.ParentPageID}, made...)
	}
	lives, err := readPageLives(app, asked, false)
	if err != nil {
		return false, err
	}
	underGone := payload.ParentPageID != "" && lives[payload.ParentPageID].gone()
	anyGone := underGone
	for _, pageID := range made {
		anyGone = anyGone || lives[pageID].gone()
	}
	if !anyGone {
		return false, nil
	}
	// The files left and the folders above them, each top one then read by
	// its place in the batch (CROSS JOIN keeps that order): read by the
	// batch's items under a parent (migration 980), it went through all of
	// them.
	tops := []struct {
		PageID string `db:"page_id"`
		Ready  bool   `db:"page_ready"`
	}{}
	if err := app.DB().NewQuery(`
		WITH RECURSIVE [[up]] ([[position]], [[parent]]) AS (
			SELECT [[position]], [[parent_position]] FROM {{leafen_workspace_import_batch_items}}
			WHERE [[job_id]] = {:jobId} AND [[state]] IN ('pending', 'received', 'importing')
			UNION
			SELECT [[item]].[[position]], [[item]].[[parent_position]] FROM {{leafen_workspace_import_batch_items}} AS [[item]]
			JOIN [[up]] ON [[item]].[[position]] = [[up]].[[parent]]
			WHERE [[item]].[[job_id]] = {:jobId}
		)
		SELECT [[top]].[[page_id]], [[top]].[[page_ready]] FROM [[up]]
		CROSS JOIN {{leafen_workspace_import_batch_items}} AS [[top]]
			ON [[top]].[[job_id]] = {:jobId} AND [[top]].[[position]] = [[up]].[[position]]
		WHERE [[up]].[[parent]] < 0
	`).Bind(dbx.Params{"jobId": job.ID}).All(&tops); err != nil {
		return false, err
	}
	if len(tops) == 0 {
		return false, nil
	}
	for _, top := range tops {
		if underGone || (top.Ready && top.PageID != "" && lives[top.PageID].gone()) {
			continue
		}
		return false, nil
	}
	return true, nil
}

// endWorkspaceImportBatchPlaceGone ends a batch whose place was deleted for
// good (workspaceImportBatchPlaceGone) and reports whether it did: its
// documents going in are asked to stop, the files left aren't imported, and
// it fails in the batch's language (cleanupWorkspaceImportBatch).
func (r *durableJobRunner) endWorkspaceImportBatchPlaceGone(job storedJob, payload workspaceImportJobPayload) (bool, error) {
	gone, err := workspaceImportBatchPlaceGone(r.app, job, payload)
	if err != nil || !gone {
		return false, err
	}
	words := workspaceImportBatchPlaceGoneText[workspaceImportLocaleEnglish]
	if payload.Locale == workspaceImportLocaleKorean {
		words = workspaceImportBatchPlaceGoneText[workspaceImportLocaleKorean]
	}
	payload.TerminalErrorDetail = words
	return true, r.beginWorkspaceImportCleanup(job, payload, errorCodePageNotFound)
}

var workspaceImportBatchPlaceGoneText = map[string]string{
	workspaceImportLocaleKorean:  "가져올 곳의 페이지가 영구 삭제되어 가져오기를 멈췄고, 남은 파일은 가져오지 않았습니다. 같은 파일을 다시 선택하면 처음부터 새로 가져옵니다.",
	workspaceImportLocaleEnglish: "The page these files go into was deleted for good, so the import stopped and the files left weren’t imported. Choosing the same files again imports them from the start.",
}

// workspaceImportBatchGoneCode is the code a batch's file refused as not its
// importer's is told with (code): a page it goes into deleted for good since
// — one the batch made or the one it went under, which its importer could
// change when the batch began — says so, as the batch does, not that the
// page isn't theirs. Pages not given ("") are passed over.
func workspaceImportBatchGoneCode(app core.App, code string, pageIDs ...string) (string, error) {
	asked := make([]string, 0, len(pageIDs))
	for _, pageID := range pageIDs {
		if pageID != "" {
			asked = append(asked, pageID)
		}
	}
	lives, err := readPageLives(app, asked, false)
	if err != nil {
		return "", err
	}
	for _, pageID := range asked {
		if lives[pageID].gone() {
			return errorCodePageNotFound, nil
		}
	}
	return code, nil
}
