package filetraces

import (
	"slices"
	"testing"

	"leafen.org/leafen/internal/bringin"
)

// Whoever shares files is told of all that is hidden in them, and of nothing
// there is none of.
func TestWhatIsToldOfFiles(t *testing.T) {
	told := Told{}
	if counts := told.Counts(); len(counts) != 0 {
		t.Errorf("of no file: %v", counts)
	}
	for _, said := range []Said{
		{}, {HiddenSheets: 2}, {HiddenSheets: 1, MayName: true}, {HiddenSlides: 3}, {HiddenWords: true}, {HiddenWords: true, MayName: true},
	} {
		told.Add(said)
	}
	want := []bringin.Count{{Of: "hiddenSheets", N: 3}, {Of: "hiddenSlides", N: 3}, {Of: "hiddenWords", N: 2}, {Of: "namedFiles", N: 2}}
	if counts := told.Counts(); !slices.Equal(counts, want) {
		t.Errorf("told %v, not %v", counts, want)
	}
}
