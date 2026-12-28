package app

import (
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Text made a URL, an email or a phone keeps its cells as they are
// (database_property_alike_type_change.go), but for a cell that mentions a
// page, a person or a date: those types have no mentions, and their words
// aren't the cell's own, as in every other type text is made
// (database_property_conversion_mentions.go). Such cells alone are
// converted, each kept as it was, so the property made text again — by an
// undo or by hand, after other types too — mentions what it did.

// databasePropertyTextMentioned is true of a cell made of a mention, its
// spans the column an expression names.
const databasePropertyTextMentioned = `[[spans]] LIKE '%"mention"%'`

// databasePropertyTextMentionedCell is true of a text cell made of a mention,
// written as the mentioning cells' index holds them
// (databaseRowMentionCellsIndex), so a read by it finds them there.
const databasePropertyTextMentionedCell = `[[type]] = '` + graphValueTypeRichText + `' AND ` + databasePropertyTextMentioned

// databasePropertyTextAlike is whether a conversion is between text and a URL,
// an email or a phone, whose other cells stay as they are.
func databasePropertyTextAlike(from, to string) bool {
	_, fromText := databasePropertyConversionTextTypes[from]
	_, toText := databasePropertyConversionTextTypes[to]
	return fromText && toText && from != to
}

// databasePropertyTextMentionsConverted says whether a change between text
// and a URL, an email or a phone converts cells: text that mentions
// something — found among the property's mentioning cells alone
// (databaseRowMentionCellsIndex), however many cells the database holds —,
// or a URL made of such text while that is kept, or of dates or people, which
// left it empty and text mentions.
func databasePropertyTextMentionsConverted(app core.App, owner, pageID, propertyID, from, to string) (bool, error) {
	found := false
	query, params := "", dbx.Params{"owner": owner, "pageId": pageID, "propertyId": propertyID, "text": graphValueTypeRichText,
		"now": time.Now().UTC().UnixMilli()}
	switch {
	case from == graphValueTypeRichText && to != graphValueTypeRichText:
		query = `SELECT EXISTS (SELECT 1 FROM {{leafen_database_row_values}} INDEXED BY [[` + databaseRowMentionCellsIndex + `]]
			WHERE [[owner]]={:owner} AND [[page_id]]={:pageId} AND [[property_id]]={:propertyId}
			AND ` + databasePropertyTextMentionedCell + `)`
	case from != graphValueTypeRichText && to == graphValueTypeRichText:
		query = `SELECT EXISTS (SELECT 1 FROM {{leafen_database_property_conversions}} WHERE [[page_id]]={:pageId}
			AND [[property_id]]={:propertyId} AND [[from_type]] IN ({:text},{:date},{:person})
			AND [[to_type]] IN (SELECT [[value]] FROM json_each({:linked}))
			AND [[status]] IN ('completed', 'restored') AND [[expires_at]]>{:now})`
		linked, err := json.Marshal(databasePropertyLinkedTextTypes)
		if err != nil {
			return false, err
		}
		params["linked"], params["date"], params["person"] = string(linked), graphValueTypeDate, graphValueTypePerson
	default:
		return false, nil
	}
	err := app.DB().NewQuery(query).Bind(params).Row(&found)
	return found, err
}

// databasePropertyConversionCellsSQL is which of a property's cells a
// conversion reads: those of its source type and those stored alike, but
// between text and a URL, an email or a phone only those it changes.
func databasePropertyConversionCellsSQL(conversion storedDatabasePropertyConversion) (string, string, error) {
	types := databasePropertyTypesStoredAlike(conversion.FromType)
	narrowed := ""
	if databasePropertyTextAlike(conversion.FromType, conversion.ToType) {
		read := databasePropertyLinkedTextTypes
		if conversion.ToType != graphValueTypeRichText {
			read, narrowed = []string{graphValueTypeRichText}, ` AND [[cell]].`+databasePropertyTextMentioned
		}
		encoded, err := json.Marshal(read)
		if err != nil {
			return "", "", errors.Join(errNotionDatabaseRowPageProjectionInvalid, err)
		}
		types = string(encoded)
	}
	return types, narrowed, nil
}

// databasePropertyTextLinkSpans is a URL, an email or a phone made text: its
// value linked where it leads (linkDatabaseTextCells), nil for one that
// leads nowhere.
func databasePropertyTextLinkSpans(value json.RawMessage) []graphTextSpan {
	var text string
	if json.Unmarshal(value, &text) != nil {
		return nil
	}
	if href := databasePropertyTextLink(text); href != "" && validGraphTextLink(href) {
		return []graphTextSpan{{Text: text, Link: href}}
	}
	return nil
}
