package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A row page opened away from its database works out its rollups and the
// formulas that read through its relations over the rows those relations
// name, as its database's view does. A reader whose share is the row page
// alone reads no more of the related databases than the rows shared with
// them, so the page's read gives, for each related row it names
// (databaseRowPageRelatedPages), its values and its database's properties as
// that reader may read them — what the rules on those properties keep from
// them is left out, as the row's own values are (redactDatabaseRowPage). A
// reader of the related databases has them in their own read too; a rollup
// over these rows' own relations reads no further than they.

// fillDatabaseRowPageRelatedValues gives the related rows of a row page read
// their values and the snapshot their databases' properties.
func fillDatabaseRowPageRelatedValues(app core.App, principalID string, snapshot *databaseRowPageSnapshot) error {
	settings := newSettingsSight(app, principalID)
	bySource := map[string][]int{}
	order := []string{}
	for index, page := range snapshot.RelatedPages {
		if _, seen := bySource[page.DataSourceID]; !seen {
			order = append(order, page.DataSourceID)
		}
		bySource[page.DataSourceID] = append(bySource[page.DataSourceID], index)
	}
	for _, source := range order {
		indexes := bySource[source]
		authority, err := loadDatabaseRowPageAuthority(app, snapshot.RelatedPages[indexes[0]].ID)
		if err != nil {
			return err
		}
		properties, err := loadDatabaseRowPagePropertyWires(app, authority)
		if err != nil {
			return err
		}
		ids := make([]string, 0, len(indexes))
		for _, index := range indexes {
			ids = append(ids, snapshot.RelatedPages[index].ID)
		}
		settings.values.pages = ids
		values, err := databaseRowPageRelatedRowValues(app, authority, ids)
		if err != nil {
			return err
		}
		reader, err := newDatabasePropertyAccessReaderOfRows(app, principalID, []string{source}, ids)
		if err != nil {
			return err
		}
		for _, index := range indexes {
			page := &snapshot.RelatedPages[index]
			row := map[string]any{"id": page.ID, "values": values[page.ID]}
			if reader != nil {
				related, err := loadDatabaseRowPageAuthority(app, page.ID)
				if err != nil {
					return err
				}
				row["createdBy"] = related.CreatedBy
				if err := reader.redactRowItem(source, row); err != nil {
					return err
				}
			}
			if page.Values, err = json.Marshal(row["values"]); err != nil {
				return err
			}
		}
		shown := properties[:0]
		for _, property := range properties {
			if reader != nil && reader.restricted(source, property.ID) {
				visible, err := reader.propertyShown(source, property.ID)
				if err != nil {
					return err
				}
				if !visible {
					continue
				}
			}
			if property.Config, err = settings.rawPropertyConfig(source, property.ID, property.Type, property.Config); err != nil {
				return err
			}
			shown = append(shown, property)
		}
		if snapshot.RelatedProperties == nil {
			snapshot.RelatedProperties = map[string][]databaseRowPagePropertyWire{}
		}
		snapshot.RelatedProperties[source] = shown
	}
	return nil
}

// databaseRowPageRelatedRowValues reads rows of one database as a row page
// reads its own (loadDatabaseRowPageValues), row by row.
func databaseRowPageRelatedRowValues(app core.App, authority databaseRowPageAuthority, ids []string) (map[string]map[string]any, error) {
	stored, err := loadGraphRowValues(app, authority.OwnerID, authority.ContainerPageID, append([]string(nil), ids...))
	if err != nil {
		return nil, err
	}
	if stored, err = graphRowValuesShown(app, stored); err != nil {
		return nil, err
	}
	values := make(map[string]map[string]any, len(ids))
	for _, id := range ids {
		values[id] = map[string]any{}
	}
	for _, value := range stored {
		var decoded any
		if err := json.Unmarshal([]byte(value.Value), &decoded); err != nil {
			return nil, err
		}
		cell := map[string]any{"type": value.Type, "value": decoded}
		if spans := databaseStoredSpans(value.Spans); len(spans) > 0 {
			cell["spans"] = spans
		}
		if row := values[value.RowID]; row != nil {
			row[value.PropertyID] = cell
		}
	}
	return values, nil
}
