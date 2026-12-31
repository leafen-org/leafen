package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Row-level triggers (docs/app-platform.md 11): an app's data-change event
// may name one of its data sources, the properties whose change it waits
// for, and conditions on the row's values; a change outside them doesn't
// queue its worker.

// appEventRowMatches says the change is to a row of the event's data
// source that meets its conditions; err is what it decides on not read.
func appEventRowMatches(app core.App, installID, tenancy string, event appManifestEvent, input eventWebhookEventInput) (bool, error) {
	if event.DataSource == "" {
		return true, nil
	}
	var sourceID string
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_rows}} WHERE [[id]] = {:row} AND [[workspace_id]] = {:workspace}`).
		Bind(dbx.Params{"row": input.EntityID, "workspace": input.WorkspaceID}), &sourceID); err != nil || sourceID == "" {
		return false, err
	}
	spec, known, err := appDataSourceSpec(app, installID, tenancy, event.DataSource, sourceID)
	if err != nil || !known {
		return false, err
	}
	// The event names columns and options as the app wrote them.
	written := appDataWritten(spec)
	properties := map[string]struct{ id, kind, config string }{}
	rows := []struct {
		ID     string `db:"id"`
		Name   string `db:"name"`
		Type   string `db:"type"`
		Config string `db:"config"`
	}{}
	if err := queryAll(app.DB().NewQuery(`SELECT [[id]], [[name]], [[type]], [[config]] FROM {{leafen_database_properties}}
		WHERE [[data_source_id]] = {:source} AND `+databasePropertyNotTrashedSQL("[[id]]")).
		Bind(dbx.Params{"source": sourceID}), &rows); err != nil {
		return false, err
	}
	for _, row := range rows {
		properties[appDataWrittenName(written, row.Name)] = struct{ id, kind, config string }{row.ID, row.Type, appDataWrittenConfig(row.Config, written)}
	}
	if len(event.Properties) > 0 && input.Type == eventWebhookPropertiesUpdated {
		changed, _ := input.Data["updated_properties"].([]any)
		touched := false
		for _, name := range event.Properties {
			if property, ok := properties[name]; ok {
				for _, field := range changed {
					touched = touched || field == "values."+property.id
				}
			}
		}
		if !touched {
			return false, nil
		}
	}
	for _, condition := range event.Where {
		property, ok := properties[condition.Property]
		if !ok {
			return false, nil
		}
		value := appEventRowValueText(app, input.EntityID, property.id, property.kind, property.config)
		switch {
		case condition.Equals != nil && value != strings.TrimSpace(*condition.Equals),
			condition.NotEquals != nil && value == strings.TrimSpace(*condition.NotEquals),
			condition.Empty != nil && (value == "") != *condition.Empty:
			return false, nil
		}
	}
	return true, nil
}

// appEventRowValueText is a row's value as it reads: options by name.
func appEventRowValueText(app core.App, rowID, propertyID, kind, config string) string {
	// dropped read: a value that couldn't be read reads as none, which an app's condition of it takes for empty.
	ahead, _ := databaseCellsAhead(app, nil, []string{rowID})
	cell, converting := ahead[databaseCellKey{rowID, propertyID}]
	raw := string(cell.Value)
	if !converting {
		// dropped read: as above, one that couldn't be read is none.
		_, _ = queryRow(app.DB().NewQuery(`SELECT [[value]] FROM {{leafen_database_row_values}} WHERE [[row_id]] = {:row} AND [[property_id]] = {:property}`).
			Bind(dbx.Params{"row": rowID, "property": propertyID}), &raw)
	}
	if raw == "" {
		if kind == graphValueTypeCheckbox {
			return "false"
		}
		return ""
	}
	var value any
	if json.Unmarshal([]byte(raw), &value) != nil {
		return ""
	}
	options := struct {
		Options []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"options"`
	}{}
	_ = json.Unmarshal([]byte(config), &options)
	named := func(id any) any {
		for _, option := range options.Options {
			if option.ID == id {
				return option.Name
			}
		}
		return id
	}
	switch typed := value.(type) {
	case string:
		value = named(typed)
	case []any:
		for index := range typed {
			typed[index] = named(typed[index])
		}
	case map[string]any:
		if len(typed) == 0 {
			return ""
		}
	}
	return strings.TrimSpace(databaseQueryValueText(value))
}

// appWorkspaceTenancy names the organization of one of the app's
// workspaces, none for a workspace that isn't one.
func appWorkspaceTenancy(app core.App, installID, workspaceID string) (string, error) {
	tenancy := ""
	_, err := queryRow(app.DB().NewQuery(`SELECT [[tenancy_key]] FROM {{leafen_app_workspaces}} WHERE [[install_id]] = {:install} AND [[workspace_id]] = {:workspace}`).
		Bind(dbx.Params{"install": installID, "workspace": workspaceID}), &tenancy)
	return tenancy, err
}
