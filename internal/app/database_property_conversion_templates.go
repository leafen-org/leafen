package app

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's templates hold values of its properties for the rows made from
// them, and a value they hold changes type with its property as a row's does,
// by the same rules: a template's date is its text once the property is text,
// its option one of several, "15개" the number 15, and nothing where a row's
// would be. They are few, so the type's own change converts them all. Before,
// they kept the value of the old type, and every row made from the template
// was made without it.
//
// What a template held is kept with the conversion under the template's ID,
// marked as one (templateConversionCell).

func templateConversionCell(templateID string) string { return "!template:" + templateID }

type databaseTemplateHeldValues struct {
	ID         string `db:"id"`
	Properties string `db:"properties_json"`
	Spans      string `db:"property_spans_json"`
}

// convertDatabaseTemplateValues gives the templates of a conversion's
// database what it makes of the values they hold for its property, and keeps
// what they held (convertHeldPropertyValues).
func convertDatabaseTemplateValues(app core.App, history databasePropertyConversionHistory, reader *databasePropertyConversionReader, settled bool) error {
	conversion := history.conversion
	templates := []databaseTemplateHeldValues{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[properties_json]], [[property_spans_json]] FROM {{leafen_database_templates}}
		WHERE [[data_source_id]]={:dataSourceId} ORDER BY [[id]]`).
		Bind(dbx.Params{"dataSourceId": conversion.DataSourceID}).All(&templates); err != nil || len(templates) == 0 {
		return err
	}
	byCell, held := map[string]databaseTemplateHeldValues{}, []heldPropertyValue{}
	for _, template := range templates {
		value := heldPropertyValue{Cell: templateConversionCell(template.ID),
			Value: templateValuesByProperty([]byte(template.Properties))[conversion.PropertyID],
			Spans: templateValuesByProperty([]byte(template.Spans))[conversion.PropertyID]}
		byCell[value.Cell] = template
		held = append(held, value)
	}
	converted, err := convertHeldPropertyValues(app, history, reader, held, settled)
	if err != nil {
		return err
	}
	for _, value := range converted {
		// A template's value and what is kept of it, both or neither.
		if err := inWorkspaceImportSavepoint(app, func() error {
			if err := writeConvertedTemplateValue(app, conversion.PropertyID, byCell[value.Cell], value.Value, value.Spans); err != nil {
				return err
			}
			return keepDatabasePropertyConversionCells(app, value.turn)
		}); err != nil {
			return err
		}
	}
	return nil
}

// writeConvertedTemplateValue puts a property's converted value in a
// template, none where it is nil, with what its text is made of. Whoever has
// the template open reads it again before they change it
// (announceTemplateValuesTurned).
func writeConvertedTemplateValue(app core.App, propertyID string, template databaseTemplateHeldValues, value json.RawMessage, spans []graphTextSpan) error {
	properties, formatted := templateValuesByProperty([]byte(template.Properties)), templateValuesByProperty([]byte(template.Spans))
	if properties == nil {
		return nil
	}
	if formatted == nil {
		formatted = map[string]json.RawMessage{}
	}
	_, held := properties[propertyID]
	if value == nil && !held {
		return nil
	}
	delete(properties, propertyID)
	delete(formatted, propertyID)
	if value != nil {
		properties[propertyID] = value
	}
	if len(spans) > 0 {
		encoded, err := json.Marshal(spans)
		if err != nil {
			return err
		}
		formatted[propertyID] = encoded
	}
	propertiesJSON, propertiesErr := json.Marshal(properties)
	spansJSON, spansErr := json.Marshal(formatted)
	if err := errors.Join(propertiesErr, spansErr); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_database_templates}}
		SET [[properties_json]]={:properties}, [[property_spans_json]]={:spans}, [[updated_at]]={:now} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"properties": string(propertiesJSON), "spans": string(spansJSON), "id": template.ID,
			"now": time.Now().UTC().Format(time.RFC3339Nano)}).Execute(); err != nil {
		return err
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_database_toolbar_template_state}}
		SET [[authority_revision]]=[[authority_revision]]+1 WHERE [[template_id]]={:id}`).Bind(dbx.Params{"id": template.ID}).Execute()
	return err
}

// convertTemplateValuesLeftBehind converts, once, what templates hold from a
// type their property had before the servers from here on convert it with the
// property: of each property whose last change of type is still kept, by that
// change's rules. One changed longer ago stays as it was, its rows made
// without it. So does one whose settings or record don't read: it is said in
// the log, and keeps no server from starting; only a database that fails
// does.
func convertTemplateValuesLeftBehind(app core.App) error {
	conversions := []storedDatabasePropertyConversion{}
	if err := app.DB().NewQuery(databasePropertyConversionSelect + ` AS [[conversion]]
		WHERE [[status]]='completed' AND EXISTS (SELECT 1 FROM {{leafen_database_templates}} AS [[template]]
				WHERE [[template]].[[data_source_id]]=[[conversion]].[[data_source_id]]
					AND instr([[template]].[[properties_json]], [[conversion]].[[property_id]]) > 0)
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_property_conversions}} AS [[later]]
				WHERE [[later]].[[property_id]]=[[conversion]].[[property_id]]
					AND ([[later]].[[created_at]],[[later]].[[id]]) > ([[conversion]].[[created_at]],[[conversion]].[[id]]))
		ORDER BY [[id]]`).All(&conversions); err != nil {
		return err
	}
	for _, conversion := range conversions {
		err := guardedError(app, "template values left behind", func() error { return convertTemplateValuesLeftBy(app, conversion) })
		if storageFailure(err) {
			return err
		}
		if err != nil {
			app.Logger().Warn("a property's templates keep the values of the type it had: they couldn't be converted",
				append([]any{"propertyId", conversion.PropertyID, "conversionId", conversion.ID}, diagnosticCauseAttributes(err)...)...)
		}
	}
	return nil
}

func convertTemplateValuesLeftBy(app core.App, conversion storedDatabasePropertyConversion) error {
	property, exists, err := loadDatabasePropertyRecord(app, conversion.PageID, conversion.PropertyID)
	if err != nil || !exists || property.Type != conversion.ToType {
		return err
	}
	history, err := loadDatabasePropertyConversionHistory(app, conversion)
	if err != nil {
		return err
	}
	reader, err := newDatabasePropertyConversionReader(app, history, property.Config)
	if err != nil {
		return err
	}
	return convertDatabaseTemplateValues(app, history, reader, true)
}

// linkDatabaseTemplateTexts links a URL, an email or a phone a template holds
// for a property made text, as the change links its rows'
// (linkDatabaseTextCells).
func linkDatabaseTemplateTexts(app core.App, dataSourceID, propertyID string) error {
	templates := []databaseTemplateHeldValues{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[properties_json]], [[property_spans_json]] FROM {{leafen_database_templates}}
		WHERE [[data_source_id]]={:dataSourceId} AND instr([[properties_json]], {:propertyId}) > 0`).
		Bind(dbx.Params{"dataSourceId": dataSourceID, "propertyId": propertyID}).All(&templates); err != nil {
		return err
	}
	for _, template := range templates {
		value := templateValuesByProperty([]byte(template.Properties))[propertyID]
		if _, formatted := templateValuesByProperty([]byte(template.Spans))[propertyID]; formatted || strings.TrimSpace(string(value)) == "" {
			continue
		}
		if linked := databasePropertyTextLinkSpans(value); linked != nil {
			if err := writeConvertedTemplateValue(app, propertyID, template, value, linked); err != nil {
				return err
			}
		}
	}
	return nil
}
