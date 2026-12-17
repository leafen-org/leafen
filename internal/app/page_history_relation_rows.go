package app

import (
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// pageHistoryRelationRows names the rows a version's relations point at for
// its reader, those they can open, and says how each one's icon draws: a
// version shows them by name, as a cell does, never by their ids, each with
// the icon its chip draws in the table — its own, or a page's, an empty one
// while its body holds nothing. A
// related row is seldom in the reader's page list, where the preview read
// its icon from before, and drew every one without its own as a page with
// something in it.
func pageHistoryRelationRows(
	app core.App, readerID string, response *pageHistorySnapshotResponse,
) (map[string]string, map[string]pageHistoryRelationRowIconWire, error) {
	const limit = 500
	titles := map[string]string{}
	icons := map[string]pageHistoryRelationRowIconWire{}
	name := func(values map[string]pageHistoryRowValue) error {
		for _, value := range values {
			if err := nameRelationRows(app, readerID, value, titles, icons, limit); err != nil {
				return err
			}
		}
		return nil
	}
	if err := name(response.Values); err != nil {
		return nil, nil, err
	}
	for _, database := range response.databaseTables() {
		for _, row := range database.Rows {
			if err := name(row.Values); err != nil {
				return nil, nil, err
			}
		}
	}
	ids := make([]string, 0, len(icons))
	for id := range icons {
		ids = append(ids, id)
	}
	contents, err := pageContentsByID(app, ids)
	if err != nil {
		return nil, nil, err
	}
	for id, icon := range icons {
		icon.HasContent = contents[id]
		icons[id] = icon
	}
	return titles, icons, nil
}

// relationValueRowTitles names for its reader the rows the relation values
// among values point at, those they can open: a row's update in the inbox
// says by name the pages its relation gained and lost, as the page's updates
// tab does from its versions (database_row_change_notices.go). None where
// no value names a row they can open.
func relationValueRowTitles(app core.App, readerID string, values ...pageHistoryRowValue) (map[string]string, error) {
	const limit = 100
	titles := map[string]string{}
	icons := map[string]pageHistoryRelationRowIconWire{}
	for _, value := range values {
		if err := nameRelationRows(app, readerID, value, titles, icons, limit); err != nil {
			return nil, err
		}
	}
	if len(titles) == 0 {
		return nil, nil
	}
	return titles, nil
}

// nameRelationRows adds to titles and icons the rows a relation value points
// at that the reader can open, up to limit in all; a row gone, in the trash
// — which a relation's reads leave out (database_row_trash_relations.go) —
// or closed to them is left out. A value of another kind names none.
func nameRelationRows(
	app core.App, readerID string, value pageHistoryRowValue,
	titles map[string]string, icons map[string]pageHistoryRelationRowIconWire, limit int,
) error {
	if value.Type != graphValueTypeRelation {
		return nil
	}
	ids := []string{}
	if json.Unmarshal(value.Value, &ids) != nil {
		return nil
	}
	for _, id := range ids {
		if _, known := titles[id]; known || len(titles) >= limit {
			continue
		}
		row, err := loadDatabaseRowPageAuthority(app, id)
		if errors.Is(err, errDatabaseRowPageNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if row.TrashedAt != 0 {
			continue
		}
		if _, err := authorizeDatabaseRowPageRecord(app, readerID, row, pageAccessRoleView); isPermissionDenied(err) {
			continue
		} else if err != nil {
			return err
		}
		titles[id] = databaseRowPageTitle(app, id)
		icons[id] = pageHistoryRelationRowIconWire{Icon: row.Icon, IconType: row.IconType}
	}
	return nil
}
