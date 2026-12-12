package app

import (
	"fmt"
	"strings"
)

// The guide comes in parts, one for each stretch of the road, so an agent
// reads what the step in front of it needs (2026-12-09 and 12-10: isolated
// agents asked to move one page read the whole guide, about 47,000
// characters, at the start, and said it was too long to take in and mostly
// beside what they were doing). Its answer with no part is the start —
// the principles, the first words and section 1 — with a map of the rest; the answer that leads the road into the next stretch names its part
// (notionMigrationGuidePartNext); part all gives it whole, as the resource
// does. A part is the guide's own sections as they stand, numbered as in the
// whole, so what one says of another holds. What only some moves need —
// reading how Notion looks, which takes a browser, and changing the
// structure — is a part of its own that the map says when to read
// (2026-12-11: agents moving one page as it was, with no browser, read the
// settings reading's steps and every way to change the structure, and named
// the guide too long for a small move).

// notionMigrationGuidePart is one stretch's part: its name, the first and
// the last of the guide's sections it holds, and when an agent reads it.
type notionMigrationGuidePart struct {
	name, from, until, when string
}

// notionMigrationGuideParts are the guide's parts in the road's order; the
// first is the start, from the guide's head.
var notionMigrationGuideParts = []notionMigrationGuidePart{
	{name: "start", from: "", until: "## 2. Scan", when: "now"},
	{name: "scan", from: "## 2. Scan", until: notionMigrationGuideReadingHead,
		when: "once a migration has started: 2. Scan"},
	{name: notionMigrationGuidePartReading, from: notionMigrationGuideReadingHead, until: "## 3. The structure",
		when: "only with a browser you can run a script in, on the person's yes, before the run: reading how their Notion looks; " +
			"with no browser, skip it — those come at Leafen's defaults, and the report lists each"},
	{name: "plan", from: "## 3. The structure", until: notionMigrationGuideChangesHead,
		when: "once the scan is done: 3. The structure, 4. Save the plan and Ask once"},
	{name: notionMigrationGuidePartChanges, from: notionMigrationGuideChangesHead, until: "## 5. Run",
		when: "only when the person asks to change the structure, or you'd recommend a change: merging, splitting, converting and the rest of the plan's changes"},
	{name: "run", from: "## 5. Run", until: "",
		when: "as the run starts: 5. Run, 6. After the run, 7. Run it again and 8. Finish"},
}

// The parts only some moves read, and the guide's headings they start at.
const (
	notionMigrationGuidePartReading = "reading"
	notionMigrationGuidePartChanges = "changes"
	notionMigrationGuideReadingHead = "### Read what Notion's API doesn't give"
	notionMigrationGuideChangesHead = "## Changing the structure"
)

// notionMigrationGuidePartAll names the whole guide.
const notionMigrationGuidePartAll = "all"

// notionMigrationGuidePartOf is a part of guide by its name, "" for the
// start; false for a name no part has.
func notionMigrationGuidePartOf(guide, name string) (string, bool) {
	if name == notionMigrationGuidePartAll {
		return guide, true
	}
	if name == "" {
		name = notionMigrationGuideParts[0].name
	}
	for index, part := range notionMigrationGuideParts {
		if part.name != name {
			continue
		}
		// A heading the guide no longer has leaves that end of the part open.
		text := guide
		if from := strings.Index(text, part.from); part.from != "" && from >= 0 {
			text = text[from:]
		}
		if until := strings.Index(text, part.until); part.until != "" && until >= 0 {
			text = text[:until]
		}
		text = strings.TrimRight(text, "\n") + "\n"
		if index == 0 {
			text += "\n" + notionMigrationGuideMap()
		}
		return text, true
	}
	return "", false
}

// notionMigrationGuideMap ends the start: the parts still to come, when each
// is read, and how.
func notionMigrationGuideMap() string {
	lines := []string{"## The rest of this guide",
		"",
		"The rest comes in parts. Read each when the move reaches it — the answer that leads into its stretch names it — with " +
			"`leafen_notion_migration_guide` and `part` (`" + notionMigrationGuidePartAll + "` gives the whole guide). " +
			"A move as it is, with no browser, reads only `scan`, `plan` and `run`:",
		""}
	for _, part := range notionMigrationGuideParts[1:] {
		lines = append(lines, fmt.Sprintf("- `%s`, %s.", part.name, part.when))
	}
	return strings.Join(lines, "\n") + "\n"
}

// notionMigrationGuidePartNext ends the next of the answer that leads the
// road into a part's stretch with where that part is.
func notionMigrationGuidePartNext(name string) string {
	return fmt.Sprintf(" The guide's part for this stretch: leafen_notion_migration_guide {\"part\": %q}.", name)
}
