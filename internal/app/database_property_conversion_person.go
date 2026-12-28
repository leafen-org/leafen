package app

import (
	"encoding/json"
	"strings"
)

// People made text stay linked to their people: each is a mention of the
// person ("@name"), apart by commas, so the text still says who and a change
// back to people reads them again. Made any other type, people leave the
// cell empty (databasePropertyConversionMentionedByText), but for a
// relation, which reads their names, apart by ", ". Text made people reads the people it mentions, and
// only them: a name typed as words names no one.

// peopleText is a people cell's text: its mentions' words for text, its
// names for a relation.
func (conversion *databasePropertyConversion) peopleText(raw json.RawMessage) (string, error) {
	ids := []string{}
	if json.Unmarshal(raw, &ids) != nil {
		return "", errNotionDatabaseRowPageProjectionInvalid
	}
	if conversion.to == graphValueTypeRichText {
		var text strings.Builder
		for _, span := range conversion.personSpans(raw) {
			text.WriteString(span.Text)
		}
		return text.String(), nil
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if name := conversion.personName(id); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", "), nil
}

// personSpans gives people made text as person mentions joined by ",",
// leaving out a person whose name can't be read.
func (conversion *databasePropertyConversion) personSpans(raw json.RawMessage) []graphTextSpan {
	ids := []string{}
	if json.Unmarshal(raw, &ids) != nil {
		return nil
	}
	spans := []graphTextSpan{}
	for _, id := range ids {
		name := conversion.personName(id)
		if name == "" {
			continue
		}
		if len(spans) > 0 {
			spans = append(spans, graphTextSpan{Text: ","})
		}
		spans = append(spans, graphTextSpan{Text: "@" + name, Mention: "person", UserID: id})
	}
	if len(spans) == 0 {
		return nil
	}
	return spans
}

func (conversion *databasePropertyConversion) personName(id string) string {
	if conversion.names.Person == nil {
		return ""
	}
	return conversion.names.Person(id)
}

// readsMentions reports whether a cell of valueType made the target reads
// what the cell names rather than its words: a relation the pages it names,
// people the people it mentions. A cell already of the target's type keeps
// itself.
func (conversion *databasePropertyConversion) readsMentions(valueType string) bool {
	return databasePropertyConversionMentioned(conversion.to) && valueType != conversion.to
}

// databasePropertyConversionMentioned reports whether a cell made this type
// reads what it names.
func databasePropertyConversionMentioned(valueType string) bool {
	return valueType == graphValueTypeRelation || valueType == graphValueTypePerson
}

// MentionedFrom gives a cell made a relation or people what it names now
// (RelationFrom, PeopleFrom).
func (conversion *databasePropertyConversion) MentionedFrom(raw, spans json.RawMessage) (json.RawMessage, error) {
	if conversion.to == graphValueTypePerson {
		return conversion.PeopleFrom(spans)
	}
	return conversion.RelationFrom(raw, spans)
}

// PeopleFrom gives a cell made people the people its text mentions, each
// once in the order first mentioned, leaving out one whose account can't be
// read. A cell that mentions no one is left empty.
func (conversion *databasePropertyConversion) PeopleFrom(spans json.RawMessage) (json.RawMessage, error) {
	parsed := []graphTextSpan{}
	_ = json.Unmarshal(spans, &parsed)
	ids, seen := []string{}, map[string]bool{}
	for _, span := range parsed {
		if span.Mention != "person" || span.UserID == "" || seen[span.UserID] {
			continue
		}
		seen[span.UserID] = true
		if conversion.personName(span.UserID) != "" {
			ids = append(ids, span.UserID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return json.Marshal(ids)
}
