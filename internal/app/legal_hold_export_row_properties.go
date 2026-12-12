package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A legal hold keeps a database's row with the values it holds — its status,
// dates, people and the rest — and the hold's export carries them with the
// row's page, in the Public API's page properties form ({name: {"id",
// "type", <type>: value}}). They are read for no one: a hold keeps every value
// whoever may read it, so no value is left out for a reader's access and a
// mention or a related page reads whether or not a reader could open it. A
// formula's or a rollup's result is not kept: it is worked out from the kept
// values when read, by who reads and on which day, so neither goes out. An
// organization's evidence export carries a row's values the same way.

// legalHoldRowPageProperties is, of the pages (pageIDs) that are a
// database's rows, each row's kept values by its page's ID; a page that is
// no row has none.
func legalHoldRowPageProperties(app core.App, pageIDs []string) (map[string]map[string]any, error) {
	result := map[string]map[string]any{}
	if len(pageIDs) == 0 {
		return result, nil
	}
	// A row whose database is in the trash is kept too.
	authorities, err := readDatabaseRowPageAuthorities(app, pageIDs, "1 = 1")
	if err != nil {
		return nil, err
	}
	for _, authority := range authorities {
		stored, err := loadStoredNotionDatabaseRowPageProperties(app, authority)
		if err != nil {
			return nil, err
		}
		properties := make(map[string]any, len(stored))
		for _, property := range stored {
			value, kept, err := legalHoldKeptPropertyValue(app, authority, property)
			if err != nil {
				return nil, err
			}
			if !kept {
				continue
			}
			if _, duplicate := properties[property.Name]; duplicate {
				return nil, errNotionDatabaseRowPageProjectionInvalid
			}
			properties[property.Name] = value
		}
		result[authority.RowID] = properties
	}
	return result, nil
}

// legalHoldKeptPropertyValue is one property's kept value in the row, as
// legalHoldRowPageProperties reads it; false for a formula or a rollup.
func legalHoldKeptPropertyValue(
	app core.App, authority databaseRowPageAuthority, stored storedNotionDatabaseRowPageProperty,
) (map[string]any, bool, error) {
	propertyType := normalizeNotionDatabaseRowPagePropertyType(stored.Type)
	officialType := notionDatabaseRowPageOfficialPropertyType(propertyType)
	kept := func(value any) (map[string]any, bool, error) {
		return map[string]any{"id": stored.publicID(), "type": officialType, officialType: value}, true, nil
	}
	switch propertyType {
	case graphValueTypeFormula, graphValueTypeRollup:
		return nil, false, nil
	case graphValueTypeTitle, graphValueTypeRichText:
		// The words as kept, a mention by the name it shows.
		text, err := notionDatabaseRowPageStringValue(stored)
		if err != nil {
			return nil, false, err
		}
		if spans := databaseStoredSpans(stored.Spans.String); len(spans) > 0 {
			text, _ = spansAsRead(nil, spans)
		}
		return kept(notionPageTitleRichText(text))
	case graphValueTypeRelation:
		related := []string{}
		if stored.Value.Valid && json.Unmarshal([]byte(stored.Value.String), &related) != nil {
			return nil, false, errNotionDatabaseRowPageProjectionInvalid
		}
		pages := make([]map[string]any, 0, len(related))
		for _, rowID := range related {
			id, own := rowPageOwnPublicID(rowID)
			if !own {
				id = rowID
			}
			pages = append(pages, map[string]any{"id": id})
		}
		value, _, err := kept(pages)
		value["has_more"] = false
		return value, true, err
	case graphValueTypeFiles:
		return legalHoldKeptFiles(stored, kept)
	case graphValueTypeLocation:
		// Leafen's own kind, which the Public API doesn't name: as kept.
		var value any
		if stored.Value.Valid && json.Unmarshal([]byte(stored.Value.String), &value) != nil {
			return nil, false, errNotionDatabaseRowPageProjectionInvalid
		}
		return kept(value)
	}
	// The rest read the same for every reader: a person and the row's maker
	// by their IDs alone, a date without a zone on the server's clock.
	authorization := notionDatabaseRowPageAuthorization{
		Identity:  notionOAuthBearerIdentity{WorkspaceID: authority.WorkspaceID},
		Authority: authority,
	}
	projected, err := projectNotionDatabaseRowPageProperty(app, authorization, stored, nil, false, nil)
	if err != nil {
		return nil, false, err
	}
	return projected.PageValue, true, nil
}

// legalHoldKeptFiles is a files value as kept: a link by its address, an
// uploaded file by what the server keeps of it, not an address that lapses.
func legalHoldKeptFiles(
	stored storedNotionDatabaseRowPageProperty, kept func(any) (map[string]any, bool, error),
) (map[string]any, bool, error) {
	files := []map[string]any{}
	if stored.Value.Valid {
		items, err := parseGraphFileValueItems(json.RawMessage(stored.Value.String))
		if err != nil {
			return nil, false, errNotionDatabaseRowPageProjectionInvalid
		}
		for _, item := range items {
			if item.Source == graphExternalFileSource {
				files = append(files, map[string]any{
					"name": item.Name, "type": "external", "external": map[string]any{"url": item.URL},
				})
				continue
			}
			files = append(files, map[string]any{"name": item.Name, "type": "file", "file": map[string]any{
				"file_id": item.FileID, "size": item.Size, "content_type": item.ContentType, "sha256": item.SHA256,
			}})
		}
	}
	return kept(files)
}
