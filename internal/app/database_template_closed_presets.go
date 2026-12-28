package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The values a database's template gives its new pages show under the
// properties' access rules (database_property_access.go), as the database's
// pages do: its settings, the template opened as a page and a copy of it
// leave out those in a property whose values the reader doesn't see. A
// template names nobody a rule may let in by a person property. A change of
// a template sends its values together, those its writer reads: one they
// don't see stays as the template keeps it, whatever they send for it.

// closedTemplatePresets are the properties, among those the templates' values
// name, whose values the reader of the rules doesn't see.
func closedTemplatePresets(reader *databasePropertyAccessReader, dataSourceID string, presets ...map[string]json.RawMessage) (map[string]struct{}, error) {
	closed := map[string]struct{}{}
	for _, values := range presets {
		for propertyID := range values {
			if !reader.restricted(dataSourceID, propertyID) {
				continue
			}
			level, err := reader.level(dataSourceID, propertyID, nil)
			if err != nil {
				return nil, err
			}
			if !propertyAccessShowsValues(level) {
				closed[propertyID] = struct{}{}
			}
		}
	}
	return closed, nil
}

// templateValuesByProperty reads a template's values, or their formatting, by
// property; nothing of what isn't such, which its own checks refuse.
func templateValuesByProperty(raw []byte) map[string]json.RawMessage {
	values := map[string]json.RawMessage{}
	if json.Unmarshal(raw, &values) != nil {
		return nil
	}
	return values
}

// withoutTemplatePresets is a template's values, or their formatting, without
// those of the properties given.
func withoutTemplatePresets(raw string, closed map[string]struct{}) (string, error) {
	values := templateValuesByProperty([]byte(raw))
	dropped := false
	for propertyID := range closed {
		if _, there := values[propertyID]; there {
			delete(values, propertyID)
			dropped = true
		}
	}
	if !dropped {
		return raw, nil
	}
	encoded, err := json.Marshal(values)
	return string(encoded), err
}

// showTemplatePresets leaves out of a data source's templates the values the
// reader doesn't see.
func showTemplatePresets(app core.App, readerID, dataSourceID string, templates []storedDatabaseToolbarTemplate) error {
	if len(templates) == 0 {
		return nil
	}
	reader, err := newDatabasePropertyAccessReader(app, readerID, []string{dataSourceID})
	if err != nil || reader == nil {
		return err
	}
	for index := range templates {
		template := &templates[index]
		closed, err := closedTemplatePresets(reader, dataSourceID, templateValuesByProperty([]byte(template.Properties)))
		if err != nil {
			return err
		}
		if template.Properties, err = withoutTemplatePresets(template.Properties, closed); err != nil {
			return err
		}
		if template.PropertySpans, err = withoutTemplatePresets(template.PropertySpans, closed); err != nil {
			return err
		}
	}
	return nil
}

// keepClosedTemplatePresets is a change of a template with the values its
// writer doesn't see as the template keeps them, and the properties they are
// in. Nothing changes where the change gives no values.
func keepClosedTemplatePresets(
	app core.App, writerID, dataSourceID string, kept storedDatabaseToolbarTemplate, operation databaseToolbarConfigMutationOperation,
) (databaseToolbarConfigMutationOperation, map[string]struct{}, error) {
	given := templateValuesByProperty(operation.Properties)
	if writerID == "" || given == nil {
		return operation, nil, nil
	}
	reader, err := newDatabasePropertyAccessReader(app, writerID, []string{dataSourceID})
	if err != nil || reader == nil {
		return operation, nil, err
	}
	stored := templateValuesByProperty([]byte(kept.Properties))
	closed, err := closedTemplatePresets(reader, dataSourceID, stored, given)
	if err != nil || len(closed) == 0 {
		return operation, closed, err
	}
	put := func(values, stored map[string]json.RawMessage) (json.RawMessage, error) {
		for propertyID := range closed {
			delete(values, propertyID)
			if value, there := stored[propertyID]; there {
				values[propertyID] = value
			}
		}
		return json.Marshal(values)
	}
	if operation.Properties, err = put(given, stored); err != nil {
		return operation, nil, err
	}
	if spans := templateValuesByProperty(operation.PropertySpans); spans != nil {
		operation.PropertySpans, err = put(spans, templateValuesByProperty([]byte(kept.PropertySpans)))
	}
	return operation, closed, err
}

// refuseClosedTemplatePresets refuses values given a template by name in
// properties whose values their writer doesn't see.
func refuseClosedTemplatePresets(app core.App, writerID, dataSourceID string, values map[string]graphRowValue) error {
	reader, err := newDatabasePropertyAccessReader(app, writerID, []string{dataSourceID})
	if err != nil || reader == nil {
		return err
	}
	given := make(map[string]json.RawMessage, len(values))
	for propertyID, value := range values {
		given[propertyID] = value.Value
	}
	closed, err := closedTemplatePresets(reader, dataSourceID, given)
	if err == nil && len(closed) > 0 {
		return propertyAccessDeniedError()
	}
	return err
}
