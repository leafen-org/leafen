// Package appwords says what an app's screen words lack. An app keeps its
// screen's words in ui/locales/<language>.json, a JSON object a language,
// named by the languages Leafen speaks; English's is the original, which
// stands in for a word or a language the app lacks — on the app platform
// (the SDK's words(), sdk/platform/ui/leafen.js) and in a page plugin alike
// (sdk/app). `leafen app build` and `validate` say what the words lack
// without refusing the app: what is missing reads English.
package appwords

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Languages are the languages Leafen speaks, by the codes its screens
// name them (contracts/auth-wire.json's account languages).
var Languages = []string{"ko", "en", "ja", "zh-Hans", "zh-Hant", "es", "fr", "de", "pt-BR", "pt-PT", "it", "nl", "sv", "da",
	"nb", "fi", "pl", "cs", "sk", "hu", "ro", "el", "hr", "sr", "sl", "bg", "uk", "ru", "ar", "he", "fa", "ur", "hi", "bn", "ta", "te",
	"mr", "gu", "kn", "pa", "ml", "ne", "si", "vi", "th", "id", "ms", "fil", "my", "km", "tr", "az", "kk", "uz", "sw", "am", "af", "ha"}

// pluralForm ends a word's key that is one of its plural forms (count_one,
// count_other): a language has the word when it has any of its forms.
var pluralForm = regexp.MustCompile(`_(zero|one|two|few|many|other)$`)

// languageTag is how a field's keys look when it is given by language.
var languageTag = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// Notes say what is wrong with an app's words: words a language hasn't of
// English's, files and names no one reads, and the fields of its manifest (named
// manifestName) given by language in fewer languages than the screen's
// words. Nothing for an app whose screen keeps no words in ui/locales.
func Notes(folder, manifestName string, manifest map[string]any) []string {
	dir := filepath.Join(folder, "ui", "locales")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	notes := []string{}
	tables := map[string]map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		code := strings.TrimSuffix(name, ".json")
		if !slices.Contains(Languages, code) {
			notes = append(notes, fmt.Sprintf("ui/locales/%s isn't named by one of the languages Leafen speaks (%s), so no one reads it",
				name, listed(Languages, 8)))
			continue
		}
		table := map[string]any{}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err == nil {
			err = json.Unmarshal(raw, &table)
		}
		if err != nil {
			notes = append(notes, fmt.Sprintf("ui/locales/%s doesn't read as a JSON object (%v), so %s reads English", name, err, code))
			continue
		}
		if note := dottedNote("ui/locales/"+name, table); note != "" {
			notes = append(notes, note)
		}
		tables[code] = wordKeys(table)
	}
	english, hasEnglish := tables["en"]
	if !hasEnglish {
		notes = append(notes, "ui/locales/en.json is missing: English's words are what every other language falls back to")
	}
	for _, code := range Languages {
		keys, held := tables[code]
		if !held || code == "en" || !hasEnglish {
			continue
		}
		lacks := []string{}
		for key := range english {
			if !keys[key] {
				lacks = append(lacks, key)
			}
		}
		if len(lacks) > 0 {
			sort.Strings(lacks)
			notes = append(notes, fmt.Sprintf("ui/locales/%s.json lacks %d of English's %d words, which read English: %s", code, len(lacks), len(english), listed(lacks, 5)))
		}
	}
	return append(notes, manifestLanguageNotes(manifestName, manifest, tables)...)
}

// Spoken says how many of Leafen's languages an app's screen has words in,
// where it hasn't them all; "" for one that has, or keeps none.
func Spoken(folder string) string {
	missing := []string{}
	for _, code := range Languages {
		if info, err := os.Stat(filepath.Join(folder, "ui", "locales", code+".json")); err != nil || info.IsDir() {
			missing = append(missing, code)
		}
	}
	if len(missing) == 0 || len(missing) == len(Languages) {
		return ""
	}
	return fmt.Sprintf("ui/locales has %d of the %d languages Leafen speaks; the screen reads English in %s. An app for Leafen's list of apps has them all.",
		len(Languages)-len(missing), len(Languages), listed(missing, 8))
}

// wordKeys are a table's words by their keys, a table within it by dots
// (status.waiting), a word's plural forms as the word.
func wordKeys(table map[string]any) map[string]bool {
	keys := map[string]bool{}
	var walk func(node map[string]any, prefix string)
	walk = func(node map[string]any, prefix string) {
		for key, value := range node {
			if inner, ok := value.(map[string]any); ok {
				walk(inner, prefix+key+".")
				continue
			}
			keys[prefix+pluralForm.ReplaceAllString(key, "")] = true
		}
	}
	walk(table, "")
	return keys
}

// manifestLanguageNotes says which of the manifest's fields given by
// language — its name, description, changes, why, an action's or a block's
// name … — lack languages the screen's words have, the fields that lack the
// same ones together.
func manifestLanguageNotes(manifestName string, manifest map[string]any, tables map[string]map[string]bool) []string {
	fields := map[string][]string{}
	order := []string{}
	var walk func(node any, at string)
	walk = func(node any, at string) {
		switch value := node.(type) {
		case map[string]any:
			if byLanguage(value) {
				lacks := []string{}
				for _, code := range Languages {
					if _, words := tables[code]; words && value[code] == nil {
						lacks = append(lacks, code)
					}
				}
				if len(lacks) > 0 {
					key := strings.Join(lacks, " ")
					if _, seen := fields[key]; !seen {
						order = append(order, key)
					}
					fields[key] = append(fields[key], at)
				}
				return
			}
			names := make([]string, 0, len(value))
			for name := range value {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				if at == "" && name == "storage" {
					continue
				}
				walk(value[name], strings.TrimPrefix(at+"."+name, "."))
			}
		case []any:
			for index, each := range value {
				walk(each, at+"["+strconv.Itoa(index)+"]")
			}
		}
	}
	walk(manifest, "")
	notes := []string{}
	for _, key := range order {
		lacks := strings.Fields(key)
		notes = append(notes, fmt.Sprintf("%s's %s lack%s %d of the languages the screen's words are in (%s), which read English",
			manifestName, strings.Join(fields[key], ", "), map[bool]string{true: "s"}[len(fields[key]) == 1], len(lacks), listed(lacks, 8)))
	}
	return notes
}

// byLanguage says whether a field is given by language: English's and
// others', each a text.
func byLanguage(field map[string]any) bool {
	if _, english := field["en"].(string); !english {
		return false
	}
	for key, value := range field {
		if _, text := value.(string); !text || !languageTag.MatchString(key) {
			return false
		}
	}
	return true
}

// listed names the first of some items, and how many more there are.
func listed(items []string, most int) string {
	if len(items) <= most {
		return strings.Join(items, ", ")
	}
	return strings.Join(items[:most], ", ") + " and " + strconv.Itoa(len(items)-most) + " more"
}
