package app

import (
	"encoding/json"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databaseContainerPickerFirstProperties is a source's first three
// properties by their place, which a linked database's frame draws before its
// page is read (withLinkedSourceFrame in the web app).
func databaseContainerPickerFirstProperties(table string) string {
	return table + ".[[position]]," + table + ".[[id]]"
}

// databaseContainerPickerSketchProperties is the three a source's card sketch
// shows: its first three properties by their place after the title, which is
// there only when the source has fewer than three others, and then last.
func databaseContainerPickerSketchProperties(table string) string {
	return table + ".[[type]]='title'," + databaseContainerPickerFirstProperties(table)
}

// Read only property definitions of authorized cards: their first three, and
// the three their sketch shows. The thumbnail uses metadata and option
// examples, not private row content.
func fillDatabaseContainerPickerPreviews(app core.App, readerID string, closer func() searchMentionCloser, response *databaseContainerPickerResponse) error {
	ids := []string{}
	seen := map[string]bool{}
	for _, item := range response.Items {
		if !seen[item.DataSourceID] {
			ids = append(ids, item.DataSourceID)
			seen[item.DataSourceID] = true
		}
	}
	if len(ids) == 0 {
		return nil
	}
	encoded, _ := json.Marshal(ids)
	first, err := readDatabaseContainerPickerProperties(app, readerID, closer, string(encoded), databaseContainerPickerFirstProperties)
	if err != nil {
		return err
	}
	sketch, err := readDatabaseContainerPickerProperties(app, readerID, closer, string(encoded), databaseContainerPickerSketchProperties)
	if err != nil {
		return err
	}
	for index := range response.Items {
		response.Items[index].PreviewProperties = first[response.Items[index].DataSourceID]
		response.Items[index].SketchProperties = sketch[response.Items[index].DataSourceID]
	}
	return nil
}

// readDatabaseContainerPickerProperties reads each source's first three
// properties in order (one of the orders above, given the table it reads), by
// source, a button's steps as the list's reader reads them, but the deleted
// ones, and those closed to them, whose place no other takes.
func readDatabaseContainerPickerProperties(app core.App, readerID string, closer func() searchMentionCloser, ids string, order func(table string) string) (map[string][]graphProperty, error) {
	properties := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
		Type         string `db:"type"`
		Name         string `db:"name"`
		Position     string `db:"position"`
		Config       string `db:"config"`
	}{}
	if err := app.DB().NewQuery(`
  SELECT [[property]].[[id]],[[property]].[[data_source_id]],[[property]].[[type]],[[property]].[[name]],[[property]].[[position]],[[property]].[[config]]
  FROM json_each({:ids}) [[source]]
  JOIN {{leafen_data_sources}} [[definition]] ON [[definition]].[[id]]=[[source]].[[value]]
  JOIN json_each((SELECT json_group_array([[id]]) FROM (
   SELECT [[candidate]].[[id]] FROM {{leafen_database_properties}} [[candidate]]
   WHERE [[candidate]].[[owner]]=[[definition]].[[owner]] AND [[candidate]].[[page_id]] IN (SELECT [[definition]].[[page_id]] UNION ` + heldDatabaseBothPagesSQL("[[definition]].[[id]]") + `)
    AND [[candidate]].[[data_source_id]]=[[source]].[[value]] AND ` + databasePropertyNotTrashedSQL("[[candidate]].[[id]]") + `
   ORDER BY ` + order("[[candidate]]") + ` LIMIT 3
  ))) [[chosen]]
  JOIN {{leafen_database_properties}} [[property]] ON [[property]].[[id]]=[[chosen]].[[value]]
  ORDER BY [[source]].[[key]],` + order("[[property]]") + `
 `).Bind(dbx.Params{"ids": ids}).All(&properties); err != nil {
		return nil, err
	}
	bySource := map[string][]graphProperty{}
	settings := newSettingsSight(app, readerID)
	for _, property := range properties {
		if closed, err := settings.propertyClosed(property.ID, unnamed); err != nil {
			return nil, err
		} else if closed {
			continue
		}
		config, err := settings.rawPropertyConfig(property.DataSourceID, property.ID, property.Type, json.RawMessage(property.Config))
		if err != nil {
			return nil, err
		}
		bySource[property.DataSourceID] = append(bySource[property.DataSourceID],
			graphProperty{ID: property.ID, DataSourceID: property.DataSourceID, Type: property.Type, Name: property.Name,
				Position: property.Position, Config: propertyConfigAsRead(property.Type, config, closer)})
	}
	return bySource, nil
}
