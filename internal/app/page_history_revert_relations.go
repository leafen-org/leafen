package app

import (
	"encoding/json"
	"sort"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Restoring a version and reverting a connection's changes take a relation
// value back as they take back any other value, through the page holding its
// database, so a two-way relation's other side follows as it does every
// change of it: the rows the value names again come back on the other side,
// and those it no longer names come off it — a database page's own restore
// and revert, and those of the rows of a page's databases, alike — added,
// replaced and cleared values, the other database on another page
// following. A relation goes
// back only where the person may change its database's page, as its values
// route asks; where they may only change the database page itself, it stays
// as it is (a revert names it as a database's own). The rows a value named
// that are deleted for good since are left out of it, as such a row leaves
// every relation, and a row in the trash stays named, as the trash keeps a
// relation's rows, to read again once the row is back (its other side
// names the restored row while in the trash); a value naming
// a row the person can't open, which its cell doesn't hold now, can't go
// back, and stays as it is too. Restoring a version, of a database page or of
// a page with its databases, used to leave every relation as it was, and a
// revert left a relation the connection changed so, its other side too.

// pageHistoryValueRestorable is whether a restore or revert takes a value of
// the type back: what the database computes is left as it is; a relation,
// which a person writes, is not one.
func pageHistoryValueRestorable(valueType string) bool {
	return !databaseRowPageComputedValueTypes[valueType] || valueType == graphValueTypeRelation
}

// pageHistoryRevertRowValues are a row's values for the properties the
// reverted versions edited, as they were before them, its relations among
// them.
func pageHistoryRevertRowValues(row *pageHistoryRevertRow) (map[string]graphRowValue, error) {
	return pageHistoryRowRestoreValues(row.Types, row.Before)
}

// pageHistoryRelationsDiffer is whether a relation among values differs from
// the row's now, so it has rows to ready.
func pageHistoryRelationsDiffer(values map[string]graphRowValue, now map[string]pageHistoryRowValue) bool {
	for propertyID, value := range values {
		if value.Type != graphValueTypeRelation {
			continue
		}
		current, has := now[propertyID]
		if !pageHistoryRowValueSame(value, current, has) {
			return true
		}
	}
	return false
}

// leavePageHistoryUnreachableRelations readies the relation values a restore
// or revert writes on the page holding their database (holder, as the person
// reaches it): it leaves out of each the rows deleted for good since, and
// takes out and answers, sorted, those naming a row the person can't open
// that their cell (now) doesn't hold.
func leavePageHistoryUnreachableRelations(
	app core.App, actorID string, holder pageAuthorization,
	values map[string]graphRowValue, now map[string]pageHistoryRowValue,
) ([]string, error) {
	targets := map[string]struct{}{}
	for _, value := range values {
		if value.Type != graphValueTypeRelation {
			continue
		}
		for _, rowID := range graphRelationRowIDs(value.Value) {
			targets[rowID] = struct{}{}
		}
	}
	if len(targets) == 0 {
		return nil, nil
	}
	named, err := loadRelationTargetRows(app, targets)
	if err != nil {
		return nil, err
	}
	hidden, err := relationTargetRowsHidden(app, actorID, named, false)
	if err != nil {
		return nil, err
	}
	there := make(map[string]relationTargetReference, len(named))
	for _, target := range named {
		there[target.ID] = target
	}
	access := newRelationTargetPageAccess(app, actorID, holder, holder.Page.Id)
	unreachable := []string{}
	for propertyID, value := range values {
		if value.Type != graphValueTypeRelation {
			continue
		}
		held := map[string]bool{}
		for _, rowID := range graphRelationRowIDs(now[propertyID].Value) {
			held[rowID] = true
		}
		ids := graphRelationRowIDs(value.Value)
		kept, reachable := make([]string, 0, len(ids)), true
		for _, rowID := range ids {
			target, found := there[rowID]
			if !found {
				continue
			}
			if !held[rowID] && (target.Owner != holder.Workspace.OwnerID || hidden[rowID] ||
				target.PageID != holder.Page.Id && !access.readable(target.PageID)) {
				reachable = false
			}
			kept = append(kept, rowID)
		}
		if access.failed != nil {
			return nil, access.failed
		}
		switch {
		case !reachable:
			unreachable = append(unreachable, propertyID)
			delete(values, propertyID)
		case len(kept) == 0:
			value.Value = graphRowValueCleared
			values[propertyID] = value
		case len(kept) < len(ids):
			encoded, err := json.Marshal(kept)
			if err != nil {
				return nil, err
			}
			value.Value = encoded
			values[propertyID] = value
		}
	}
	sort.Strings(unreachable)
	return unreachable, nil
}

// leavePageHistoryRelations readies a database page's own relation values a
// restore or revert writes, as leavePageHistoryUnreachableRelations readies
// them: whoever may change the row writes its relations
// (planDatabaseRowPageValues).
func leavePageHistoryRelations(
	app core.App, actorID string, authority databaseRowPageAuthority, holder pageAuthorization,
	values map[string]graphRowValue,
) ([]string, error) {
	relations := false
	for _, value := range values {
		relations = relations || value.Type == graphValueTypeRelation
	}
	if !relations {
		return nil, nil
	}
	now, err := readPageHistoryRowValuesNow(app, authority.RowID)
	if err != nil {
		return nil, err
	}
	return leavePageHistoryUnreachableRelations(app, actorID, holder, values, now)
}
