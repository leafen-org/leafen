package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// pageDuplicationSourceBusy says a page can't be copied now, which its copy's
// admission refuses as it refuses a page copied twice at once, and a database
// row page's copy waits for before it copies its sub-page: a copy of it is
// under way (a job from it, and its own mark), or it is itself a copy still
// being made — the top of one or a page under it, marked until that copy is
// done (page_duplication_end.go) — or a page of such a copy whose own part is
// done while what it holds is not (pageDuplicationCopyUnfinishedUnder).
// Copied while it was still being filled, a copy gave a copy of what it held
// so far, its title alone for a page of hundreds and 165 of 301 pages for a
// page under one, and ended as done (seen 2026-12-06).
func pageDuplicationSourceBusy(app core.App, source *core.Record, ownerID string) (bool, error) {
	if source.GetString("duplication_source_job_id") != "" || source.GetString("duplication_target_job_id") != "" {
		return true, nil
	}
	var active int
	if err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_page_duplication_jobs}}
			WHERE [[owner_id]]={:ownerId} AND [[source_root_page_id]]={:sourcePageId}
				AND [[phase]] NOT IN ('completed','failed'))
	`).Bind(dbx.Params{"ownerId": ownerID, "sourcePageId": source.Id}).Row(&active); err != nil {
		return false, err
	}
	if active != 0 {
		return true, nil
	}
	return pageDuplicationCopyUnfinishedUnder(app, source)
}

// pageDuplicationCopyUnfinishedUnder says whether a page a copy under way
// made, its own part done and its mark gone, still waits on that copy: a page
// under it is not made and published yet (a copy goes down the tree a depth
// at a time, so its sub-pages come after it), or its own databases have not
// taken their settings, which the copy gives them as it publishes it. Copied
// then, it gave what was made so far. One whose own part is done with
// nothing left under it copies whole, as it did. A page in no copy under way
// costs one look at its workspace's copies.
func pageDuplicationCopyUnfinishedUnder(app core.App, page *core.Record) (bool, error) {
	own := struct {
		JobID     string `db:"job_id"`
		Depth     int    `db:"depth"`
		Published int    `db:"published"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[item]].[[job_id]],[[item]].[[depth]],[[item]].[[published]]
		FROM {{leafen_page_duplication_jobs}} AS [[copy]]
		CROSS JOIN {{leafen_page_duplication_items}} AS [[item]]
		WHERE [[copy]].[[workspace_id]]={:workspaceId} AND [[copy]].[[phase]] NOT IN ('completed','failed')
			AND [[item]].[[job_id]]=[[copy]].[[job_id]] AND [[item]].[[target_page_id]]={:pageId}
		LIMIT 1
	`).Bind(dbx.Params{"workspaceId": page.GetString("workspace"), "pageId": page.Id}).One(&own)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var busy int
	err = app.DB().NewQuery(`
		WITH RECURSIVE [[up]]([[target]],[[parent]]) AS (
			-- Each page still to come under its depth, and each page above one
			-- down to it.
			SELECT [[target_page_id]],[[target_parent_id]] FROM {{leafen_page_duplication_items}}
			WHERE [[job_id]]={:jobId} AND [[published]]=0 AND [[depth]]>{:depth}
			UNION
			SELECT [[item]].[[target_page_id]],[[item]].[[target_parent_id]]
			FROM [[up]] CROSS JOIN {{leafen_page_duplication_items}} AS [[item]]
			WHERE [[item]].[[job_id]]={:jobId} AND [[item]].[[target_page_id]]=[[up]].[[parent]]
				AND [[item]].[[depth]]>{:depth}
		)
		SELECT EXISTS(SELECT 1 FROM [[up]] WHERE [[parent]]={:pageId})
			OR ({:published}=0 AND EXISTS(SELECT 1 FROM {{leafen_data_sources}} WHERE [[page_id]]={:pageId}))
	`).Bind(dbx.Params{
		"jobId": own.JobID, "depth": own.Depth, "pageId": page.Id, "published": own.Published,
	}).Row(&busy)
	return busy != 0, err
}
