package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A version's databases restored (page_history_database_content_restore.go)
// take back their rows' values as they were then, their relations among them
// (page_history_revert_relations.go), those taken away since back from the
// trash and those made since to it.

// planPageHistoryRowRestore plans each row the version had back to its
// values then, and the rows made since to the trash, as actorID restores them.
func planPageHistoryRowRestore(
	app core.App, plan *pageHistoryDatabaseRestore, actorID, owner, pageID string, types map[string]string, then *pageHistoryThen,
) error {
	held, err := then.rowsOf(app, plan.sourceID)
	if err != nil {
		return err
	}
	rows := []struct {
		databaseRowPageAuthority
		TrashedAt int64  `db:"trashed_at"`
		Root      string `db:"root_row_id"`
		Deleting  int    `db:"deleting"`
		MadeThen  bool   `db:"made_then"`
		TrashThen bool   `db:"trash_then"`
		AwayThen  bool   `db:"away_then"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[row]].[[id]] AS [[row_id]], [[row]].[[owner]], [[row]].[[workspace_id]],
			[[row]].[[page_id]] AS [[container_page_id]], [[row]].[[data_source_id]], [[row]].[[position]],
			[[row]].[[subitem_parent_id]], [[row]].[[created]],
			COALESCE([[trash]].[[trashed_at]],0) AS [[trashed_at]], COALESCE([[trash]].[[root_row_id]],'') AS [[root_row_id]],
			COALESCE([[trash]].[[deleting]],0) AS [[deleting]],
			` + pageHistoryRowMadeThenSQL("[[row]]") + ` AS [[made_then]],
			` + pageHistoryRowInTrashThenSQL("[[trash]]") + ` AS [[trash_then]],
			` + databaseRowAwayAtSQL("[[row]].[[id]]") + ` AS [[away_then]]
		FROM {{leafen_database_rows}} AS [[row]]
		LEFT JOIN {{leafen_database_row_trash}} AS [[trash]] ON [[trash]].[[row_id]]=[[row]].[[id]]
		WHERE [[row]].[[owner]]={:owner} AND [[row]].[[page_id]]={:pageId} AND [[row]].[[data_source_id]]={:sourceId}
		ORDER BY [[row]].[[position]],[[row]].[[id]]
	`).Bind(held.params(dbx.Params{"owner": owner, "pageId": pageID, "sourceId": plan.sourceID})).All(&rows); err != nil {
		return err
	}
	current := map[string]map[string]pageHistoryRowValue{}
	cells := []struct {
		RowID      string `db:"row_id"`
		PropertyID string `db:"property_id"`
		Type       string `db:"type"`
		Value      string `db:"value"`
		Spans      string `db:"spans"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[value]].[[row_id]],[[value]].[[property_id]],[[value]].[[type]],[[value]].[[value]],[[value]].[[spans]]
		FROM {{leafen_database_row_values}} AS [[value]]
		JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]]=[[value]].[[row_id]]
		WHERE [[row]].[[page_id]]={:pageId} AND [[row]].[[data_source_id]]={:sourceId}
	`).Bind(dbx.Params{"pageId": pageID, "sourceId": plan.sourceID}).All(&cells); err != nil {
		return err
	}
	for _, cell := range cells {
		if current[cell.RowID] == nil {
			current[cell.RowID] = map[string]pageHistoryRowValue{}
		}
		current[cell.RowID][cell.PropertyID] = pageHistoryRowValue{
			Type: cell.Type, Value: json.RawMessage(cell.Value), Spans: json.RawMessage(cell.Spans),
		}
	}
	backRoots := map[string]struct{}{}
	// A row the person may not change by hand — its own sharing closes it to
	// them, or gives it to read — stays as it is: a closed one made since used
	// to go to the trash with the others, and one whose values were to come
	// back stopped the restore. One they read is told where the version would
	// have changed it (page_history_restore_stays.go), as are the values.
	access, err := loadDatabaseRowAccess(app, actorID, []string{plan.sourceID})
	if err != nil {
		return err
	}
	// The page as the person restoring it reaches it, read once a relation
	// has rows to ready.
	var reached *pageAuthorization
	holder := func() (pageAuthorization, error) {
		if reached == nil {
			authorization, err := authorizePageBody(app, actorID, pageID, permissionWorkspaceWrite)
			if err != nil {
				return pageAuthorization{}, err
			}
			reached = &authorization
		}
		return *reached, nil
	}
	sight := newDatabaseValueSight(app, actorID)
	stays := func(rowID string) {
		plan.kept = append(plan.kept, pageHistoryRevertKept{Field: rowID, Reason: pageHistoryRevertNotAllowed})
	}
	for _, row := range rows {
		if access.hides(row.RowID) {
			continue
		}
		closed := access.readOnly(row.RowID)
		if row.MadeThen && row.TrashThen {
			continue
		}
		// Made since, or in trash at the version and back since: the version had it away.
		if !row.MadeThen || row.AwayThen {
			if row.TrashedAt == 0 && closed {
				stays(row.RowID)
			} else if row.TrashedAt == 0 {
				plan.rowsAway = append(plan.rowsAway, row.databaseRowPageAuthority)
			}
			continue
		}
		if row.TrashedAt != 0 {
			if row.Deleting != 0 {
				continue
			}
			if closed || access.readOnly(row.Root) {
				stays(row.RowID)
				continue
			}
			if _, listed := backRoots[row.Root]; !listed {
				backRoots[row.Root] = struct{}{}
				plan.rowsBack = append(plan.rowsBack, row.Root)
			}
		}
		valuesThen, err := pageHistoryRowValuesAt(app, row.RowID, then.At)
		if err != nil {
			return err
		}
		values, err := pageHistoryRowRestoreValues(types, valuesThen)
		if err != nil {
			return err
		}
		if closed {
			if differs, err := pageHistoryRowValuesSeenDiffer(sight, row.RowID, values, current[row.RowID]); err != nil {
				return err
			} else if differs {
				stays(row.RowID)
			}
			continue
		}
		kept, err := leavePageHistoryRestoredValues(app, sight, holder, row.RowID, values, current[row.RowID])
		if err != nil {
			return err
		}
		plan.kept = append(plan.kept, kept...)
		if pageHistoryRowValuesDiffer(values, current[row.RowID]) {
			plan.rows = append(plan.rows, graphOperation{Kind: graphOperationKindUpsertRow, Row: &graphDatabaseRow{
				ID: row.RowID, DataSourceID: plan.sourceID, SubitemParentID: optionalDatabaseRowParent(row.SubitemParentID),
				Position: row.Position, Values: values,
			}})
		}
	}
	return nil
}

