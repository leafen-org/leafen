package app

import (
	"encoding/json"
	"strings"
)

// graphPropertyNamed says whether a property of valueType must have a name:
// every one but a database's title property, which may have none: one made
// through the API with its title property named "" keeps it so in its
// database and data source, the table heading that column with its icon
// alone, while renaming another property to "" is refused. A Notion move
// brings such a title over unnamed (2026-11-23: one database's unnamed title stopped a move of
// 15,747 things).
func graphPropertyNamed(valueType string) bool {
	return valueType != graphValueTypeTitle
}

// writtenPropertyName is a property's name as it was given: the spaces at its
// ends are the name's own, "Note" and "Note " two names, so a program that
// made one writes, filters and sorts by the same words. One of spaces alone
// is no name. A name typed on the screen, or read from a table's heading,
// loses its ends' spaces there, before it comes here.
func writtenPropertyName(name string) string {
	if strings.TrimSpace(name) == "" {
		return ""
	}
	return name
}

// notionDataSourceTitleRequest says whether a property a request makes is
// the title: a new source's title may be keyed "" and so unnamed, as
// Notion's API takes it.
func notionDataSourceTitleRequest(raw json.RawMessage) bool {
	object := map[string]json.RawMessage{}
	if json.Unmarshal(raw, &object) != nil {
		return false
	}
	_, title := object["title"]
	return title
}
