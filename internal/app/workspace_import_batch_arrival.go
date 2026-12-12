package app

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A batch import's total counts the documents, databases and files it brings
// — its folders and skipped items are declared beside them, uncounted — as
// the import window counts what it sends. An agent that counted a folder too
// was told at start only that not all of the files had arrived, with nothing
// of how many it waited for or which (2026-12-09), and found the rule by
// trying another total. A start refused before everything is here says the
// total, how many counted items are declared, and which of them still wait
// for their content.

// workspaceImportBatchTotalProblem is what a batch's total takes.
const workspaceImportBatchTotalProblem = "total is how many documents, databases and files the batch brings, 1 or more: " +
	"its items of kind document, database and file; folders and skipped items aren't counted"

// workspaceImportBatchWaitingShown bounds the positions a refusal lists.
const workspaceImportBatchWaitingShown = 10

// answerWorkspaceImportBatchIncomplete refuses starting a batch whose files
// haven't all arrived, saying what it waits for.
func answerWorkspaceImportBatchIncomplete(event *core.RequestEvent, app core.App, jobID string) error {
	const words = "Not all of the import's files have arrived."
	var counts struct {
		Total    int `db:"total"`
		Declared int `db:"declared"`
		Waiting  int `db:"waiting"`
	}
	// dropped read: the counts only add to the words; unread, the refusal is said without them
	if err := app.DB().NewQuery(`
		SELECT
			(SELECT [[total_items]] FROM {{leafen_jobs}} WHERE [[id]] = {:jobId}) AS [[total]],
			COUNT(*) AS [[declared]],
			COALESCE(SUM([[state]] = 'pending'), 0) AS [[waiting]]
		FROM {{leafen_workspace_import_batch_items}}
		WHERE [[job_id]] = {:jobId} AND [[kind]] IN ('document', 'database', 'file')
	`).Bind(dbx.Params{"jobId": jobID}).One(&counts); err != nil {
		return apiError(event, http.StatusConflict, errorCodeWorkspaceImportStateInvalid, words)
	}
	waiting := []int{}
	// dropped read: the positions only add to the words; unread, they are left out
	_ = app.DB().NewQuery(`
		SELECT [[position]] FROM {{leafen_workspace_import_batch_items}}
		WHERE [[job_id]] = {:jobId} AND [[kind]] IN ('document', 'database', 'file') AND [[state]] = 'pending'
		ORDER BY [[position]] LIMIT {:limit}
	`).Bind(dbx.Params{"jobId": jobID, "limit": workspaceImportBatchWaitingShown}).Column(&waiting)
	said := fmt.Sprintf("the batch's total is %d documents, databases and files (folders and skipped items aren't counted), "+
		"and %d of them are declared", counts.Total, counts.Declared)
	if counts.Declared < counts.Total {
		said += fmt.Sprintf(": declare the other %d (POST …/items), or make the batch again with total %d", counts.Total-counts.Declared, counts.Declared)
	}
	if counts.Waiting > 0 {
		positions := make([]string, 0, len(waiting))
		for _, position := range waiting {
			positions = append(positions, strconv.Itoa(position))
		}
		if counts.Waiting > len(waiting) {
			positions = append(positions, "…")
		}
		said += fmt.Sprintf("; %d wait for their content (POST …/documents), at positions %s", counts.Waiting, strings.Join(positions, ", "))
	}
	return apiError(event, http.StatusConflict, errorCodeWorkspaceImportStateInvalid, refusalMessage(words, said))
}
