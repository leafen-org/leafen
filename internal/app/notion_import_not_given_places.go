package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Where on its page something the connection wasn't given stood: Notion's
// block API lists its neighbours with no gap between them, and the page's
// Markdown has its line among theirs (notion_import_not_given_search.go). The
// blocks the job staged under a block are the Markdown's lines under that
// block's line, in the same order, less those not given; when a listing and
// the Markdown don't tell the same number, the lines whose words or address
// say which block they are say where the rest stand.

// notionImportNotGivenPlaceOf is a place in a staged body: before the block
// at its position there, after any before it.
type notionImportNotGivenPlaceOf struct {
	ParentSourceID, ParentKind string
	Position                   int
	// Blueprint is one in a template.
	Blueprint bool
}

// notionImportNotGivenPlaces finds the places on one page.
type notionImportNotGivenPlaces struct {
	app    core.App
	jobID  string
	page   notionImportPageDiscovery
	lines  []notionImportNotGivenMarkdownLine
	under  map[int][]int
	staged map[string]bool
	held   map[string][]notionImportNotGivenNeighbour
}

// notionImportNotGivenNeighbour is a staged block, sub-page or database, or
// the report of one, as a body has it in one place.
type notionImportNotGivenNeighbour struct {
	SourceID string `db:"source_id"`
	Kind     string `db:"kind"`
	Position int    `db:"position"`
	Text     string `db:"text"`
}

func newNotionImportNotGivenPlaces(
	app core.App, jobID string, page notionImportPageDiscovery, lines []notionImportNotGivenMarkdownLine, staged map[string]bool,
) *notionImportNotGivenPlaces {
	places := &notionImportNotGivenPlaces{
		app: app, jobID: jobID, page: page, lines: lines, under: map[int][]int{}, staged: staged,
		held: map[string][]notionImportNotGivenNeighbour{},
	}
	for index, line := range lines {
		places.under[line.Parent] = append(places.under[line.Parent], index)
	}
	return places
}

// of is where the line naming an ID stood: at the page's end for one the
// Markdown was cut short of.
func (places *notionImportNotGivenPlaces) of(id string) (notionImportNotGivenPlaceOf, error) {
	target := -1
	for index, line := range places.lines {
		if line.Unknown && line.ID == notionScopeID(id) {
			target = index
			break
		}
	}
	if target < 0 {
		return places.after(notionImportNotGivenPlaceOf{ParentSourceID: places.page.SourceID, ParentKind: places.page.Kind}, nil)
	}
	// A line under one that isn't found stands after the nearest one around
	// it that is.
	parent, found, err := places.block(places.lines[target].Parent)
	for err == nil && !found {
		target = places.lines[target].Parent
		parent, found, err = places.block(places.lines[target].Parent)
	}
	if err != nil {
		return notionImportNotGivenPlaceOf{}, err
	}
	return places.before(parent, target)
}

// block is the staged body the blocks under a line are in, the page's own for
// -1; false when the line's block isn't found.
func (places *notionImportNotGivenPlaces) block(line int) (notionImportNotGivenPlaceOf, bool, error) {
	if line < 0 {
		return notionImportNotGivenPlaceOf{ParentSourceID: places.page.SourceID, ParentKind: places.page.Kind}, true, nil
	}
	parent, found, err := places.block(places.lines[line].Parent)
	if err != nil || !found {
		return notionImportNotGivenPlaceOf{}, false, err
	}
	neighbours, err := places.neighbours(parent)
	if err != nil {
		return notionImportNotGivenPlaceOf{}, false, err
	}
	lines, at := places.given(places.lines[line].Parent, line)
	matched := matchNotionImportNotGivenLines(places.lines, lines, neighbours)
	if at >= len(lines) || matched[at] < 0 {
		return notionImportNotGivenPlaceOf{}, false, nil
	}
	neighbour := neighbours[matched[at]]
	if neighbour.Kind == "issue" || neighbour.Kind == "page" || neighbour.Kind == "database" {
		return notionImportNotGivenPlaceOf{}, false, nil
	}
	return notionImportNotGivenPlaceOf{ParentSourceID: neighbour.SourceID, ParentKind: "block"}, true, nil
}

// given are the lines under a line but those not given, and how many of them
// come before one.
func (places *notionImportNotGivenPlaces) given(parent, target int) ([]int, int) {
	lines, before := []int{}, 0
	for _, index := range places.under[parent] {
		if index == target {
			before = len(lines)
		}
		if line := places.lines[index]; line.Unknown && !line.Said {
			if id, valid := normalizeNotionUUIDRequest(line.ID); valid && !places.staged[id] {
				continue
			}
		}
		lines = append(lines, index)
	}
	return lines, before
}

