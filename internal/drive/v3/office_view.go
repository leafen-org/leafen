package v3

import (
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
)

// The office editors' View toggles a person keeps with their account, as the
// original keeps them from computer to computer: for each kind of file, each
// toggle's name and whether it is on — a document's ruler, a workbook's
// formula bar, a presentation's speaker notes. What a file keeps in itself
// (a sheet's gridlines) isn't among them.
var (
	officeViewKinds = map[string]bool{"docx": true, "xlsx": true, "pptx": true}
	officeViewName  = regexp.MustCompile(`^[A-Za-z]{1,32}$`)
)

// officeViewMost is how many toggles a kind keeps at most.
const officeViewMost = 16

// officeViewKept checks the toggles a person sends and gives them as kept:
// an object of the kinds, each an object of names to true or false.
func officeViewKept(raw json.RawMessage) (string, error) {
	var view map[string]map[string]bool
	if err := json.Unmarshal(raw, &view); err != nil || view == nil {
		return "", errors.New("officeView: an object of kinds, each of names to true or false")
	}
	for kind, toggles := range view {
		if !officeViewKinds[kind] {
			return "", errors.New("officeView: unknown kind " + kind)
		}
		if len(toggles) > officeViewMost {
			return "", errors.New("officeView: too many toggles for " + kind)
		}
		for name := range toggles {
			if !officeViewName.MatchString(name) {
				return "", errors.New("officeView: invalid toggle name")
			}
		}
	}
	kept, err := json.Marshal(view)
	return string(kept), err
}

// officeViewRead is the toggles kept, or none.
func officeViewRead(kept sql.NullString) map[string]map[string]bool {
	view := map[string]map[string]bool{}
	if kept.Valid {
		_ = json.Unmarshal([]byte(kept.String), &view)
	}
	return view
}
