package app

import (
	"context"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1070: the table of all sprints made before its columns had widths of their
// own starts as one made now does (databaseSprintAllViewConfig), both dates
// of a sprint showing, in its owner's language. A column someone made wider
// or narrower stays as it is.

const nativeSprintTableWidthsChecksum = "2dc621ec3b349d8c133572948863f04b90b3095b1521bbcf13b20234a12a9951"

func giveSprintTablesTheirWidths(app core.App) error {
	sources := []string{}
	if err := app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_sprints}} ORDER BY [[data_source_id]]`).
		Column(&sources); err != nil {
		return err
	}
	for _, source := range sources {
		stored, found, err := loadDatabaseSprints(app, source)
		if err != nil {
			return err
		}
		views := databaseSprintViews{}
		if !found || json.Unmarshal([]byte(stored.ViewsJSON), &views) != nil || views.All == "" {
			continue
		}
		if err := giveSprintTableItsWidths(app, stored, views.All); err != nil {
			return err
		}
	}
	return nil
}

func giveSprintTableItsWidths(app core.App, stored storedDatabaseSprints, viewID string) error {
	properties := []struct {
		ID       string `db:"id"`
		Type     string `db:"type"`
		Function string `db:"counts"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[type]], CASE WHEN json_valid([[config]]) AND json_extract([[config]], '$.rollupLocked') = 1
			THEN COALESCE(json_extract([[config]], '$.rollupFunction'), '') ELSE '' END AS [[counts]]
		FROM {{leafen_database_properties}} WHERE [[data_source_id]] = {:source}
	`).Bind(dbx.Params{"source": stored.SprintsDataSourceID}).All(&properties); err != nil {
		return err
	}
	ids := databaseSprintPropertyIDs{Dates: stored.DatesPropertyID, Status: stored.StatusPropertyID}
	for _, property := range properties {
		switch {
		case property.Type == graphValueTypeTitle:
			ids.Name = property.ID
		case property.Function == "count" || property.Function == "count_values":
			ids.Total = property.ID
		case property.Function != "":
			ids.Completed = property.ID
		}
	}
	// dropped read: words' language only; unread, they are in English
	language, _ := accountLanguageCodeIn(context.Background(), app, stored.Owner)
	widths, _ := databaseSprintAllViewConfig(ids, language)["propertyWidths"].(map[string]int)
	delete(widths, "")
	start, err := json.Marshal(widths)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_database_views}}
		SET [[config]] = json_set([[config]], '$.propertyWidths',
			json(json_patch({:start}, COALESCE(json_extract([[config]], '$.propertyWidths'), '{}'))))
		WHERE [[id]] = {:view} AND [[data_source_id]] = {:source} AND json_valid([[config]]) AND json_type([[config]]) = 'object'
			AND COALESCE(json_type([[config]], '$.propertyWidths'), 'null') IN ('null', 'object')
	`).Bind(dbx.Params{"start": string(start), "view": viewID, "source": stored.SprintsDataSourceID}).Execute()
	return err
}

func validateSprintTableWidths(app core.App) error {
	for _, table := range []string{databaseSprintsTable, "leafen_database_views", "leafen_database_properties"} {
		if !app.HasTable(table) {
			return errors.New("sprint tables' widths: the table " + table + " is missing")
		}
	}
	return nil
}
