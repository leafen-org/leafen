package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// blockMoveResponseForJob is a move's answer: where it stands
// (blockMoveJobState) and, for a copy, the line each block it copies stands
// at in the page it went to, so whoever asked for the copy finds every copy
// made without reading the page again: "targetBlockId" the first's, and for
// a copy of several blocks (followingBlockIds) "targetBlockIds" each one's,
// in the order the copy names them. A block becomes its copy; a sub-page
// becomes the page its own copy made once that copy is done, which takes
// the place of the line holding it till then (child_page_block_copies.go),
// so neither names a line the page no longer has. A copy of one block
// answers without the list, and so does one that failed or is being taken
// back, whose copies are gone or going. One that failed and couldn't all be
// taken back says what stayed where (blockMoveSplitAnswer).
func blockMoveResponseForJob(app core.App, job storedBlockMoveJob, duplicate bool) (blockMoveResponse, error) {
	response, err := blockMoveJobState(app, job, duplicate)
	if err == nil && response.Phase == blockMovePhaseFailed {
		response.Split, response.Message, err = blockMoveSplitAnswer(app, job.ID, job.ActorID)
	}
	if err != nil || job.Operation != blockMoveOperationCopy ||
		response.Phase == blockMovePhaseFailed || response.Phase == blockMovePhaseRollingBack {
		return response, err
	}
	targets, made, err := blockCopyTargets(app, job)
	if err != nil {
		return response, err
	}
	if page := made[job.RootBlockID]; page != "" {
		response.TargetBlockID = page
	}
	response.TargetBlockIDs, err = blockCopyTargetIDs(app, job, targets)
	return response, err
}

// blockCopyTargets is the line each of a copy's top blocks stands at now, by
// the block it copies, and of those the pages a sub-page's finished copy
// made.
func blockCopyTargets(app core.App, job storedBlockMoveJob) (map[string]string, map[string]string, error) {
	items := []storedBlockMoveItem{}
	if err := app.DB().NewQuery(`
		SELECT [[block_id]],[[target_block_id]] FROM {{leafen_block_move_items}}
		WHERE [[job_id]]={:jobId} AND [[depth]]=0
	`).Bind(dbx.Params{"jobId": job.ID}).All(&items); err != nil {
		return nil, nil, err
	}
	targets := make(map[string]string, len(items))
	for _, item := range items {
		targets[item.BlockID] = item.TargetBlockID
	}
	pages := []struct {
		Source string `db:"source_root_page_id"`
		Target string `db:"target_root_page_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[source_root_page_id]],[[target_root_page_id]] FROM {{leafen_page_duplication_jobs}}
		WHERE [[parent_block_copy_job_id]]={:jobId} AND [[phase]]='completed'
	`).Bind(dbx.Params{"jobId": job.ID}).All(&pages); err != nil {
		return nil, nil, err
	}
	made := map[string]string{}
	for _, page := range pages {
		if _, root := targets[page.Source]; root && page.Target != "" {
			targets[page.Source], made[page.Source] = page.Target, page.Target
		}
	}
	return targets, made, nil
}

// blockCopyTargetIDs is the line each of a copy's blocks stands at, in the
// order the copy names them (blockCopyTargets), or none where it takes one
// block, where one of them has no copy of its own (a copy of a block's
// contents, whose blocks land inside another), or until each one's is known.
func blockCopyTargetIDs(app core.App, job storedBlockMoveJob, targets map[string]string) ([]string, error) {
	placement, err := loadBlockMovePlacement(app, job.ID)
	if err != nil || len(placement.Roots) < 2 {
		return nil, err
	}
	ids := make([]string, 0, len(placement.Roots))
	for _, root := range placement.Roots {
		target := targets[root]
		if target == "" {
			return nil, nil
		}
		ids = append(ids, target)
	}
	return ids, nil
}
