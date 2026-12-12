package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// followCopiedPageComments has whoever copies pages they made follow every
// comment on their copies, as on a page they make (followCreatedPageComments),
// whatever they follow the originals at; a page another made is copied at
// their default (a page and its sub-page made by hand, the sub-page set to
// mentions, copied are both followed at "댓글" once the copy is done; pages
// an integration made copy at "멘션") — so
// each copy is followed as its window is published.
func followCopiedPageComments(app core.App, job storedPageDuplicationJob, items []storedPageDuplicationItem) error {
	sourceIDs := make([]string, 0, len(items))
	for _, item := range items {
		sourceIDs = append(sourceIDs, item.SourcePageID)
	}
	params, placeholders := pageDuplicationIDParams("source", sourceIDs)
	params["actor"] = job.ActorID
	made := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_pages}}
		WHERE [[id]] IN (` + joinSQL(placeholders) + `) AND [[created_by]]={:actor}
	`).Bind(params).Column(&made); err != nil {
		return err
	}
	theirs := map[string]bool{}
	for _, id := range made {
		theirs[id] = true
	}
	now := time.Now().UTC().UnixMilli()
	for _, item := range items {
		if !theirs[item.SourcePageID] {
			continue
		}
		if err := followCreatedPageComments(app, job.WorkspaceID, item.TargetPageID, job.ActorID, now); err != nil {
			return err
		}
	}
	return nil
}
