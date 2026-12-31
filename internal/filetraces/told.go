package filetraces

import "leafen.org/leafen/internal/bringin"

// Told adds up what whoever shares files is told of what goes in them:
// what their makers hid goes along, and some may still say who made them. A
// service counts its own files with it, so that no service leaves one of these
// unsaid that another tells.
type Told struct{ sheets, slides, words, named int }

// Add counts a file. Hidden sheets and slides are told one by one, words as
// the file that has some: how many there are is nothing a person could check.
func (told *Told) Add(said Said) {
	told.sheets += said.HiddenSheets
	told.slides += said.HiddenSlides
	if said.HiddenWords {
		told.words++
	}
	if said.MayName {
		told.named++
	}
}

// Counts is what is told, without what there is none of.
func (told *Told) Counts() []bringin.Count {
	counts := []bringin.Count{}
	for _, one := range []bringin.Count{
		{Of: "hiddenSheets", N: told.sheets}, {Of: "hiddenSlides", N: told.slides},
		{Of: "hiddenWords", N: told.words}, {Of: "namedFiles", N: told.named},
	} {
		if one.N > 0 {
			counts = append(counts, one)
		}
	}
	return counts
}
