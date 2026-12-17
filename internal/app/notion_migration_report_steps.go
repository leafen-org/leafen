package app

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

// A large move's report holds more blocks than one change of a page takes
// (maxGraphMutationOperations): a toggle for each kind of thing it names and
// a line for each structure change, preserved value or difference. Written
// in one change, it was refused as Markdown too large for a synchronous
// update, the run stopped at its report and a run resumed stopped there
// again, before its templates and its rows' Notion records. So the report is
// written in steps, each a change one write takes: the new report's lines up
// to a place, then the lines of the report the page holds after it. Each
// step is a report of its own, written as any report is — merged with what
// the person changed on the page (notion_migration_report_merge.go), as its
// own change with its own mutation ID and request hash, and kept as the
// report the run last wrote — so a run stopped between two steps goes on
// from the last one written, and the person's lines stay through all of
// them. A report that one change takes is written in one, as before.

// notionMigrationReportStepBlocks is how many blocks a step of the report
// adds and takes away at most: half of what one change takes, the rest left
// for the blocks it keeps but moves.
const notionMigrationReportStepBlocks = maxGraphMutationOperations / 2

var notionMigrationReportListItem = regexp.MustCompile(`^(?:[-*+]|\d+\.)\s`)

// notionMigrationReportSteps are the reports written one after another to
// turn the report written into next, next the last of them.
func notionMigrationReportSteps(written, next string, key func(string) string) []string {
	before, after := notionMigrationReportSpan{}, newNotionMigrationReportSpan(next, key)
	if written != "" {
		before = newNotionMigrationReportSpan(written, key)
	}
	toAfter := notionMigrationReportStepMatches(before.keys, after.keys)
	steps, changed, a, b := []string{}, 0, 0, 0
	// A step ends before the line that would take it past its bound, where
	// the old report's lines after it still stand under a line that holds
	// them.
	take := func(blocks int) {
		if changed > 0 && changed+blocks > notionMigrationReportStepBlocks && notionMigrationReportStepEnds(after, before, a, b) {
			steps = append(steps, strings.Join(slices.Concat(after.texts[:a], before.texts[b:]), "\n"))
			changed = 0
		}
		changed += blocks
	}
	for a < len(after.texts) || b < len(before.texts) {
		// Up to the next line both hold, a line of the new report comes in
		// and a line of the old one goes, in turn: all the new lines first,
		// a report written again with every line said anew (in another
		// language) held both reports whole for a while, twice what one
		// change reads of a page sooner.
		held := b
		for held < len(before.texts) && toAfter[held] < 0 {
			held++
		}
		heldAfter := len(after.texts)
		if held < len(before.texts) {
			heldAfter = toAfter[held]
		}
		for a < heldAfter || b < held {
			if a < heldAfter {
				take(notionMigrationReportUnitBlocks(after.texts[a]))
				a++
			}
			if b < held {
				take(notionMigrationReportUnitBlocks(before.texts[b]))
				b++
			}
		}
		if held < len(before.texts) {
			a, b = a+1, b+1
		}
	}
	return append(steps, next)
}

// notionMigrationReportStepMatches is, for each line of the old report, the
// line of the new one it stays as, or -1 (lineMatches). Where more lines
// differ than that follows — every renamed property's line said anew — the
// lines each report holds once match, in the longest run that keeps their
// order in both: matched only at the ends, the step before a new line would
// hold the old report whole after it, each line it keeps twice.
func notionMigrationReportStepMatches(before, after []string) []int {
	match, found := lineMatches(before, after)
	if found {
		return match
	}
	counts := func(keys []string) map[string]int {
		counted := map[string]int{}
		for _, key := range keys {
			counted[key]++
		}
		return counted
	}
	inBefore, inAfter, place := counts(before), counts(after), map[string]int{}
	for index, key := range after {
		place[key] = index
	}
	pairs := [][2]int{}
	for index, key := range before {
		if inBefore[key] == 1 && inAfter[key] == 1 {
			pairs = append(pairs, [2]int{index, place[key]})
		}
	}
	// The longest run of them whose places in the new report rise.
	tails, previous := []int{}, make([]int, len(pairs))
	for at, pair := range pairs {
		end := sort.Search(len(tails), func(tail int) bool { return pairs[tails[tail]][1] >= pair[1] })
		previous[at] = -1
		if end > 0 {
			previous[at] = tails[end-1]
		}
		if end == len(tails) {
			tails = append(tails, at)
		} else {
			tails[end] = at
		}
	}
	// Those it matched at the ends stay; the run is theirs there too.
	if len(tails) > 0 {
		for at := tails[len(tails)-1]; at >= 0; at = previous[at] {
			match[pairs[at][0]] = pairs[at][1]
		}
	}
	return match
}

// notionMigrationReportStepEnds tells whether a step may end with the new
// report's lines before a and go on with the old one's from b: the old line
// that comes next stands at the top, or where the line before it in the
// step holds it — as deep, or a list item a level up.
func notionMigrationReportStepEnds(after, before notionMigrationReportSpan, a, b int) bool {
	if b == len(before.texts) {
		return true
	}
	depth := notionMigrationReportUnitDepth(before.texts[b])
	if depth == 0 {
		return true
	}
	if a == 0 {
		return false
	}
	last := after.texts[a-1]
	lastDepth := notionMigrationReportUnitDepth(last)
	return lastDepth >= depth ||
		lastDepth == depth-1 && notionMigrationReportListItem.MatchString(strings.TrimLeft(last, " \t"))
}

// notionMigrationReportUnitBlocks is how many blocks a line of the report,
// or a toggle whole, makes at most: one a line, a toggle's closing line
// aside.
func notionMigrationReportUnitBlocks(text string) int {
	blocks := 0
	for _, line := range strings.Split(text, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" && !notionMigrationReportToggleClose.MatchString(trimmed) {
			blocks++
		}
	}
	return blocks
}

// notionMigrationReportUnitDepth is how deep a line of the report, or a
// toggle whole, stands: a tab or two spaces a level, as the page reads it
// back.
func notionMigrationReportUnitDepth(text string) int {
	first, _, _ := strings.Cut(text, "\n")
	trimmed := strings.TrimLeft(first, " \t")
	depth, spaces := 0, 0
	for _, r := range first[:len(first)-len(trimmed)] {
		if r == '\t' {
			depth++
		} else {
			spaces++
		}
	}
	return depth + spaces/2
}
