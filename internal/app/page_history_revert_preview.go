package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a revert would do is told before it is asked (dryRun): the values and
// blocks that go back, the rows that go to the trash, by name, those that
// come back, and what stays and why. It is the revert's own plan, read and
// not carried out, at the page's history as it stands: the answer's receipt
// says where, which the revert is asked at. A revert used to be asked for
// with one press that said none of it, and an agent's right changes and the
// rows it had made went with the wrong one (2026-12-29).

// pageHistoryRevertRowNames is how many of the rows that go are named.
const pageHistoryRevertRowNames = 5

func previewPageHistoryRevert(
	ctx context.Context, app core.App, _ *pocketBaseYgoPersistence,
	actorID, pageID, versionID string, input pageHistoryRevertRequest,
) (pageHistoryRevertResponse, error) {
	response := pageHistoryRevertResponse{Kept: []pageHistoryRevertKept{}}
	err := runReadSnapshot(ctx, app, func(txApp core.App) error {
		authorization, err := authorizePageHistoryRestore(txApp, actorID, pageID)
		if err != nil {
			return err
		}
		if locked, err := pageLockedFor(txApp, authorization.Page, actorID); err != nil {
			return err
		} else if locked {
			return errPageHistoryPageLocked
		}
		undone, err := loadPageHistoryRevertUndone(txApp, actorID, pageID, versionID, input)
		if err != nil {
			return err
		}
		if input.BaseRevision, err = pageHistorySnapshotFrontier(txApp, pageID); err != nil {
			return err
		}
		target, err := loadPageHistoryRevertTarget(txApp, pageID, versionID, input)
		if err != nil {
			return err
		}
		plan, err := planPageHistoryRevertAt(txApp, pageID, target, input, undone)
		if err != nil {
			return err
		}
		pageHistoryRevertOperations(&plan)
		takePageHistoryRevertRowValues(&plan, isDatabaseRowPageRecord(authorization.Page))
		rows, err := planPageHistoryRevertRows(txApp, actorID, &plan)
		if err != nil {
			return err
		}
		values, err := planDatabaseRowPageValuesBack(txApp, actorID, pageID, &plan)
		if err != nil {
			return err
		}
		if response.Page, err = pageRecordResponseWithWiki(txApp, authorization.Page); err != nil {
			return err
		}
		response.Receipt = pageHistoryReceiptAt(input.RequestID, versionID, input.BaseRevision, false)
		return plan.answer(txApp, actorID, &response, rows, values)
	})
	return response, err
}

// answer says what a revert took back, or would, and what it kept: nothing of
// a value whose property is closed to the person, as of a row that is.
func (plan *pageHistoryRevertPlan) answer(
	app core.App, actorID string, response *pageHistoryRevertResponse, rows pageHistoryRevertRows, values int,
) error {
	response.Reverted = len(plan.Blocks) + len(plan.Fields) + rows.rows + values
	sight := newDatabaseValueSight(app, actorID)
	for _, kept := range plan.Kept {
		if place, propertyID, value := strings.Cut(kept.Field, "values."); value {
			rowID := firstNonempty(strings.TrimSuffix(place, "/"), response.Page.ID)
			if shown, err := sight.shows(rowID, propertyID); err != nil {
				return err
			} else if !shown {
				continue
			}
		}
		response.Kept = append(response.Kept, kept)
	}
	fields := map[string]bool{}
	for name := range plan.Fields {
		fields[pageHistoryRevertFieldOf(name)] = true
	}
	counts := pageHistoryRevertCounts{
		Values: rows.cells + values, Fields: len(fields), RowsReturned: rows.returned, RowNames: []string{},
	}
	for id, target := range plan.Blocks {
		switch now := plan.Current[id]; {
		case !target.Present:
			counts.BlocksRemoved++
		case !now.Present:
			counts.BlocksReturned++
		default:
			counts.BlocksChanged++
		}
	}
	named := []string{}
	for _, place := range rows.places() {
		away := slices.SortedStableFunc(slices.Values(rows.restores[place].rowsAway), func(left, right databaseRowPageAuthority) int {
			return strings.Compare(left.Position, right.Position)
		})
		for _, row := range away {
			if counts.RowsRemoved++; len(named) < pageHistoryRevertRowNames {
				named = append(named, row.RowID)
			}
		}
	}
	titles := databaseRowPageTitles(app, named)
	closer := readerCloser(app, actorID)
	for _, rowID := range named {
		counts.RowNames = append(counts.RowNames, pageTitleAsReadBy(app, closer, rowID, titles[rowID]))
	}
	response.Counts = counts
	return nil
}

