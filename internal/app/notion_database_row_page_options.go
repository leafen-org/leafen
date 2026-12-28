package app

import (
	"encoding/json"
	"math/rand/v2"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// maxNotionDatabaseRowPageOptions is the most options one Notion API request
// names, Notion's own; a property holds more (Notion's grew to 130 as rows
// named new ones, seen 2026-10-13).
const maxNotionDatabaseRowPageOptions = 100

type notionDatabaseRowPageOption struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Color       string  `json:"color"`
	Description *string `json:"description,omitempty"`
	// A status option drawn in its group's color has none of its own, which
	// the API calls "default" (notionStatusOptionColorFromGroup).
	ColorFromGroup bool `json:"colorFromGroup,omitempty"`
}

var notionDatabaseRowPageOptionColors = map[string]struct{}{
	"default": {}, "gray": {}, "brown": {}, "orange": {}, "yellow": {},
	"green": {}, "blue": {}, "purple": {}, "pink": {}, "red": {},
}

// maxNotionAPIOptionNameRunes is the longest name an option a value names
// through the public API takes, as Notion's API refuses one past it ("name.length
// should be ≤ 2000", seen 2026-12-05 in its 2022-06-28 and 2025-09-03
// versions); the app and a CSV's new database keep longer ones whole.
const maxNotionAPIOptionNameRunes = 2000

// notionDatabaseRowPageNewOptionColors are the colors a new option takes
// (databaseNewOptionColor), in the order the web lists them (COLOR_NAMES,
// whose newOptionColor follows the same rule).
var notionDatabaseRowPageNewOptionColors = []string{
	"default", "gray", "brown", "orange", "yellow", "green", "blue", "purple", "pink", "red",
}

// databaseNewOptionColor is the color an option a value names first takes,
// beside the colors its property's options have (taken): one no option has
// yet, at random, and once all ten are taken any of them, "default" among
// them, as Notion colors one its API adds and one a change of type makes of
// a cell's text (seen 2026-12-01: a select of blue and red given nine new
// names through the API took the eight colors left, then gray; twelve values
// made a select took the ten colors, then default and gray).
func databaseNewOptionColor(taken []string) string {
	used := make(map[string]bool, len(taken))
	for _, color := range taken {
		used[color] = true
	}
	free := make([]string, 0, len(notionDatabaseRowPageNewOptionColors))
	for _, color := range notionDatabaseRowPageNewOptionColors {
		if !used[color] {
			free = append(free, color)
		}
	}
	if len(free) == 0 {
		free = notionDatabaseRowPageNewOptionColors
	}
	return free[rand.IntN(len(free))]
}

// databaseOptionColors are the colors a property's options have, as its
// settings keep them.
func databaseOptionColors(options []map[string]any) []string {
	colors := make([]string, 0, len(options))
	for _, option := range options {
		color, _ := option["color"].(string)
		colors = append(colors, color)
	}
	return colors
}

// databaseConfigOptionColors are the colors of a property's options as its
// config decodes them (map[string]any), those before a change's new ones.
func databaseConfigOptionColors(options []any) []string {
	colors := make([]string, 0, len(options))
	for _, raw := range options {
		option, _ := raw.(map[string]any)
		color, _ := option["color"].(string)
		colors = append(colors, color)
	}
	return colors
}

// notionDatabaseRowPageOptionValue is the option a select or a status sets
// as the row reads it (databaseValueAsRead): a status that sets none reads
// its default, as Notion's API gives it (seen 2026-11-08: "시작 전" on rows
// never set), and an option the property no longer has is not set. One the
// reader may not see is not set either, whatever the default.
func notionDatabaseRowPageOptionValue(property storedNotionDatabaseRowPageProperty) (string, error) {
	optionID, err := notionDatabaseRowPageStringValue(property)
	if err != nil || property.Closed {
		return "", err
	}
	stored, err := json.Marshal(optionID)
	if err != nil {
		return "", err
	}
	read := ""
	_ = json.Unmarshal(databaseValueAsRead(normalizeNotionDatabaseRowPagePropertyType(property.Type), property.Config, stored, ""), &read)
	return read, nil
}

// notionDatabaseRowPageOptions are a property's options as its values read
// them. One stored odd — made before its settings were checked
// (database_option_names.go), without an ID or a name, in a color that
// isn't one, or with an ID another has — never fails the property: one that
// can't be named is left out, an odd color reads as "default", and a second
// with an ID is left out, so its other options are still written and read
// (2026-11-26: one such option made every write of its column through MCP
// fail as Leafen's own failure, "try once more").
func notionDatabaseRowPageOptions(
	property storedNotionDatabaseRowPageProperty,
) ([]notionDatabaseRowPageOption, error) {
	config := struct {
		Options []json.RawMessage `json:"options"`
	}{}
	// A property may hold more options than one API request adds (100);
	// reading them never stops at that.
	if json.Unmarshal([]byte(property.Config), &config) != nil {
		return nil, errNotionDatabaseRowPageProjectionInvalid
	}
	options := make([]notionDatabaseRowPageOption, 0, len(config.Options))
	byID := make(map[string]struct{}, len(config.Options))
	for _, raw := range config.Options {
		option := notionDatabaseRowPageOption{}
		if json.Unmarshal(raw, &option) != nil {
			continue
		}
		option.ID = strings.TrimSpace(option.ID)
		option.Name = strings.TrimSpace(option.Name)
		option.Color = strings.TrimSpace(option.Color)
		if _, valid := notionDatabaseRowPageOptionColors[option.Color]; !valid || option.ColorFromGroup {
			option.Color = "default"
		}
		option.ColorFromGroup = false
		if _, duplicate := byID[option.ID]; duplicate || option.ID == "" || option.Name == "" {
			continue
		}
		byID[option.ID] = struct{}{}
		options = append(options, option)
	}
	return options, nil
}

