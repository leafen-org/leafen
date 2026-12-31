package meant

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// What a change makes of a list or a text, as a question says it. Whether it
// changes is by what it is, never by how it reads: two that go by one name, the
// sixth of a list whose first five are named and the end of a text cut short
// read as they did, and a person told that nothing changes would say yes to
// what does. So all that comes and all that goes is named, those called the
// same are told apart, and what is too long for a line goes on in the next.

const (
	// lineMost is how much of a change stands on a line: a question's lines are
	// cut not far past it.
	lineMost = 400
	// wholeMost is how many a list has that is said whole, as it is and as it
	// would be; of a longer one what comes and what goes is.
	wholeMost = 5
	// comingMost is how many that come, or go, are named, the rest counted.
	comingMost = 200
	// oneMost is how much of one of a list is said, its beginning and its end
	// (oneEnd), and textWhole how long a text is that is said whole.
	oneMost, oneEnd, textWhole = 180, 60, 80
	// textMost is how much is said of what changes in a text, and textBeside
	// how much of what is beside it.
	textMost, textBeside = 4000, 20
)

// One is one of a list: what it is, which tells it from every other (ID), what
// it is called, and what else than its ID tells it from another called the same
// (By), where it has that.
type One struct{ ID, Called, By string }

// Texts are a list of texts, each what it says.
func Texts(texts []string) []One {
	ones := make([]One, 0, len(texts))
	for _, text := range texts {
		ones = append(ones, One{ID: text, Called: text})
	}
	return ones
}

// Listed is a list as it stands: what is said of it before its names, where that
// may change too (As: "only the people chosen"), and those in it.
type Listed struct {
	As   string
	Ones []One
}

var changeWords = map[string]words{
	"comes": {ko: "추가 %s", en: "added %s"}, "goes": {ko: "삭제 %s", en: "removed %s"}, "stays": {ko: "그대로 %d개", en: "%d unchanged"},
	"order": {ko: "순서만 바뀜", en: "only their order changes"}, "now": {ko: "지금 ‘%s’", en: "now ‘%s’"}, "then": {ko: "바뀔 글 ‘%s’", en: "changed to ‘%s’"},
	"letters": {ko: "… 외 %d자", en: "… and %d more letters"},
}

func (said words) in(language string) string {
	if korean(language) {
		return said.ko
	}
	return said.en
}

// ListChange is what a change makes of a list, in as many lines as it takes;
// none where it is as it was. none is what a list with nothing in it is said as.
func ListChange(called Line, before, after Listed, none, language string) []Line {
	before.Ones, after.Ones = each(before.Ones), each(after.Ones)
	names := Apart(append(slices.Clone(before.Ones), after.Ones...)...)
	was, now := names[:len(before.Ones)], names[len(before.Ones):]
	come, stay, had, has := []string{}, 0, ids(before.Ones), ids(after.Ones)
	for at, one := range after.Ones {
		if had[one.ID] {
			stay++
		} else {
			come = append(come, now[at])
		}
	}
	gone := []string{}
	for at, one := range before.Ones {
		if !has[one.ID] {
			gone = append(gone, was[at])
		}
	}
	if len(come)+len(gone) == 0 && before.As == after.As {
		if slices.EqualFunc(before.Ones, after.Ones, func(one, other One) bool { return one.ID == other.ID }) {
			return nil
		}
		return []Line{Field(called, PlainWords(changeWords["order"].in(language)))}
	}
	if len(was) <= wholeMost && len(now) <= wholeMost {
		whole := Change(called, PlainWords(before.said(was, none)), PlainWords(after.said(now, none)))
		if runes(whole.In(language)) <= lineMost {
			return []Line{whole}
		}
	}
	lines, parts := []Line{}, []string{}
	if before.As != after.As {
		lines = append(lines, Change(called, PlainWords(before.said(nil, none)), PlainWords(after.said(nil, none))))
	}
	room := lineMost - runes(called.In(language))
	parts = append(parts, inLines(changeWords["comes"].in(language), come, room, language)...)
	parts = append(parts, inLines(changeWords["goes"].in(language), gone, room, language)...)
	if stay > 0 && len(parts) > 0 {
		parts = append(parts, fmt.Sprintf(changeWords["stays"].in(language), stay))
	}
	return append(lines, fields(called, parts, room)...)
}

