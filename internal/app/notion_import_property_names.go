package app

import (
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// The names an imported database's properties take. Notion keeps two names
// apart that differ in a space at an end alone ("Note" and "Note "), which in
// Leafen are one: the second takes a number, as a property made with a name
// another has does (distinctDatabasePropertyName). They are told apart
// where the database is read, so its scan, its plan, its formulas and its run
// name each the same (2026-12-23: a run gave a database two "Note").

// notionImportPropertyNames are the names a database's properties take, by
// the keys it lists them by; the first in the keys' order keeps its name.
func notionImportPropertyNames(properties map[string]notionProviderProperty) map[string]string {
	names, own, taken := make(map[string]string, len(properties)), map[string]bool{}, make(map[string]bool, len(properties))
	for key, property := range properties {
		names[key] = notionImportPropertyName(key, property)
		taken[names[key]] = true
	}
	for _, key := range slices.Sorted(maps.Keys(properties)) {
		if own[names[key]] {
			names[key] = distinctDatabasePropertyName(names[key], taken)
			taken[names[key]] = true
		}
		own[names[key]] = true
	}
	return names
}

// notionImportPropertyName is the name an imported property takes where no
// other of its database has it.
func notionImportPropertyName(key string, property notionProviderProperty) string {
	name := strings.TrimSpace(property.Name)
	if name == "" {
		name = strings.TrimSpace(key)
	}
	if utf8.RuneCountInString(name) > maxGraphIdentifierLength {
		name = string([]rune(name)[:maxGraphIdentifierLength])
	}
	return name
}
