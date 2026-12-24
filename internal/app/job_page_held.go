package app

import (
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What comes to a page by itself while an operation holds it for a while
// (page_busy.go) — an automation's step on another page's database, a
// template's repeat, a form's visitor — has no one there to try again. It
// isn't refused for good: a job waits the hold out and goes on, no attempt
// counted (waitsOutPageHold), an automation or a repeat stays turned on, and a
// form says it takes answers again soon (form_held.go). Refused as a page not
// found or not theirs, an automation adding to a database whose move was stuck
// on its way back was turned off till someone turned it on again.

const (
	// heldJobLook is how often a job looks again whether a hold is over.
	heldJobLook = time.Second
	// heldBackJobLook is the same for a move stuck on its way back, which
	// lasts for hours.
	heldBackJobLook = databaseRelationPairHeldDelay
)

// pageHeldForNow is the operation holding a page for a while, its content
// being replaced counted: one that ends with the page back. "" for none, for
// a page not there or being deleted for good, and for one whose workspace is
// on another server by now.
func pageHeldForNow(app core.App, pageID string) (string, error) {
	busy, err := pageBusyReasonOf(app, pageID, false)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", nil
	case err != nil:
		return "", err
	case busy == pageBusyDeleting || busy == pageBusyWorkspaceMoved:
		return "", nil
	case busy != "":
		return busy, nil
	}
	replacing, err := workspaceMarkdownReplacePageLeased(app, pageID, "")
	if err != nil || !replacing {
		return "", err
	}
	return pageBusyReplacing, nil
}

// refusedAsHeld is the operation a refusal says holds the page it was made
// on for a while, whichever way it says it; "" for any other.
func refusedAsHeld(err error) string {
	if busy := pageAccessHeld(err); busy != "" {
		return busy
	}
	return pageHeldRefusal(err)
}

// heldJobWait is how long a job waits before it looks again whether the
// operation busy still holds its page.
func heldJobWait(busy string) time.Duration {
	if pageHoldLeavesReading(busy) {
		return heldBackJobLook
	}
	return heldJobLook
}

// waitsOutPageHold puts a job off while an operation holds the page it is to
// write, and says whether it did.
func waitsOutPageHold(app core.App, jobID, pageID string) (bool, error) {
	busy, err := pageHeldForNow(app, pageID)
	if err != nil || busy == "" {
		return false, err
	}
	return true, putOffJob(app, jobID, heldJobWait(busy))
}

// putOffJob has a job take its next turn after wait, nothing of it done nor
// counted.
func putOffJob(app core.App, jobID string, wait time.Duration) error {
	now := time.Now().UTC()
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_jobs}} SET [[not_before]]={:notBefore},[[updated]]={:updated}
		WHERE [[id]]={:id} AND [[status]]='queued'
	`).Bind(dbx.Params{
		"notBefore": now.Add(wait).UnixMilli(), "updated": now.UnixMilli(), "id": jobID,
	}).Execute()
	return err
}

// dataSourcePageNow is the page a data source is on now, given the page it was
// on as the job was made: its database may have moved meanwhile, and the job's
// write goes where it is.
func dataSourcePageNow(app core.App, dataSourceID, wasOn string) (string, error) {
	pageID := ""
	err := app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": dataSourceID}).Row(&pageID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && pageID == "" {
		return wasOn, nil
	}
	return pageID, err
}