// before is the place of a line in the body of the block it stands under.
func (places *notionImportNotGivenPlaces) before(parent notionImportNotGivenPlaceOf, target int) (notionImportNotGivenPlaceOf, error) {
	neighbours, err := places.neighbours(parent)
	if err != nil {
		return parent, err
	}
	lines, at := places.given(places.lines[target].Parent, target)
	matched := matchNotionImportNotGivenLines(places.lines, lines, neighbours)
	// As far after the last line before it whose block is known as the lines
	// go, no farther than the next one known.
	index, end := at, len(neighbours)
	for line := at - 1; line >= 0; line-- {
		if matched[line] >= 0 {
			index = matched[line] + at - line
			break
		}
	}
	for line := at; line < len(lines); line++ {
		if matched[line] >= 0 {
			end = matched[line]
			break
		}
	}
	if index = min(index, end); index < len(neighbours) {
		return places.after(parent, &neighbours[index])
	}
	return places.after(parent, nil)
}

// after is a place in a body before a block, or at its end for none.
func (places *notionImportNotGivenPlaces) after(
	parent notionImportNotGivenPlaceOf, next *notionImportNotGivenNeighbour,
) (notionImportNotGivenPlaceOf, error) {
	neighbours, err := places.neighbours(parent)
	if err != nil {
		return parent, err
	}
	switch {
	case next != nil:
		parent.Position = next.Position
	case len(neighbours) > 0:
		parent.Position = neighbours[len(neighbours)-1].Position + 1
	}
	parent.Blueprint, err = notionImportBlueprintBody(places.app, places.jobID, places.page, parent)
	return parent, err
}

// notionImportBlueprintBody reports whether a body is a template's: a
// template button's, or a database template's page.
func notionImportBlueprintBody(
	app core.App, jobID string, page notionImportPageDiscovery, body notionImportNotGivenPlaceOf,
) (bool, error) {
	if page.Blueprint {
		return true, nil
	}
	if page.Kind == "row" {
		row, found, err := notionImportStagedSource(app, jobID, page.SourceID)
		if err != nil {
			return false, err
		}
		if _, template := notionImportRowTemplateOf(row.Text); found && template {
			return true, nil
		}
	}
	if body.ParentKind != "block" {
		return false, nil
	}
	var blueprint bool
	err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_notion_import_sources}}
			WHERE [[job_id]]={:jobId} AND [[source_id]]={:sourceId} AND ([[blueprint]]<>0 OR [[kind]]='template'))
	`).Bind(dbx.Params{"jobId": jobID, "sourceId": body.ParentSourceID}).Row(&blueprint)
	return blueprint, err
}

// neighbours are what is staged in a body, one for each place, in order.
func (places *notionImportNotGivenPlaces) neighbours(body notionImportNotGivenPlaceOf) ([]notionImportNotGivenNeighbour, error) {
	if known, read := places.held[body.ParentSourceID]; read {
		return known, nil
	}
	rows := []notionImportNotGivenNeighbour{}
	// A block found to go with another comes after it at its place; what a
	// report is of, before the report.
	if err := places.app.DB().NewQuery(`
		SELECT [[source_id]], [[kind]], [[position]], [[text]] FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[parent_source_id]]={:parentSourceId} AND [[parent_kind]]={:parentKind}
			AND [[kind]] NOT IN ('row', 'property', 'view') AND substr([[source_id]], -length({:line}))<>{:line}
		ORDER BY [[position]], [[kind]]='issue', [[sequence]]
	`).Bind(dbx.Params{
		"jobId": places.jobID, "parentSourceId": body.ParentSourceID, "parentKind": body.ParentKind, "line": notionImportNotGivenSuffix,
	}).All(&rows); err != nil {
		return nil, err
	}
	kept := rows[:0]
	for _, row := range rows {
		// A page its mention found hangs on the page, in no place of its body.
		if row.Kind == "page" && decodeNotionImportStoredPresentation(row.Text).Anchor != "" {
			continue
		}
		if len(kept) == 0 || kept[len(kept)-1].Position != row.Position {
			kept = append(kept, row)
		}
	}
	places.held[body.ParentSourceID] = kept
	return kept, nil
}

// matchNotionImportNotGivenLines are the staged blocks the lines of a body
// are, -1 for one not known: each in its turn when there are as many, else
// those naming a page or database and those whose words as many blocks as
// lines have.
func matchNotionImportNotGivenLines(
	all []notionImportNotGivenMarkdownLine, lines []int, neighbours []notionImportNotGivenNeighbour,
) []int {
	matched := make([]int, len(lines))
	if len(lines) == len(neighbours) {
		for index := range matched {
			matched[index] = index
		}
		return matched
	}
	ids, words, spoken := map[string]int{}, map[string][]int{}, map[string][]int{}
	for index, neighbour := range neighbours {
		id, _, _ := strings.Cut(neighbour.SourceID, "#")
		ids[notionScopeID(id)] = index
		if plan, err := decodeNotionParagraphSourceText(neighbour.Text); err == nil && neighbour.Kind != "issue" && neighbour.Kind != "page" {
			if key := notionImportPlanKey(plan.Spans); key != "" {
				words[key] = append(words[key], index)
			}
		}
	}
	for index, line := range lines {
		matched[index] = -1
		if at, found := ids[all[line].ID]; found && all[line].ID != "" {
			matched[index] = at
		} else if key := all[line].Key; key != "" {
			spoken[key] = append(spoken[key], index)
		}
	}
	for key, said := range spoken {
		if len(words[key]) == len(said) {
			for order, index := range said {
				matched[index] = words[key][order]
			}
		}
	}
	return matched
}
