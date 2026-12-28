package app

import (
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Blocks pasted together come two ways: a database or a sub-page is copied
// on the server, each by a copy of its own, and the rest is put in by the
// page from what was copied. A button among the rest works on the copies
// made beside it, as one copied with its database in one copy does
// (page_duplication_button_steps.go): the page asks, as each copy is made,
// for the buttons' steps naming it. Before, a table and its button pasted
// together left the new button adding its pages to the first table. The blocks
// pasted in one with a copy — a line in a toggle with a database — name it in
// all they hold, their words' mentions and links too (bodies), as they do
// where the server copies the toggle whole.

func registerCopiedStepsRoute(event *core.ServeEvent) {
	event.Router.POST(apiRoot+copiedStepsPath, readCopiedSteps).Bind(requestBodyLimit(blockMoveMaxBodyBytes))
}

// readCopiedSteps answers blocks' contents with the steps of their buttons
// naming what the person's own copies named by jobIds made of what they
// name; what none of them copied stays named as it was. It changes nothing.
func readCopiedSteps(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := copiedStepsInput{}
	if err := event.BindBody(&input); err != nil {
		return blockMoveError(event, bodyRefusal(errBlockMoveInvalid, "copied blocks' contents", err), "bind-steps")
	}
	if len(input.JobIDs) == 0 || len(input.JobIDs) > maxCopiedStepsJobs {
		return blockMoveError(event, blockMoveRefused("jobIds names 1 to %d copies: the jobId each one's start answered", maxCopiedStepsJobs), "steps-jobs")
	}
	if _, err := authorizePageBody(event.App, user.Id, strings.TrimSpace(event.Request.PathValue("pageId")), permissionWorkspaceRead); err != nil {
		return blockMoveError(event, err, "authorize-steps")
	}
	contents, err := copiedStepsNamed(event.App, user.Id, input.JobIDs, input.Contents)
	if err == nil {
		err = nameCopiedBodies(event.App, input.JobIDs, input.Bodies)
	}
	if err != nil {
		return blockMoveError(event, err, "name-steps")
	}
	return event.JSON(http.StatusOK, copiedStepsResponse{Contents: contents, Bodies: input.Bodies})
}

// nameCopiedBodies points all that blocks hold, their contents and their
// words, at what the copies made of what they name.
func nameCopiedBodies(app core.App, jobIDs []string, bodies []copiedStepsBody) error {
	for _, body := range bodies {
		references := pageDuplicationReferenceSet{
			pageIDs: map[string]struct{}{}, blockIDs: map[string]struct{}{}, dataSourceIDs: map[string]struct{}{}, viewIDs: map[string]struct{}{},
		}
		collectPageDuplicationReferences(body.Content, false, &references)
		collectPageDuplicationSpanTargets(body.Spans, references.pageIDs, references.blockIDs)
		for _, jobID := range jobIDs {
			pages, blocks, err := pageDuplicationTextMentionMappings(app, jobID, references.pageIDs, references.blockIDs)
			if err != nil {
				return err
			}
			dataSources, err := pageDuplicationReferenceMappings(app, jobID, "data_source", referenceIDs(references.dataSourceIDs))
			if err != nil {
				return err
			}
			views, err := pageDuplicationReferenceMappings(app, jobID, "view", referenceIDs(references.viewIDs))
			if err != nil {
				return err
			}
			rewritePageDuplicationReferences(body.Content, false, pages, blocks, dataSources, views)
			pageDuplicationSpanCopy(body.Spans, pages, blocks)
		}
	}
	return nil
}

func copiedStepsNamed(app core.App, userID string, jobIDs []string, contents []map[string]any) ([]map[string]any, error) {
	names := buttonStepNames{}
	for index, content := range contents {
		if content == nil {
			return nil, blockMoveRefused("contents[%d] is a block's content, an object", index)
		}
		names.collect(content)
	}
	for index, jobID := range jobIDs {
		var own bool
		if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_block_move_jobs}} WHERE [[job_id]] = {:jobId} AND [[actor_id]] = {:userId}
				AND [[operation]] = '` + string(blockMoveOperationCopy) + `')
			OR EXISTS (SELECT 1 FROM {{leafen_page_duplication_jobs}} WHERE [[job_id]] = {:jobId} AND [[actor_id]] = {:userId})`).
			Bind(dbx.Params{"jobId": jobID, "userId": userID}).Row(&own); err != nil {
			return nil, err
		}
		if !own {
			return nil, blockMoveRefused("%s is no copy of yours: the jobId a block's or a page's copy answered", fmt.Sprintf("jobIds[%d]", index))
		}
	}
	copies, err := names.copies(app, jobIDs...)
	if err != nil {
		return nil, err
	}
	for _, content := range contents {
		copies.rewrite(content)
	}
	return contents, nil
}
