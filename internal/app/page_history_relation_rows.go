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
			if value.Type != graphValueTypeRelation {
				continue
			}
			ids := []string{}
			if json.Unmarshal(value.Value, &ids) != nil {
				continue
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
				if _, err := authorizeDatabaseRowPageRecord(app, readerID, row, pageAccessRoleView); isPermissionDenied(err) {
					continue
				} else if err != nil {
					return err
				}
				titles[id] = databaseRowPageTitle(app, id)
				icons[id] = pageHistoryRelationRowIconWire{Icon: row.Icon, IconType: row.IconType}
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
