package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An import adding to a page that has more to add than one write takes adds
// it part by part, so that everyone's saving goes on between the parts
// (workspace_import_append_whole.go). Until the last part is in, the page
// holds some of the text, which its readers see grow; what takes the page
// away whole — a copy of it or of a page above it, an export, a template or
// an item its body is copied from — would take that some for all of it, and
// nothing would say so. The one rule is here:
//
//   - The import says so in its job while it lasts, from its first part to
//     its last, or till what it added is taken out again (AddsSince).
//   - What takes the page whole asks as it reads it, in the same moment
//     (refuseWhileTextComesIn), and is refused as at a page an operation
//     holds. A job then takes its turn again a little later, no attempt
//     counted (waitsForText); a request waits textComingInRequestWait before
//     it begins (awaitPagesText) and then says why.
//   - What waits holds nothing the text waits for (refuseWhileTextComesInUnder).
//   - No one waits longer than textComingInWait after the text began to come:
//     past it the refusal is no hold, and the job ends with it.
//
// The page itself is held from nothing: it is read and changed as ever.

// pageBusyAdding says a page's text is still coming in. It holds no page:
// pageBusyReason never says it, only a refusal to take the page whole.
const pageBusyAdding = "adding"

const (
	// textComingInWait is how long after a page's text began to come what
	// takes the page whole still waits for the rest: several times what the
	// longest text an import takes needs on a small server.
	textComingInWait = 30 * time.Minute
	// textComingInRequestWait is how long a request waits, as one that takes
	// a page being copied waits for the copy (notionPageTemplateCopyWait).
	textComingInRequestWait = notionPageTemplateCopyWait
	textComingInLook        = 200 * time.Millisecond
)

// errTextStillComingIn is the refusal of one that waited textComingInWait.
var errTextStillComingIn = &graphRequestError{
	status: http.StatusLocked, code: errorCodePageBusy, message: pageBusyMessage(pageBusyAdding),
}

// refuseWhileTextComesIn refuses taking pages whole while the text of one of
// them is still coming in; nil when none's is.
func refuseWhileTextComesIn(app core.App, pageIDs ...string) error {
	if len(pageIDs) == 0 {
		return nil
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return err
	}
	return textComingInRefusal(app.DB().NewQuery(textComingInSQL(
		`[[page_id]] IN (SELECT [[value]] FROM json_each({:pageIds}))`,
	) + ` ORDER BY [[since]] LIMIT 1`).Bind(dbx.Params{"pageIds": string(encoded), "kind": workspaceImportJobKind}))
}

// refuseWhileTextComesInUnder is refuseWhileTextComesIn for a page and all
// that is under it. A page copy asks it before it holds a page from changes
// (page_duplication_hold.go): the hold keeps what is under the page from
// changing too, its database's items among them, so a copy that held it and
// then met an item's text still coming in would keep that text from coming
// for as long as it waited for it. What is in the trash under it isn't
// copied, and the text of a page deleted for good waits there to be taken out
// for as long as the page can be brought back.
func refuseWhileTextComesInUnder(app core.App, workspaceID, pageID string) error {
	return textComingInRefusal(app.DB().NewQuery(`
		WITH RECURSIVE [[above]]([[id]], [[since]]) AS (
			` + textComingInSQL(`[[workspace_id]] = {:workspaceId}`) + `
			UNION
			SELECT ` + pageAncestryParentSQL("[[page]]") + `, [[above]].[[since]]
			FROM [[above]] JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[above]].[[id]]
			WHERE NOT ` + pageInTrashSQL("[[page]]") + `
		)
		SELECT [[id]], [[since]] FROM [[above]] WHERE [[id]] = {:pageId} ORDER BY [[since]] LIMIT 1
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "pageId": pageID, "kind": workspaceImportJobKind,
	}))
}

// textComingInSQL selects the pages whose text is still coming in, of the
// jobs where names, and since when.
func textComingInSQL(where string) string {
	added := `CASE WHEN json_valid([[payload_json]]) THEN json_extract([[payload_json]], '$.addsSince') END`
	return `SELECT [[page_id]] AS [[id]], ` + added + ` AS [[since]] FROM {{leafen_jobs}}
		WHERE ` + where + ` AND [[kind]] = {:kind} AND [[status]] = 'queued' AND ` + added + ` > 0`
}

// textComingInRefusal is the refusal of the page a query names, if any, whose
// text has been coming in since when it says.
func textComingInRefusal(query *dbx.Query) error {
	pageID, since := "", int64(0)
	found, err := queryRow(query, &pageID, &since)
	if err != nil || !found {
		return err
	}
	if time.Since(time.UnixMilli(since)) > textComingInWait {
		return refusalOnPage(errTextStillComingIn, pageID)
	}
	return refusalOnPage(pageBusyError(pageBusyAdding), pageID)
}

// textComesInRefused reports whether err is, or carries, a refusal made
// while a page's text was still coming in, which waiting gets past.
func textComesInRefused(err error) bool {
	return pageHeldRefusal(err) == pageBusyAdding
}

// awaitPagesText has a request that takes pages whole wait for the text of
// them that is still coming in, and is the refusal once it has waited
// textComingInRequestWait. It is asked before a write begins: what waits
// inside one keeps the text itself from coming. What was typed last in them,
// their open rooms still hold, and store first (page_history_room_typing.go).
func awaitPagesText(ctx context.Context, app core.App, pageIDs ...string) error {
	storeRoomTypingBeforeWrite(ctx, app, pageIDs...)
	deadline := time.Now().Add(textComingInRequestWait)
	for {
		err := refuseWhileTextComesIn(app, pageIDs...)
		if !textComesInRefused(err) || !time.Now().Before(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(textComingInLook):
		}
	}
}

// waitsForText puts a job off whose turn met a page's text still coming in,
// and says whether it did.
func (r *durableJobRunner) waitsForText(jobID string, applyErr error) (bool, error) {
	if !textComesInRefused(applyErr) {
		return false, nil
	}
	return true, putOffJob(r.app, jobID, heldJobLook)
}

// textComingInFailure is the code of a job ended by errTextStillComingIn, or
// code for any other failure.
func textComingInFailure(applyErr error, code string) string {
	if errors.Is(applyErr, errTextStillComingIn) {
		return errorCodePageBusy
	}
	return code
}
