package app

import (
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A text cell's mentions name what not everyone who reads the cell may open,
// and each reader reads them by what they may (graphCellAsRead). A value of
// another type has no such place: an option's name is one word for everyone
// who reads the database, whoever changed the type, though they could open
// the page themselves. So a text made another type is read by its own words
// alone, its mentions of pages, databases, people and dates left out:
// "before @Plan after" makes the option "before  after", a cell holding a
// mention alone is left empty, and "one, @Plan, two" makes one and two. A
// text made a date takes the first date it mentions. A relation made another
// type is its pages' mentions in the same way, and so is left empty.
//
// Nothing is lost by that. A relation made a relation again has its links
// (database_property_conversion_relation.go). What a cell's text was made of
// — its mentions, its links and its formatting — is kept beside its value as
// the type changes (migration 1004), so the property made text again, by an
// undo or by hand, has the same mentions, closed to whom they were closed. A
// cell changed before that was kept has its words alone.

// databasePropertyConversionOwnWords is a text cell's value without the words
// of its mentions, the value itself where it mentions nothing.
func databasePropertyConversionOwnWords(value databasePropertyConversionStored) json.RawMessage {
	if _, text := databasePropertyConversionTextTypes[value.valueType]; !text {
		return value.value
	}
	mentions := false
	words := strings.Builder{}
	for _, span := range databasePropertyConversionSpans(value.spans) {
		switch span.Mention {
		case "page", "database", "person", "date", graphTemplateMention:
			mentions = true
		default:
			words.WriteString(span.Text)
		}
	}
	if !mentions {
		return value.value
	}
	encoded, err := json.Marshal(strings.TrimSpace(words.String()))
	if err != nil {
		return nil
	}
	return encoded
}

// databasePropertyConversionSpans is what a cell's text is made of, nil for
// plain words.
func databasePropertyConversionSpans(raw json.RawMessage) []graphTextSpan {
	spans := []graphTextSpan{}
	if len(raw) == 0 || json.Unmarshal(raw, &spans) != nil || len(spans) == 0 {
		return nil
	}
	return spans
}

// databasePropertyConversionMentionedDate is the first date a text cell
// mentions, as a date cell's value; nil for none.
func databasePropertyConversionMentionedDate(value databasePropertyConversionStored) (json.RawMessage, error) {
	if _, text := databasePropertyConversionTextTypes[value.valueType]; !text {
		return nil, nil
	}
	for _, span := range databasePropertyConversionSpans(value.spans) {
		start, read := databasePropertyConversionDate(span.Date)
		if span.Mention != "date" || !read {
			continue
		}
		date := map[string]any{"start": start}
		if end, read := databasePropertyConversionDate(span.DateEnd); read {
			date["end"] = end
		}
		if span.DateTimeZone != "" {
			date["timeZone"] = span.DateTimeZone
		}
		return json.Marshal(date)
	}
	return nil, nil
}

func ensureNativePropertyConversionCellSpansSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_database_property_conversion_cells}}
		ADD COLUMN [[spans]] TEXT NOT NULL DEFAULT ''`).Execute(); err != nil {
		return err
	}
	return validateNativePropertyConversionCellSpansSchema(app)
}

func validateNativePropertyConversionCellSpansSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_database_property_conversion_cells')
		WHERE [[name]] = 'spans' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