func notionDatabaseRowPageOptionByID(
	options []notionDatabaseRowPageOption,
	id string,
) (notionDatabaseRowPageOption, bool) {
	for _, option := range options {
		if notionOptionIDNames(option.ID, id) {
			return option, true
		}
	}
	return notionDatabaseRowPageOption{}, false
}

// notionDatabaseRowPageRequestOption finds the option a select, status or
// multi-select value names: by id when it names one, else by name, in any
// case, as Notion finds it (databaseOptionNamed). A select or multi-select
// name no option has becomes a new option with a random color, as Notion adds
// one, and joins added; a status names an option it has. A missing option is
// refused naming what Notion's API names (seen 2026-11-10), in Leafen's
// words: the property's raw ID and the ID given for an ID, of a status too,
// and a status's name with the name given.
func notionDatabaseRowPageRequestOption(
	property storedNotionDatabaseRowPageProperty,
	raw json.RawMessage,
	added *[]databaseRowPageNewOption,
) (notionDatabaseRowPageOption, error) {
	input := struct {
		ID   *string `json:"id"`
		Name *string `json:"name"`
	}{}
	if json.Unmarshal(raw, &input) != nil || input.ID == nil && input.Name == nil {
		return notionDatabaseRowPageOption{}, notionDatabaseRowPageRequestInvalid(
			"database property %q option must contain exactly one of id or name", property.Name,
		)
	}
	options, err := notionDatabaseRowPageOptions(property)
	if err != nil {
		return notionDatabaseRowPageOption{}, err
	}
	for _, option := range *added {
		options = append(options, notionDatabaseRowPageOption{ID: option.ID, Name: option.Name, Color: option.Color})
	}
	nativeType := normalizeNotionDatabaseRowPagePropertyType(property.Type)
	if input.ID != nil {
		if option, found := notionDatabaseRowPageOptionByID(options, strings.TrimSpace(*input.ID)); found {
			return option, nil
		}
		return notionDatabaseRowPageOption{}, notionDatabaseRowPageRequestInvalid(
			"%s has no select option %s.", notionPropertyRawID(property.publicID()), strconvQuoteJS(*input.ID))
	}
	name := strings.TrimSpace(*input.Name)
	if option, found := databaseOptionNamed(options, name); found {
		return option, nil
	}
	// A name with a comma is refused before any other fault, as Notion's API
	// refuses it for a select, a multi-select and a status alike (measured
	// 2026-11-26).
	if err := notionOptionNameRefusal(notionDatabaseRowPageOfficialPropertyType(nativeType), property.Name, name); err != nil {
		return notionDatabaseRowPageOption{}, err
	}
	switch {
	case nativeType == graphValueTypeStatus:
		return notionDatabaseRowPageOption{}, notionDatabaseRowPageRequestInvalid(
			"The status has no option %s.", strconvQuoteJS(name))
	case name == "":
		return notionDatabaseRowPageOption{}, notionDatabaseRowPageRequestInvalid("database property %q option does not exist", property.Name)
	case utf8.RuneCountInString(name) > maxNotionAPIOptionNameRunes:
		return notionDatabaseRowPageOption{}, notionDatabaseRowPageRequestInvalid(
			"database property %q option name is too long", property.Name,
		)
	case len(*added) >= maxDatabaseRowPageNewOptions:
		return notionDatabaseRowPageOption{}, notionDatabaseRowPageRequestInvalid(
			"database property %q has too many options", property.Name,
		)
	}
	taken := make([]string, 0, len(options))
	for _, option := range options {
		taken = append(taken, option.Color)
	}
	option := databaseRowPageNewOption{ID: security.RandomString(15), Name: name, Color: databaseNewOptionColor(taken)}
	*added = append(*added, option)
	return notionDatabaseRowPageOption{ID: option.ID, Name: option.Name, Color: option.Color}, nil
}

// response is an option as a page's value gives it: Notion's names no
// description there (measured 2026-11-09), only its schema does.
func (option notionDatabaseRowPageOption) response() map[string]any {
	return map[string]any{"id": notionOptionPublicID(option.ID), "name": option.Name, "color": option.Color}
}

// notionOptionNameRefusal refuses a new option's name holding a comma, as
// Notion's API does for select, multi-select and status options alike
// (measured 2026-11-09 and 2026-11-26: 400 validation_error naming the
// name), in Leafen's words naming the column too (database_option_names.go);
// nil for any other name.
func notionOptionNameRefusal(kind, column, name string) error {
	if reason := databaseOptionCommaReason(column, name); reason != "" {
		return notionDatabaseRowPageRequestInvalid("This %s option can't be made: %s", kind, reason)
	}
	return nil
}

// strconvQuoteJS is text in double quotes as JavaScript's JSON.stringify
// writes it.
func strconvQuoteJS(text string) string {
	var quoted strings.Builder
	notionJSString(text, &quoted)
	return quoted.String()
}
