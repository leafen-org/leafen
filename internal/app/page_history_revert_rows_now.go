package app

import (
	"encoding/json"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Reverting a connection's changes finds each row they changed where it is
// now: its database may have moved to another page since, its data source
// out to one, or the row into another database. Its change is made on the
// page holding its database now, by a person who may change that page; for
// one who may not, the row stays as it is, named as a database's own, which
// its own page undoes. The reverted page's history no longer sees a row
// whose database left it, so what the changes left a value as is read, past
// the last change of it the page saw, from the row's own history, which
// follows the row wherever it goes: a value goes back only while it still is
// so; another is kept, named as changed afterwards, as is a row someone put
// in the trash since and one no database holds now — its page taken out as a
// page of its own, or deleted for good. A revert after its database moved
// used to be refused for writing its rows on the page the database had left
// ("This ID is already used by content elsewhere."), and one after a row had
// left its database failed.

// pageHistoryRevertRowPlace is where a row's change is made: the page
// holding its database now, and its data source.
type pageHistoryRevertRowPlace struct {
	pageID, sourceID string
}

// pageHistoryRevertHolder is the page holding a database now as the person
// reaches it, and whether they may change it.
type pageHistoryRevertHolder struct {
	authorization pageAuthorization
	may           bool
}

// pageHistoryRevertHolderOf asks once a page whether the person may change
// the page holding a database now.
func pageHistoryRevertHolderOf(
	app core.App, actorID, holder string, asked map[string]pageHistoryRevertHolder,
) (pageHistoryRevertHolder, error) {
	if known, found := asked[holder]; found {
		return known, nil
	}
	authorization, err := authorizePageBody(app, actorID, holder, permissionWorkspaceWrite)
	if storageFailure(err) {
		return pageHistoryRevertHolder{}, err
	}
	asked[holder] = pageHistoryRevertHolder{authorization: authorization, may: err == nil}
	return asked[holder], nil
}

// pageHistoryRevertRowNow is a row as a revert finds it: its values now,
// and as the reverted changes left them by its own history.
type pageHistoryRevertRowNow struct {
	now, left map[string]pageHistoryRowValue
}

// readPageHistoryRevertRowNow reads a row's values now and as its history
// has them at the reverted changes' last moment of it.
func readPageHistoryRevertRowNow(app core.App, rowID string, at int64) (pageHistoryRevertRowNow, error) {
	left, err := pageHistoryRowValuesAt(app, rowID, at)
	if err != nil {
		return pageHistoryRevertRowNow{}, err
	}
	now, err := readPageHistoryRowValuesNow(app, rowID)
	return pageHistoryRevertRowNow{now: now, left: left}, err
}

// readPageHistoryRowValuesNow reads a row's stored values, by property.
func readPageHistoryRowValuesNow(app core.App, rowID string) (map[string]pageHistoryRowValue, error) {
	cells := []struct {
		PropertyID string `db:"property_id"`
		Type       string `db:"type"`
		Value      string `db:"value"`
		Spans      string `db:"spans"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[property_id]], [[type]], [[value]], [[spans]] FROM {{leafen_database_row_values}} WHERE [[row_id]]={:rowId}
	`).Bind(dbx.Params{"rowId": rowID}).All(&cells); err != nil {
		return nil, err
	}
	now := make(map[string]pageHistoryRowValue, len(cells))
	for _, cell := range cells {
		value := pageHistoryRowValue{Type: cell.Type, Value: json.RawMessage(cell.Value)}
		if cell.Spans != "" {
			value.Spans = json.RawMessage(cell.Spans)
		}
		now[cell.PropertyID] = value
	}
	return now, nil
}

// leftBy is a value as the reverted changes left it: as a later change of it
// found it, else as the row's own history has it at their last of it.
func (row pageHistoryRevertRowNow) leftBy(
	app core.App, rowID, propertyID string, of *pageHistoryRevertRow,
) (pageHistoryRowValue, error) {
	cell := of.Cells[propertyID]
	if cell == nil || cell.Left == nil && cell.At == of.At {
		return row.left[propertyID], nil
	}
	if cell.Left != nil {
		return *cell.Left, nil
	}
	left, err := pageHistoryRowValuesAt(app, rowID, cell.At)
	return left[propertyID], err
}

// anyChangedSince is whether any of the row's values is no longer as the
// reverted changes left it.
func (row pageHistoryRevertRowNow) anyChangedSince(app core.App, rowID string, of *pageHistoryRevertRow) (bool, error) {
	for propertyID := range unionKeys(row.now, row.left) {
		left, err := row.leftBy(app, rowID, propertyID, of)
		if err != nil {
			return false, err
		}
		current, has := row.now[propertyID]
		if !pageHistoryRowValuesAlike(left, current, has) {
			return true, nil
		}
	}
	return false, nil
}

// valuesBack are the values the reverted changes edited that go back, each
// as it was before them, and those kept, sorted, for reading otherwise since
// than they left them, or for being theirs from before changes kept what
// they replaced. One that is back already is neither.
func (row pageHistoryRevertRowNow) valuesBack(
	app core.App, rowID string, of *pageHistoryRevertRow,
) (map[string]graphRowValue, []string, error) {
	types, before := map[string]string{}, map[string]pageHistoryRowValue{}
	for propertyID, cell := range of.Cells {
		if cell.reverted {
			types[propertyID], before[propertyID] = cell.Type, cell.Before
		}
	}
	values, err := pageHistoryRowRestoreValues(types, before)
	if err != nil {
		return nil, nil, err
	}
	kept := []string{}
	for propertyID, value := range values {
		current, has := row.now[propertyID]
		untold := of.Cells[propertyID].untold
		if !untold && pageHistoryRowValueSame(value, current, has) {
			delete(values, propertyID)
			continue
		}
		left, err := row.leftBy(app, rowID, propertyID, of)
		if err != nil {
			return nil, nil, err
		}
		if untold || !pageHistoryRowValuesAlike(left, current, has) {
			kept = append(kept, propertyID)
			delete(values, propertyID)
		}
	}
	sort.Strings(kept)
	return values, kept, nil
}

// pageHistoryRowValuesAlike is whether two stored values read the same, an
// empty one as none.
func pageHistoryRowValuesAlike(left, current pageHistoryRowValue, has bool) bool {
	value := graphRowValue{Type: left.Type, Value: left.Value}
	if len(value.Value) == 0 {
		value.Value = graphRowValueCleared
	}
	if len(left.Spans) > 0 && json.Unmarshal(left.Spans, &value.Spans) != nil {
		return false
	}
	return pageHistoryRowValueSame(value, current, has)
}