// said is the list whole, by these names of those in it.
func (list Listed) said(names []string, none string) string {
	all := strings.Join(names, ", ")
	switch {
	case list.As != "" && all != "":
		return list.As + " — " + all
	case list.As+all == "":
		return none
	}
	return list.As + all
}

// Rows are some names of what is called, in as many rows as they take: none is
// left out at a row's end.
func Rows(called string, names []string, language string) []string {
	rows := inLines("%s", names, lineMost-runes(called), language)
	for at := range rows {
		rows[at] = called + ": " + rows[at]
	}
	return rows
}

// inLines are names in the words that say what becomes of them, as many times
// over as they take, each no longer than there is room for on a line.
func inLines(words string, names []string, room int, language string) []string {
	parts, some := []string{}, ""
	left := max(0, len(names)-comingMost)
	for _, name := range names[:len(names)-left] {
		if some != "" && runes(some)+runes(name)+runes(words) > room {
			parts, some = append(parts, fmt.Sprintf(words, some)), ""
		}
		if some != "" {
			some += ", "
		}
		some += name
	}
	if left > 0 {
		some = AndMore(left, PlainWords(some)).In(language)
	}
	if some != "" {
		parts = append(parts, fmt.Sprintf(words, some))
	}
	return parts
}

// fields are the parts of what is said of something, as many to a line as there
// is room for.
func fields(called Line, parts []string, room int) []Line {
	lines, some := []Line{}, ""
	for _, part := range parts {
		if some != "" && runes(some)+runes(part) > room {
			lines, some = append(lines, Field(called, PlainWords(some))), ""
		}
		if some != "" {
			some += " · "
		}
		some += part
	}
	if some != "" {
		lines = append(lines, Field(called, PlainWords(some)))
	}
	return lines
}

// TextChange is what a change makes of a text: both whole where they are short,
// and where they aren't what changes in it, all of it. None where it is as it was.
func TextChange(called Line, before, after, none, language string) []Line {
	if before == after {
		return nil
	}
	quote := func(text string) string {
		if text == "" {
			return none
		}
		return "‘" + text + "’"
	}
	was, now := OneLine(before, textWhole+1), OneLine(after, textWhole+1)
	if was != now && runes(was) <= textWhole && runes(now) <= textWhole {
		return []Line{Change(called, PlainWords(quote(was)), PlainWords(quote(now)))}
	}
	was, now = changing(before, after)
	if whole := Change(called, PlainWords(quote(was)), PlainWords(quote(now))); runes(whole.In(language)) <= lineMost {
		return []Line{whole}
	}
	parts, room := []string{}, lineMost-runes(called.In(language))
	for _, one := range []struct{ becomes, text string }{{"now", was}, {"then", now}} {
		words, text := changeWords[one.becomes].in(language), []rune(one.text)
		if left := len(text) - textMost; left > 0 {
			text = append(text[:textMost:textMost], []rune(fmt.Sprintf(changeWords["letters"].in(language), left))...)
		}
		for some := range slices.Chunk(text, room-runes(words)) {
			parts = append(parts, fmt.Sprintf(words, string(some)))
		}
		if len(text) == 0 {
			parts = append(parts, fmt.Sprintf(strings.NewReplacer("‘", "", "’", "").Replace(words), none))
		}
	}
	return fields(called, parts, room)
}

// changing is what of two texts isn't the same, with a little of what is beside
// it: as it is written where the two would read alike.
func changing(before, after string) (string, string) {
	was, now := []rune(before), []rune(after)
	from, till := alike(was, now), 0
	for till < min(len(was), len(now))-from && was[len(was)-1-till] == now[len(now)-1-till] {
		till++
	}
	from, till = max(0, from-textBeside), max(0, till-textBeside)
	part := func(text []rune, as func(string) string) string {
		said := as(string(text[from : len(text)-till]))
		if said == "" {
			return ""
		}
		if from > 0 {
			said = "…" + said
		}
		if till > 0 {
			said += "…"
		}
		return said
	}
	line := func(text string) string { return OneLine(text, runes(text)) }
	if one, other := part(was, line), part(now, line); one != other {
		return one, other
	}
	return part(was, written), part(now, written)
}

