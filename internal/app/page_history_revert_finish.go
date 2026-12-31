package app

import (
	"context"
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A revert is done once all its steps are: the page's own change, then the
// rows of its databases (revertPageHistoryRows), then a database page's own
// values (revertDatabaseRowPageValues), each a change of its own. Its receipt
// says it is done only after the last of them. The page's change leaves the
// receipt unfinished; a later step refused leaves it so, and the same request
// again plans the revert as it was asked, at the history it was asked of,
// and carries out the steps not done yet — those done are known by what they
// make and not made again — so it meets the same refusal or finishes. A
// revert used to keep its receipt with the page's change: refused after it,
// the same request again answered that it had reverted nothing.

// pageHistoryRevertUnfinishedPrefix marks the receipt of a revert whose page
// changed and whose later steps aren't all done: no revert's receipt to the
// app's "한 일" (pageHistoryVersionRevertedBy) and no answer to its request
// again.
const pageHistoryRevertUnfinishedPrefix = "revert-unfinished:"

func pageHistoryRevertUnfinished(requestHash string) string {
	return pageHistoryRevertUnfinishedPrefix + strings.TrimPrefix(requestHash, pageHistoryRevertHashPrefix)
}

// loadPageHistoryRevertTarget reads the version a revert names, one a
// connection made when it reverts a connection's changes.
func loadPageHistoryRevertTarget(
	app core.App, pageID, versionID string, input pageHistoryRevertRequest,
) (storedPageHistoryVersion, error) {
	target, err := loadPageHistoryVersion(app, pageID, versionID)
	if pageHistoryVersionMissing(err) {
		return target, errPageHistoryVersionMissing
	}
	if err == nil && input.Connection && target.ConnectionID == "" {
		err = errPageHistoryRevertInvalid
	}
	return target, err
}

// planPageHistoryRevertAt plans a revert from its version at the history as
// it stood when it was asked: through input.BaseRevision.
func planPageHistoryRevertAt(
	app core.App, pageID string, target storedPageHistoryVersion, input pageHistoryRevertRequest, undone *pageHistoryRevertUndone,
) (pageHistoryRevertPlan, error) {
	plan := pageHistoryRevertPlan{}
	frontier := input.BaseRevision
	picked, err := pageHistoryRevertPicks(app, target, input, undone)
	if err != nil {
		return plan, err
	}
	// The version that made the page made the page itself, which stays,
	// as a page a connection made stays in its parent's history; what
	// the connection changed after it is reverted (2026-11-06: an
	// agent's new page offered its changes' revert, and it failed).
	start, err := pageHistoryStartCursor(app, pageID)
	if err != nil {
		return plan, err
	}
	made := picked.from <= start
	if made {
		picked.from = start + 1
	}
	if picked.from > frontier {
		plan = newPageHistoryRevertPlan(picked)
	} else if plan, err = planPageHistoryRevert(app, pageID, frontier, picked); err != nil {
		return plan, err
	}
	if made {
		plan.Kept = append(plan.Kept, pageHistoryRevertKept{BlockID: pageID, Reason: pageHistoryRevertPageBlock})
	}
	plan.takeItems(input.Items)
	return plan, planPageHistoryRevertLinkedBlocks(app, pageID, &plan)
}

// takePageHistoryRevertRowValues takes out of a plan's fields a database
// page's property values, which go back through its database
// (revertDatabaseRowPageValues), its title among them on a database page.
func takePageHistoryRevertRowValues(plan *pageHistoryRevertPlan, row bool) {
	for name, value := range plan.Fields {
		propertyID, isValue := strings.CutPrefix(name, "values.")
		if !isValue && (!row || name != "title") {
			continue
		}
		if isValue {
			if plan.RowValues == nil {
				plan.RowValues = map[string]json.RawMessage{}
			}
			plan.RowValues[propertyID] = value
		}
		delete(plan.Fields, name)
	}
}

// finishPageHistoryRevert carries out a revert's steps after its page's
// change, then finishes its receipt at the history's frontier after them all.
func (p *pocketBaseYgoPersistence) finishPageHistoryRevert(
	ctx context.Context, actorID, pageID, versionID, requestID, requestHash string,
	plan *pageHistoryRevertPlan, response pageHistoryRevertResponse,
) (pageHistoryRevertResponse, error) {
	rows, err := p.revertPageHistoryRows(ctx, actorID, requestID, plan)
	if err != nil {
		return pageHistoryRevertResponse{}, err
	}
	values, err := p.revertDatabaseRowPageValues(ctx, actorID, pageID, requestID, plan)
	if err != nil {
		return pageHistoryRevertResponse{}, err
	}
	revision, err := settlePageHistoryRevertReceipt(p.app, actorID, pageID, requestID, requestHash)
	if err != nil {
		return pageHistoryRevertResponse{}, err
	}
	response.Receipt = pageHistoryReceiptAt(requestID, versionID, revision, false)
	return response, plan.answer(p.app, actorID, &response, rows, values)
}

// resumePageHistoryRevert goes on with a revert whose page changed and whose
// later steps weren't all done: its plan as it was asked, what its page's
// change kept, and the steps after it.
func (p *pocketBaseYgoPersistence) resumePageHistoryRevert(
	ctx context.Context, actorID, pageID, versionID string, input pageHistoryRevertRequest, requestHash string,
) (pageHistoryRevertResponse, error) {
	response := pageHistoryRevertResponse{Kept: []pageHistoryRevertKept{}}
	var plan pageHistoryRevertPlan
	// Planned in one transaction, as the first plan was.
	err := p.app.RunInTransaction(func(txApp core.App) error {
		authorization, err := authorizePageHistoryRestore(txApp, actorID, pageID)
		if err != nil {
			return err
		}
		target, err := loadPageHistoryRevertTarget(txApp, pageID, versionID, input)
		if err != nil {
			return err
		}
		undone, err := loadPageHistoryRevertUndone(txApp, actorID, pageID, versionID, input)
		if err != nil {
			return err
		}
		if plan, err = planPageHistoryRevertAt(txApp, pageID, target, input, undone); err != nil {
			return err
		}
		// What its page's change kept, as that change found it.
		pageHistoryRevertOperations(&plan)
		takePageHistoryRevertRowValues(&plan, isDatabaseRowPageRecord(authorization.Page))
		response.Page, err = pageRecordResponseWithWiki(txApp, authorization.Page)
		return err
	})
	if err != nil {
		return pageHistoryRevertResponse{}, err
	}
	return p.finishPageHistoryRevert(ctx, actorID, pageID, versionID, input.RequestID, requestHash, &plan, response)
}