// planDatabaseRowPageValuesBack is how many of a database page's own values
// go back (revertDatabaseRowPageValues), those it keeps named in the plan.
func planDatabaseRowPageValuesBack(app core.App, actorID, rowID string, plan *pageHistoryRevertPlan) (int, error) {
	stored, err := plan.storedRowValues()
	if err != nil || len(stored) == 0 {
		return 0, err
	}
	if rowPage, err := isDatabaseRowPageRoom(app, rowID); err != nil {
		return 0, err
	} else if !rowPage {
		keepPageHistoryRevertGoneValues(plan, "", workspaceExportSortedKeys(stored))
		return 0, nil
	}
	_, values, left, err := databaseRowPageValuesBack(app, actorID, rowID, stored)
	if err != nil {
		return 0, err
	}
	left.keep(plan)
	return len(values), nil
}

// storedRowValues are a database page's own values to take back, as stored.
func (plan *pageHistoryRevertPlan) storedRowValues() (map[string]pageHistoryRowValue, error) {
	stored := make(map[string]pageHistoryRowValue, len(plan.RowValues))
	for propertyID, raw := range plan.RowValues {
		value := pageHistoryRowValue{}
		if len(raw) > 0 && string(raw) != "null" {
			if err := json.Unmarshal(raw, &value); err != nil {
				return nil, err
			}
		}
		stored[propertyID] = value
	}
	return stored, nil
}

// pageHistoryRevertValuesLeft are the values of a database page's own that
// stay, by property: gone are those whose property is gone since, relations
// those left as the database's (page_history_revert_relations.go), and
// notAllowed those the person may not change (leaveUneditableRowValues).
type pageHistoryRevertValuesLeft struct {
	gone, relations, notAllowed []string
}

// keep names them in the plan.
func (left pageHistoryRevertValuesLeft) keep(plan *pageHistoryRevertPlan) {
	keepPageHistoryRevertGoneValues(plan, "", left.gone)
	keepPageHistoryRevertValues(plan, "", left.relations, pageHistoryRevertDatabase)
	keepPageHistoryRevertValues(plan, "", left.notAllowed, pageHistoryRevertNotAllowed)
}

// databaseRowPageValuesBack are a database page's own values as they go back
// now, beside those that stay.
func databaseRowPageValuesBack(
	app core.App, actorID, rowID string, stored map[string]pageHistoryRowValue,
) (databaseRowPageAuthority, map[string]graphRowValue, pageHistoryRevertValuesLeft, error) {
	left := pageHistoryRevertValuesLeft{}
	current, holder, err := databaseRowPageMutationAuthorization(app, actorID, rowID, permissionWorkspaceWrite)
	if err != nil {
		return current, nil, left, err
	}
	values, gone, err := databaseRowPageRevertValues(app, current, stored)
	if err != nil {
		return current, nil, left, err
	}
	left.gone = gone
	if left.relations, err = leavePageHistoryRelations(app, actorID, current, holder, values); err != nil || len(values) == 0 {
		return current, values, left, err
	}
	left.notAllowed, err = leaveUneditableRowValues(newDatabaseValueSight(app, actorID), rowID, values)
	return current, values, left, err
}
