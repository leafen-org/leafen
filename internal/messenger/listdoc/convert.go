package listdoc

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
)

// convertible are the types a column may be given in place of its own.
var convertible = []string{"text", "number", "select", "date", "user", "attachment", "checkbox", "email", "phone", "channel", "rating", "message", "link", "vote", "canvas"}

// numberIn is the number words begin with once all but digits, points and
// minus signs are out of them.
var numberIn = regexp.MustCompile(`^-?(\d+\.?\d*|\.\d+)`)

// Converts says whether a column may be given another type: not the one that
// names the items, those that track tasks, nor one the list fills itself.
func (column Column) Converts() bool {
	return !column.Primary && column.Holds() != "" && !strings.HasPrefix(column.Type, "todo_") && column.Type != "completed" && column.Type != "reference"
}

// ConvertsTo says whether it is a type a column may be given.
func ConvertsTo(kind string) bool { return slices.Contains(convertible, kind) }

// Turn is a cell of another column as this one holds it. Words are read as a
// number, a day or a choice — one made for words no choice says yet —;
// anything else leaves the cell empty (nil), as does what can't be read.
func (column *Column) Turn(from Column, value json.RawMessage) (json.RawMessage, error) {
	name := column.Holds()
	if from.Holds() == name {
		return value, nil
	}
	words := strings.TrimSpace(from.Text(value, Names{}))
	if from.Holds() != "rich_text" || words == "" {
		return nil, nil
	}
	switch name {
	case "number":
		digits := numberIn.FindString(strings.Map(func(letter rune) rune {
			if letter >= '0' && letter <= '9' || letter == '.' || letter == '-' {
				return letter
			}
			return -1
		}, words))
		number, err := strconv.ParseFloat(digits, 64)
		if err != nil {
			return nil, nil
		}
		return json.Marshal([]float64{number})
	case "date":
		if !isDay(words) {
			return nil, nil
		}
		return json.Marshal([]string{words})
	case "select":
		if column.Options == nil {
			column.Options = &Options{}
		}
		for _, choice := range column.Options.Choices {
			if choice.Label == words {
				return json.Marshal([]string{choice.Value})
			}
		}
		if len(column.Options.Choices) >= MostChoices || utf8.RuneCountInString(words) > MostTitle {
			return nil, nil
		}
		made, err := ids.Named("Opt", 8)
		if err != nil {
			return nil, err
		}
		column.Options.Choices = append(column.Options.Choices, Choice{Value: made, Label: words, Color: colors[len(column.Options.Choices)%len(colors)]})
		return json.Marshal([]string{made})
	}
	return nil, nil
}
