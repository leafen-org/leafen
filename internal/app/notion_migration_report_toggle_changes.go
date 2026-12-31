package app

import (
	"regexp"
	"slices"
	"strings"
)

// A toggle of the report is compared whole (notion_migration_report_units.go),
// so one a person wrote a line in was theirs from then on, with every line the
// run had written there: what was closed since stayed in it (2026-12-31). So
// before the reports are merged, such a toggle is merged with the run's of the
// same title line by line, as the report is: the person's lines stay in their
// places, and the run's become the new report's.

// notionMigrationReportNumbers are the counts in a toggle's title, which change
// as what it lists does.
var notionMigrationReportNumbers = regexp.MustCompile(`[0-9][0-9.,]*`)

// notionMigrationReportToggle is a toggle in the form its page reads: its lines
// around, and the lines inside as deep as itself.
type notionMigrationReportToggle struct {
	opens, title, closes, inside string
}

func (toggle notionMigrationReportToggle) text(inside string) string {
	return strings.Join([]string{toggle.opens, toggle.title, "", inside, toggle.closes}, "\n")
}

// readNotionMigrationReportToggle reads a unit of the report as a toggle.
func readNotionMigrationReportToggle(unit string) (notionMigrationReportToggle, bool) {
	lines := strings.Split(strings.TrimRight(unit, "\n"), "\n")
	if len(lines) < 2 || !notionMigrationReportToggleOpen.MatchString(strings.TrimSpace(lines[0])) {
		return notionMigrationReportToggle{}, false
	}
	lines = notionMigrationReportAsRead(lines)
	end := notionMigrationReportToggleEnd(lines, 0)
	if end < 1 {
		return notionMigrationReportToggle{}, false
	}
	toggle := notionMigrationReportToggle{opens: lines[0], closes: lines[end]}
	if end > 1 {
		toggle.title = lines[1]
		toggle.inside = strings.Trim(strings.Join(lines[2:end], "\n"), "\n")
	}
	return toggle, true
}

// notionMigrationReportAsRead is lines the run wrote as their page reads them
// back: a <details> as a <toggle>, its title a line of its own, and what it
// holds as deep as itself, two spaces a level.
func notionMigrationReportAsRead(lines []string) []string {
	read, open := make([]string, 0, len(lines)), []bool{}
	within := func() int {
		return len(slices.DeleteFunc(slices.Clone(open), func(details bool) bool { return !details }))
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			read = append(read, "")
			continue
		}
		at := func(out int) string {
			return strings.Repeat("  ", max(0, notionMigrationReportUnitDepth(line)-out)) + trimmed
		}
		found := notionMigrationReportToggleOpen.FindStringSubmatch(trimmed)
		switch {
		case found != nil:
			if found[1] == "details" {
				trimmed = "<toggle>"
			}
			read, open = append(read, at(within())), append(open, found[1] == "details")
		case notionMigrationReportToggleClose.MatchString(trimmed) && len(open) > 0:
			open, trimmed = open[:len(open)-1], "</toggle>"
			read = append(read, at(within()))
		case notionMigrationReportSummary.MatchString(trimmed) && len(open) > 0:
			trimmed = notionMigrationReportSummary.FindStringSubmatch(trimmed)[1]
			read = append(read, at(within()-1))
		default:
			read = append(read, at(within()))
		}
	}
	return read
}

// notionMigrationReportToggleChanges gives each toggle a person changed on the
// page its lines of the new report, before the reports are merged: it is then
// the run's as the three hold it alike, and own is the run's own by the page's.
// One the new report has no more keeps the person's lines alone, theirs, and
// the run's lines come back to it with a report that has it again.
func notionMigrationReportToggleChanges(
	base *notionMigrationReportSpan, now, after notionMigrationReportSpan, key func(string) string,
) (own map[string]string) {
	own = map[string]string{}
	titled := func(span notionMigrationReportSpan, taken func(string) bool) map[string][]int {
		places := map[string][]int{}
		for index, said := range span.keys {
			if title, toggle := notionMigrationReportToggleTitle(said); toggle && !taken(said) {
				places[title] = append(places[title], index)
			}
		}
		return places
	}
	holds := func(span notionMigrationReportSpan) func(string) bool {
		held := map[string]bool{}
		for _, said := range span.keys {
			held[said] = true
		}
		return func(said string) bool { return held[said] }
	}
	onPage := holds(now)
	before, next := titled(*base, onPage), titled(after, onPage)
	changed := titled(now, holds(*base))
	take := func(places map[string][]int, title string) int {
		if len(places[title]) == 0 {
			return -1
		}
		at := places[title][0]
		places[title] = places[title][1:]
		return at
	}
	order := []int{}
	title := map[int]string{}
	for name, places := range changed {
		for _, at := range places {
			order, title[at] = append(order, at), name
		}
	}
	slices.Sort(order)
	for _, at := range order {
		page, _ := readNotionMigrationReportToggle(now.texts[at])
		was, is := take(before, title[at]), take(next, title[at])
		if was < 0 && is < 0 {
			continue
		}
		run, new := notionMigrationReportToggle{}, notionMigrationReportToggle{}
		if was >= 0 {
			run, _ = readNotionMigrationReportToggle(base.texts[was])
		}
		if is >= 0 {
			new, _ = readNotionMigrationReportToggle(after.texts[is])
		}
		inside, theirs := []string{}, false
		for _, line := range mergeNotionMigrationReport("\x00\n"+run.inside, "\x00\n"+page.inside, "\x00\n"+new.inside, key) {
			if text := strings.TrimPrefix(line.text, "\x00\n"); !line.away && text != "\x00" {
				inside, theirs = append(inside, text), theirs || line.person && strings.TrimSpace(text) != ""
			}
		}
		if is < 0 {
			if !theirs {
				// Nothing of it is the person's: it goes as the run's.
				now.keys[at] = base.keys[was]
				continue
			}
			now.texts[at] = page.text(strings.Join(inside, "\n"))
			continue
		}
		if was < 0 || key(strings.TrimSpace(page.title)) == key(strings.TrimSpace(run.title)) {
			page.title = new.title
		}
		now.texts[at], now.keys[at] = page.text(strings.Join(inside, "\n")), after.keys[is]
		if was >= 0 {
			base.keys[was] = after.keys[is]
		} else {
			// Held by the last report too, after the line it had before it.
			place := 0
			for above := at - 1; above >= 0 && place == 0; above-- {
				place = slices.Index(base.keys, now.keys[above]) + 1
			}
			base.keys, base.texts = slices.Insert(base.keys, place, after.keys[is]), slices.Insert(base.texts, place, after.texts[is])
			for _, places := range before {
				for index := range places {
					if places[index] >= place {
						places[index]++
					}
				}
			}
		}
		own[now.texts[at]] = after.texts[is]
	}
	return own
}

// notionMigrationReportToggleTitle is a toggle's title in its key
// (notionMigrationReportToggleKey), whatever it counts.
func notionMigrationReportToggleTitle(said string) (string, bool) {
	inside, toggle := strings.CutPrefix(said, "\x00toggle\n")
	if !toggle {
		return "", false
	}
	title, _, _ := strings.Cut(inside, "\n")
	return notionMigrationReportNumbers.ReplaceAllString(title, "#"), true
}
