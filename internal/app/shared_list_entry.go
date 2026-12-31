package app

import "leafen.org/leafen/internal/bringin"

// reviewedEntry is what Leafen's signed list says of a part it reviewed: its
// own words, never the file's.
type reviewedEntry struct {
	ID, Version, Maker, License string
	Title, Words                map[string]string
	Whole                       map[string]string            // what all of the entry is called, where Title is one part's
	Roles                       map[string]map[string]string // by the role's ID, its name in each language
	Needs                       []bringin.Need
}
