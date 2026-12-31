package app

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// The lines of the window after an import: each automation and button alone,
// and the screens, pictures and files of one site together, as a page may
// hold a hundred of them. The addresses put away of icons and covers are a
// line of their own: opened, they go back where the field is empty still.

// heldLineOf is the ID of the line a thing is told in.
func heldLineOf(place heldPlace) string {
	thing := place.Thing
	if thing.What != bringin.HeldFrame || thing.Field == heldFieldHTML {
		return place.Named
	}
	kind := "site"
	if thing.Field != "" {
		kind = "field"
	}
	digest := sha256.Sum256([]byte(strings.Join(heldSites(thing.To), "\n")))
	return kind + "-" + hex.EncodeToString(digest[:8])
}

// inAutomation is whether a step's automation has the line it is told in.
func (place heldPlace) inAutomation() bool {
	return place.At == heldAtAutomation && place.Thing.What == bringin.HeldSends
}

// window are the lines of things, those the reader may change: what others
// may, they are told nothing of.
func (reader *heldReader) window(places []heldPlace) ([]bringin.Held, error) {
	lines := []bringin.Held{}
	for _, place := range places {
		if place.inAutomation() {
			continue
		}
		if shows, err := reader.shows(place); err != nil {
			return nil, err
		} else if !shows {
			continue
		}
		changes, err := reader.changes(place)
		if err != nil {
			return nil, err
		}
		if !changes && place.Thing.State != bringin.HeldGone {
			continue
		}
		told := heldTold(place, changes)
		if told.ID = heldLineOf(place); reader.barred(place.Thing) {
			told.State = bringin.HeldBarred
		}
		at := slices.IndexFunc(lines, func(line bringin.Held) bool { return line.ID == told.ID })
		if at < 0 {
			if strings.HasPrefix(told.ID, "field-") {
				told.Name, told.Sends = "", []meant.Line{meant.HeldPutBack}
			}
			lines = append(lines, told)
			continue
		}
		line := &lines[at]
		line.Same++
		for _, address := range told.To {
			if !slices.Contains(line.To, address) {
				line.To = append(line.To, address)
			}
		}
		// One of them shut still, the line is to be opened.
		if told.State == bringin.HeldShut || line.State == bringin.HeldGone {
			line.State = told.State
		}
	}
	return lines, nil
}

// chosenHeldPlaces are the things of the lines someone chose.
func chosenHeldPlaces(app core.App, id string, part int, lines []string) ([]heldPlace, error) {
	places, err := broughtHeldPlaces(app, id, part)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(places, func(place heldPlace) bool {
		return place.inAutomation() || !slices.Contains(lines, heldLineOf(place))
	}), nil
}
