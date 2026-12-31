package app

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A property made a select or multi-select takes an option for each name its
// cells hold. They are all made as its type changes, before its cells are
// converted a turn at a time (readDatabasePropertyConversionColumn): who
// reads the property meanwhile, its settings or a cell read ahead of its turn
// (database_property_conversion_ahead.go), finds every option there, and no
// turn writes the property's settings again. Made by each turn from its own
// cells, the options of two thousand different texts had the whole list
// written again at every turn, and every page reading the database read it
// again as often.

// databasePropertyConversionOptionSet is a target's options as a conversion
// reads names by them and adds to them.
type databasePropertyConversionOptionSet struct {
	items  []map[string]any
	ids    map[string]struct{}
	byName map[string]string
	// folded finds a name written in another case, the first form kept.
	folded map[string]string
	// colors are those the options have, each once.
	colors []string
}

func newDatabasePropertyConversionOptionSet(options []map[string]any) *databasePropertyConversionOptionSet {
	set := &databasePropertyConversionOptionSet{ids: map[string]struct{}{}, byName: map[string]string{}, folded: map[string]string{}}
	for _, option := range options {
		set.add(option)
	}
	return set
}

// add takes an option in; one without an ID or a name is none.
func (set *databasePropertyConversionOptionSet) add(option map[string]any) {
	id, _ := option["id"].(string)
	name, _ := option["name"].(string)
	if id == "" || name == "" {
		return
	}
	set.items = append(set.items, option)
	set.ids[id], set.byName[name] = struct{}{}, id
	if folded := foldedOptionName(name); set.folded[folded] == "" {
		set.folded[folded] = id
	}
	if color, _ := option["color"].(string); !slices.Contains(set.colors, color) {
		set.colors = append(set.colors, color)
	}
}

// foldedOptionName is a name as strings.EqualFold compares it: the same for
// two names that differ in case alone.
func foldedOptionName(name string) string {
	return strings.Map(func(character rune) rune {
		least := character
		for next := unicode.SimpleFold(character); next != character; next = unicode.SimpleFold(next) {
			least = min(least, next)
		}
		return least
	}, name)
}

// optionFor finds the target option with this name or makes it, however
// many the target has, in a new option's color.
func (conversion *databasePropertyConversion) optionFor(name string) string {
	if name == "" || utf8.RuneCountInString(name) > maxGraphIdentifierLength {
		return ""
	}
	if id := conversion.made.byName[name]; id != "" {
		return id
	}
	// A name in another case is the same option, the first form kept ("B"
	// after "b" becomes b, "A" after "a" a).
	if id := conversion.made.folded[foldedOptionName(name)]; id != "" {
		return id
	}
	// A status reads a value by its options' names alone (text "완료" becomes
	// its 완료, "빨강" none, read as its default).
	if conversion.to == graphValueTypeStatus {
		return ""
	}
	id := conversion.newOptionID()
	conversion.made.add(map[string]any{"id": id, "name": name, "color": databaseNewOptionColor(conversion.made.colors)})
	return id
}

// readDatabasePropertyConversionColumn reads what a recorded conversion's
// column holds as its type changes. A select or multi-select takes an option
// for each name its cells hold, read as the conversion's turns will read
// them, in the same order, but for one whose options its request listed
// (database_property_conversion_listed.go); and the values the database's
// templates hold are converted (database_property_conversion_templates.go),
// and those steps set (database_property_conversion_buttons.go).
// The answer is the property's settings with the options made, nil where none
// was.
func readDatabasePropertyConversionColumn(app core.App, id string, config json.RawMessage) (json.RawMessage, error) {
	conversion, err := loadDatabasePropertyConversion(app, id)
	if err != nil {
		return nil, err
	}
	target := map[string]any{}
	if len(config) > 0 && json.Unmarshal(config, &target) != nil {
		return nil, errNotionDatabaseRowPageProjectionInvalid
	}
	history, err := loadDatabasePropertyConversionHistory(app, conversion)
	if err != nil {
		return nil, err
	}
	reader, err := newDatabasePropertyConversionReader(app, history, target)
	if err != nil {
		return nil, err
	}
	if !conversion.ListedOptions && databasePropertyConversionListsOptions(conversion.ToType) {
		if err := eachDatabasePropertyConversionTurn(app, history, func(turn *databasePropertyConversionTurn) (bool, error) {
			return true, reader.read(app, turn)
		}); err != nil {
			return nil, err
		}
	}
	if err := convertDatabaseTemplateValues(app, history, reader, false); err != nil {
		return nil, err
	}
	if err := convertStepsWithType(app, history, reader); err != nil {
		return nil, err
	}
	return reader.settingsMade()
}
