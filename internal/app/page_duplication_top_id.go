package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// pageDuplicationTopID is the ID the top page of a copy takes: the one the
// blocks around a placeholder name, when planned (planBlockCopyPages); for a
// copy asked for on its own, one derived from who asks, the page and the
// request ID, so the same request names the same copy and the screen that
// asked draws its copy at the press under the ID the server lists it by
// (pageCopyId, web/src/lib/pageDuplicationService.ts). A list read while the
// request's answer was lost, before it was sent again, listed the server's
// copy beside the one drawn at the press. A copy into a placeholder without a
// planned ID, or one whose derived ID a page already has, takes a new ID.
func pageDuplicationTopID(app core.App, actorID, sourcePageID, requestID, placeholderID, plannedID string) (string, error) {
	if plannedID != "" {
		return plannedID, nil
	}
	if placeholderID != "" || requestID == "" {
		return newPageID(), nil
	}
	id := pageDuplicationDerivedTopID(actorID, sourcePageID, requestID)
	taken := 0
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_pages}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": id}).Row(&taken); err != nil {
		return "", err
	}
	if taken > 0 {
		return newPageID(), nil
	}
	return id, nil
}

// pageDuplicationDerivedTopID names the top of the copy a request asks for.
func pageDuplicationDerivedTopID(actorID, sourcePageID, requestID string) string {
	return derivedPageID("page-duplication", actorID, sourcePageID, requestID)
}
