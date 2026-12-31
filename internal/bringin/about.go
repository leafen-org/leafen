package bringin

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What a file says of itself, held to what one may say: as it is written its
// names are made to fit, and as it is read whatever doesn't is damaged.

// versionPattern is how a version of Leafen is written.
var versionPattern = regexp.MustCompile(`^\d{1,4}\.\d{1,4}(\.\d{1,4})?$`)

// Version says whether words are a version of Leafen.
func Version(words string) bool { return versionPattern.MatchString(words) }

// What About may hold.
var (
	kindPattern   = regexp.MustCompile(`^[a-z][a-z0-9]{0,39}\.[a-z][a-z0-9-]{0,39}$`)
	rolePattern   = regexp.MustCompile(`^r[1-9]\d{0,3}$`)
	sharePattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

const (
	titleMost = 1000
	wordsMost = 5000
	nameMost  = 1000
	joinsMost = 1000
	needsMost = 100
	riskyMost = 5000
)

// ParseAbout reads an About as a file or a link gives it. What it says is not
// believed, only held to what an About may be, so that whoever shows it needn't.
func ParseAbout(raw []byte) (About, error) {
	if len(raw) > AboutMost {
		return About{}, errDamaged()
	}
	// The format and its version are read first: a later version's About may be written otherwise.
	var named struct {
		Format        string `json:"format"`
		FormatVersion int    `json:"formatVersion"`
		NeedsLeafen   any    `json:"needsLeafen"`
	}
	if !utf8.Valid(raw) || json.Unmarshal(raw, &named) != nil || named.Format != Format {
		return About{}, errNotShare()
	}
	if named.FormatVersion > FormatVersion {
		needs, _ := named.NeedsLeafen.(string)
		return About{}, errNewer(needs)
	}
	var about About
	if err := ReadJSON(raw, &about); err != nil || !about.stands() {
		return About{}, errDamaged()
	}
	if !Version(about.NeedsLeafen) {
		about.NeedsLeafen = ""
	}
	for index := range about.Parts {
		part := &about.Parts[index]
		if !Version(part.NeedsLeafen) {
			part.NeedsLeafen = ""
		}
		// A file is shown by the name it would be kept by: another Leafen writes
		// it so, and one that doesn't hides what the file is.
		for at := range part.Holds.Risky {
			part.Holds.Risky[at].Name = ShownName(part.Holds.Risky[at].Name)
		}
		// Whether Leafen's own list has an app is for that list to say.
		for _, need := range part.Needs {
			for _, app := range []*AppRef{need.App, need.Plugin} {
				if app != nil {
					app.Listed = false
				}
			}
		}
	}
	if about.Bytes > FileMost {
		return About{}, ErrTooLarge(FileMost)
	}
	return about, nil
}

// short is an About whose names are no longer than one's may be, its own
// copies of what changed: a page may be titled with a chapter. What the parts
// hold keeps them whole.
func (about About) short() About {
	about.Title, about.Words = shortened(about.Title, titleMost), shortened(about.Words, wordsMost)
	about.Parts, about.Roles = slices.Clone(about.Parts), slices.Clone(about.Roles)
	for index := range about.Roles {
		about.Roles[index].Name = shortened(about.Roles[index].Name, nameMost)
	}
	for index := range about.Parts {
		part := &about.Parts[index]
		part.Title, part.Needs, part.Holds = shortened(part.Title, titleMost), slices.Clone(part.Needs), part.Holds.Short()
		for at := range part.Needs {
			for _, app := range []**AppRef{&part.Needs[at].App, &part.Needs[at].Plugin} {
				if *app != nil {
					named := **app
					named.Name, *app = shortened(named.Name, nameMost), &named
				}
			}
		}
	}
	return about
}

// Short is what a part holds as an About says it, its files' names no longer
// than one may be: a part looked at says the same of a file as its About did.
func (holds Contents) Short() Contents {
	holds.Risky = slices.Clone(holds.Risky)
	for at := range holds.Risky {
		// A file's ending says what it is: it stays.
		name := holds.Risky[at].Name
		if ending := path.Ext(name); len(name) > nameMost && len(ending) < 20 {
			name = shortened(strings.TrimSuffix(name, ending), nameMost-len(ending)) + ending
		}
		holds.Risky[at].Name = shortened(name, nameMost)
	}
	return holds
}

// shortened is text of at most most bytes, cut between letters and saying so.
func shortened(text string, most int) string {
	const more = "…"
	if len(text) <= most {
		return text
	}
	at := most - len(more)
	for at > 0 && !utf8.RuneStart(text[at]) {
		at--
	}
	return strings.TrimRightFunc(text[:at], unicode.IsSpace) + more
}

// stands says whether an About is one a Leafen could have written.
func (about About) stands() bool {
	if about.FormatVersion < 1 || !sharePattern.MatchString(about.Share) || about.Bytes < 0 ||
		len(about.Title) > titleMost || len(about.Words) > wordsMost ||
		len(about.Parts) == 0 || len(about.Parts) > PartsMost || len(about.Roles) > RolesMost || len(about.Joins) > joinsMost {
		return false
	}
	roles := map[string]bool{}
	for _, role := range about.Roles {
		if !rolePattern.MatchString(role.ID) || roles[role.ID] || len(role.Name) > nameMost {
			return false
		}
		roles[role.ID] = true
	}
	var held int64
	for index, part := range about.Parts {
		if !part.stands() || part.N != index+1 || slices.ContainsFunc(part.Needs, func(need Need) bool {
			return slices.ContainsFunc([]*AppRef{need.App, need.Plugin}, func(app *AppRef) bool {
				return app != nil && (app.Part < 0 || app.Part > len(about.Parts) || app.Part == part.N)
			})
		}) {
			return false
		}
		// Each is under FileMost, and there are few, so this can't overflow.
		held += part.Bytes
	}
	return held <= about.Bytes && !slices.ContainsFunc(about.Joins, func(join Join) bool {
		return join.From.Part < 1 || join.From.Part > len(about.Parts) || join.To.Part < 1 || join.To.Part > len(about.Parts) || len(join.Title) > nameMost
	})
}

func (part Part) stands() bool {
	return kindPattern.MatchString(part.Kind) && part.Version > 0 && len(part.Title) <= titleMost &&
		part.Bytes >= 0 && part.Bytes <= FileMost && digestPattern.MatchString(part.SHA256) &&
		len(part.Needs) <= needsMost && len(part.Holds.Risky) <= riskyMost &&
		!slices.ContainsFunc(part.Needs, func(need Need) bool { return !need.stands() }) &&
		!slices.ContainsFunc(part.Holds.Counts, func(count Count) bool { return count.N < 0 || len(count.Of) > nameMost }) &&
		!slices.ContainsFunc(part.Holds.Risky, func(file RiskyFile) bool { return file.Bytes < 0 || len(file.Name) > nameMost })
}

// stands says whether a need names one thing alone, by a name.
func (need Need) stands() bool {
	named := 0
	if need.Service != "" {
		named++
	}
	for _, app := range []*AppRef{need.App, need.Plugin} {
		if app == nil {
			continue
		}
		if named++; app.ID == "" || len(app.ID) > nameMost || len(app.Name) > nameMost || len(app.Version) > nameMost {
			return false
		}
	}
	return named == 1 && len(need.Service) <= nameMost
}