// pageHistoryRowRestoreValues are a row's values for the properties the
// version had, as they were then: none where it had none.
func pageHistoryRowRestoreValues(types map[string]string, then map[string]pageHistoryRowValue) (map[string]graphRowValue, error) {
	values := map[string]graphRowValue{}
	for propertyID, valueType := range types {
		if !pageHistoryValueRestorable(valueType) {
			continue
		}
		cell, found := then[propertyID]
		value := graphRowValue{Type: valueType, Value: graphRowValueCleared}
		if found && cell.Type == valueType && len(cell.Value) > 0 {
			value.Value = cell.Value
			if len(cell.Spans) > 0 && json.Unmarshal(cell.Spans, &value.Spans) != nil {
				return nil, errDatabaseRowPageValuesInvalid
			}
		}
		values[propertyID] = value
	}
	return values, nil
}

// pageHistoryRowValuesDiffer is whether any of a row's values to restore
// differs from its value now.
func pageHistoryRowValuesDiffer(values map[string]graphRowValue, now map[string]pageHistoryRowValue) bool {
	for propertyID, value := range values {
		current, has := now[propertyID]
		if !pageHistoryRowValueSame(value, current, has) {
			return true
		}
	}
	return false
}

func pageHistoryRowValueSame(value graphRowValue, current pageHistoryRowValue, has bool) bool {
	empty := func(raw json.RawMessage) bool {
		return len(raw) == 0 || pageHistorySameJSON(string(raw), "null") || pageHistorySameJSON(string(raw), `""`) ||
			pageHistorySameJSON(string(raw), "[]")
	}
	if !has || empty(current.Value) {
		return empty(value.Value)
	}
	if current.Type != value.Type || !pageHistorySameJSON(string(current.Value), string(value.Value)) {
		return false
	}
	spans, _ := json.Marshal(value.Spans)
	if len(value.Spans) == 0 {
		spans = nil
	}
	return empty(current.Spans) && len(spans) == 0 || pageHistorySameJSON(string(current.Spans), string(spans))
}