// Apart is what each of some is called, on one line, those that are called the
// same told apart: by what they have for that, by their ID, or by where their
// IDs part.
func Apart(ones ...One) []string {
	names := make([]string, len(ones))
	for at, one := range ones {
		if names[at] = onLine(one.Called); names[at] == "" {
			names[at] = onLine(one.ID)
		}
	}
	parts := map[string]string{}
	for step, by := range []func(one One) string{
		func(one One) string { return onLine(one.By) },
		func(one One) string { return onLine(one.ID) },
		func(one One) string { return parts[one.ID] },
	} {
		alike := calledAlike(ones, names)
		if len(alike) == 0 {
			break
		}
		if step == 2 {
			parts = parting(ones, names, alike)
		}
		told := slices.Clone(names)
		for at, one := range ones {
			if called := by(one); alike[names[at]] && called != "" && called != names[at] {
				told[at] = names[at] + " (" + called + ")"
			}
		}
		// Only where this does tell them apart.
		still := calledAlike(ones, told)
		for at := range ones {
			if !still[told[at]] {
				names[at] = told[at]
			}
		}
	}
	return names
}

// calledAlike are the names that more than one of some goes by.
func calledAlike(ones []One, names []string) map[string]bool {
	first, alike := map[string]string{}, map[string]bool{}
	for at, one := range ones {
		if id, met := first[names[at]]; !met {
			first[names[at]] = one.ID
		} else if id != one.ID {
			alike[names[at]] = true
		}
	}
	return alike
}

// parting are the IDs of those called alike as they are written, each from
// where it parts from the one most like it.
func parting(ones []One, names []string, alikes map[string]bool) map[string]string {
	parts, groups := map[string]string{}, map[string][]string{}
	for at, one := range ones {
		if alikes[names[at]] {
			groups[names[at]] = append(groups[names[at]], one.ID)
		}
	}
	for _, group := range groups {
		// In order, the one most like each stands next to it.
		slices.Sort(group)
		group = slices.Compact(group)
		for at, id := range group {
			own, from := []rune(id), 0
			if at > 0 {
				from = alike(own, []rune(group[at-1]))
			}
			if at+1 < len(group) {
				from = max(from, alike(own, []rune(group[at+1])))
			}
			from = max(0, from-textBeside)
			parts[id] = written(string(own[from:min(len(own), from+4*textBeside)]))
			if from > 0 {
				parts[id] = "…" + parts[id]
			}
		}
	}
	return parts
}

// onLine is one of a list on one line: where it is long, how it begins and how
// it ends, which is what tells where an address is.
func onLine(text string) string {
	line := []rune(OneLine(text, runes(text)))
	if len(line) <= oneMost {
		return string(line)
	}
	return string(line[:oneMost-oneEnd]) + "…" + string(line[len(line)-oneEnd:])
}

// written is a text with what isn't seen of it written out.
func written(text string) string {
	quoted := strconv.Quote(text)
	return quoted[1 : len(quoted)-1]
}

// alike is how many letters two texts begin with that are the same.
func alike(one, other []rune) int {
	at := 0
	for at < min(len(one), len(other)) && one[at] == other[at] {
		at++
	}
	return at
}

// each is a list with each of it once.
func each(ones []One) []One {
	kept, met := make([]One, 0, len(ones)), map[string]bool{}
	for _, one := range ones {
		if !met[one.ID] {
			met[one.ID], kept = true, append(kept, one)
		}
	}
	return kept
}

func ids(ones []One) map[string]bool {
	has := make(map[string]bool, len(ones))
	for _, one := range ones {
		has[one.ID] = true
	}
	return has
}

func runes(text string) int { return len([]rune(text)) }
