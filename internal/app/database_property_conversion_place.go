package app

import (
	"encoding/json"
	"strings"
)

// A place made text keeps the words it shows by — its name, or its address
// when it has no name — so what the cell said stays readable; made any other
// type it leaves the cell empty, no number, option or link being in it. No
// other value is read as a place: a name or address alone marks no point, so
// a cell made a place is empty, unless it was a place before (the value it
// was written as comes back).

// placeValue is a cell converted from or to a place.
func (conversion *databasePropertyConversion) placeValue(raw json.RawMessage) (json.RawMessage, error) {
	if conversion.from != graphValueTypePlace || conversion.to != graphValueTypeRichText {
		return nil, nil
	}
	place := struct {
		Name    string `json:"name"`
		Address string `json:"address"`
	}{}
	if json.Unmarshal(raw, &place) != nil {
		return nil, errNotionDatabaseRowPageProjectionInvalid
	}
	text := strings.TrimSpace(place.Name)
	if text == "" {
		text = strings.TrimSpace(place.Address)
	}
	if text == "" {
		return nil, nil
	}
	return json.Marshal(text)
}
