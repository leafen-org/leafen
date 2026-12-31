package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// publishPageDuplicationTargets publishes a window of copied pages: marked
// for search, the copy's top placed where it goes, their task features
// copied, followed by whoever copied the pages they made
// (page_duplication_follow.go), named as made through the connection that
// asked for the copy, and marked published.
func publishPageDuplicationTargets(
	app core.App,
	job storedPageDuplicationJob,
) (bool, error) {
	items := []storedPageDuplicationItem{}
	err := app.DB().NewQuery(`
		SELECT [[source_page_id]],[[target_page_id]]
		FROM {{leafen_page_duplication_items}}
		WHERE [[job_id]]={:jobId} AND [[copied]]=1 AND [[published]]=0
		ORDER BY [[depth]],[[source_page_id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"jobId": job.ID, "limit": maxPageDuplicationItemsPerTurn,
	}).All(&items)
	if err != nil {
		return false, err
	}
	if len(items) == 0 {
		return true, nil
	}
	now := time.Now().UTC().UnixMilli()
	targets := make([]searchDirtyTarget, 0, len(items))
	sourceIDs := make([]string, 0, len(items))
	for _, item := range items {
		targets = append(targets, searchDirtyTarget{
			PageID: item.TargetPageID, WorkspaceID: job.WorkspaceID,
		})
		sourceIDs = append(sourceIDs, item.SourcePageID)
	}
	if err := markSearchDirtyTargets(context.Background(), app, targets); err != nil {
		return false, err
	}
	for _, item := range items {
		if item.SourcePageID != job.SourceRootPageID {
			continue
		}
		if err := placePageDuplicationCopy(app, job, item); err != nil {
			return false, err
		}
	}
	if err := copyPageDuplicationTaskFeatures(app, job, items); err != nil {
		return false, err
	}
	if err := followCopiedPageComments(app, job, items); err != nil {
		return false, err
	}
	for _, item := range items {
		if err := nameCopiedPageMaking(app, item.TargetPageID); err != nil {
			return false, err
		}
	}
	params, placeholders := pageDuplicationIDParams("sourcePage", sourceIDs)
	params["jobId"] = job.ID
	params["updatedAt"] = now
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_page_duplication_items}}
		SET [[published]]=1, [[updated_at]]={:updatedAt}
		WHERE [[job_id]]={:jobId} AND [[source_page_id]] IN (` + joinSQL(placeholders) + `)
			AND [[copied]]=1 AND [[published]]=0
	`).Bind(params).Execute()
	if err != nil {
		return false, err
	}
	return false, nil
}
