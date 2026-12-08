package app

import (
	"encoding/json"
	"strings"

	"golang.org/x/text/currency"
	"golang.org/x/text/language"
)

// A template of Leafen's own (databaseStarterTemplate.Own) reads as a
// database a person makes by hand in their language and region, where
// Notion's starters keep their US forms in every language (seen 2026-12-07
// in Korean, two tabs: the projects template's 03/24/2025, "Done" and
// US$50,000.00). Its dates carry no format, so they show in the language's
// full form; its words take the catalogs' own words first (the Korean
// status "완료", as a status made by hand, not the starters' "Done"); and
// its amounts are in the currency of the region the person's language tag
// names or most likely means ("ko" Korea's won, "en-GB" the pound).

// databaseStarterOwnLabelPrefix keys a word a language says otherwise in
// Leafen's own templates than in Notion's (the catalogs' "ownWords" group).
const databaseStarterOwnLabelPrefix = "own:"

// databaseStarterOwnWords are a language's words for a template of Leafen's
// own: its own words over the shared ones.
func databaseStarterOwnWords(labels map[string]string) map[string]string {
	if len(labels) == 0 {
		return labels
	}
	own := make(map[string]string, len(labels))
	for source, word := range labels {
		if !strings.HasPrefix(source, databaseStarterOwnLabelPrefix) {
			own[source] = word
		}
	}
	for source, word := range labels {
		if english, ok := strings.CutPrefix(source, databaseStarterOwnLabelPrefix); ok {
			own[english] = word
		}
	}
	return own
}

// databaseStarterRegionCurrency is the number format of the currency of the
// region a language tag names, or most likely means; none for one Leafen's
// number formats lack or a tag it can't read.
func databaseStarterRegionCurrency(tag string) string {
	parsed, err := language.Parse(strings.TrimSpace(tag))
	if err != nil {
		return ""
	}
	unit, confidence := currency.FromTag(parsed)
	if confidence == language.No {
		return ""
	}
	code := strings.ToLower(unit.String())
	for name, format := range databaseFormulaCurrencyFormats {
		if format.code == code {
			return name
		}
	}
	return ""
}

// localizeDatabaseStarterCurrency puts a template's amounts in the region's
// currency: each number property in a currency takes the one the language
// tag's region uses.
func localizeDatabaseStarterCurrency(template *databaseStarterTemplate, tag string) error {
	format := databaseStarterRegionCurrency(tag)
	if format == "" {
		return nil
	}
	for index, property := range template.Properties {
		if property.Type != graphValueTypeNumber || len(property.Config) == 0 {
			continue
		}
		config := map[string]any{}
		if json.Unmarshal(property.Config, &config) != nil {
			return databaseStarterInvalid()
		}
		current, _ := config["numberFormat"].(string)
		if _, inCurrency := databaseFormulaCurrencyFormats[current]; !inCurrency || current == format {
			continue
		}
		config["numberFormat"] = format
		encoded, err := json.Marshal(config)
		if err != nil {
			return err
		}
		template.Properties[index].Config = encoded
	}
	return nil
}
