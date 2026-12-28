package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// When a relation pair's work that failed is tried again
// (database_relation_pair_runner.go): sooner at first and less often after,
// given up past databaseRelationPairMaxAttempts, minutes later. Work whose
// page a way back holds, stuck for as long as a day and more
// (undo_hold_reading.go), or whose content a long Markdown text is replacing
// (page_replacing_refusal.go), waits for it instead, no attempt counted: given up
// meanwhile, the two sides of the relation would say different things for good.

const databaseRelationPairHeldDelay = time.Minute

// authorizeRelationPairPage lets the system write a pair's other side on its
// page, refused as held while a held way back holds it, or the database of
// that side alone.
func authorizeRelationPairPage(app core.App, system systemJobSubject, pageID, dataSourceID string) (pageAuthorization, error) {
	if err := refuseUnderHoldOf(app, pageID, dataSourceID); err != nil {
		return pageAuthorization{}, err
	}
	openBesideHeldDatabase(app)
	return system.authorizePageBody(app, pageID, permissionWorkspaceWrite)
}

// retryLater keeps work that failed at now with applyErr for its next turn.
func (runner *databaseRelationPairRunner) retryLater(work storedDatabaseRelationPairWork, now int64, applyErr error) error {
	status, attempts := "pending", work.Attempts+1
	next := databaseRelationPairFailureDelay << min(work.Attempts, 8)
	if pageHoldLeavesReading(pageHeldRefusal(applyErr)) || pageReplacingRefused(applyErr) {
		attempts, next = work.Attempts, databaseRelationPairHeldDelay
	} else if attempts >= databaseRelationPairMaxAttempts {
		status = "failed"
	}
	_, err := runner.app.DB().NewQuery(`UPDATE {{leafen_database_relation_pair_work}}
		SET [[status]]={:status}, [[attempts]]={:attempts}, [[not_before]]={:next},
			[[updated_at]]={:now}, [[error_code]]={:code}
		WHERE [[id]]={:id}`).Bind(dbx.Params{
		"status": status, "attempts": attempts, "next": now + next.Milliseconds(),
		"now": now, "code": stableDatabaseRelationPairError(applyErr), "id": work.ID,
	}).Execute()
	return err
}
