package app

import "strings"

// Blocks a line holds under it that no tag of Markdown's holds — those "v2"
// writes two spaces in under an <unknown/> line, a divider, a file's line
// (notion_page_markdown_version2_held_runs.go) — stand, once a write keeps
// them, between two lines of their own marks right after that line, and
// read as that line's blocks: one level further in than it, in a list's
// item too (notionMarkdownFlow). No text a write sends holds the marks.

const (
	notionMarkdownHeldUnderOpen  = "\U000FFFF8"
	notionMarkdownHeldUnderClose = "\U000FFFF9"
)

// notionMarkdownHeldUnder puts blocks' lines between the marks, the marks
// as far in as lead, the line holding them.
func notionMarkdownHeldUnder(lead string, blocks []string) []string {
	return append(append([]string{lead + notionMarkdownHeldUnderOpen}, blocks...), lead+notionMarkdownHeldUnderClose)
}

// notionMarkdownHeldUnderLines are the lines between the marks opening at
// lines[start], and how many lines they take with their marks; none when no
// mark opens there or nothing closes it.
func notionMarkdownHeldUnderLines(lines []string, start int) ([]string, int) {
	if strings.TrimSpace(lines[start]) != notionMarkdownHeldUnderOpen {
		return nil, 0
	}
	depth := 0
	for index := start + 1; index < len(lines); index++ {
		switch strings.TrimSpace(lines[index]) {
		case notionMarkdownHeldUnderOpen:
			depth++
		case notionMarkdownHeldUnderClose:
			if depth == 0 {
				return lines[start+1 : index], index - start + 1
			}
			depth--
		}
	}
	return nil, 0
}

// notionMarkdownVersion2HeldRunsBefore is the page's "v2" Markdown before a
// write with the blocks its lines hold under them between the marks, so
// its blocks read where they stand as a write keeping them reads them.
func notionMarkdownVersion2HeldRunsBefore(lines []string) []string {
	runs := notionMarkdownVersion2HeldRuns(lines)
	if len(runs) == 0 {
		return lines
	}
	out, at := []string{}, 0
	for _, run := range runs {
		if run.open < at {
			continue
		}
		line := lines[run.open]
		lead := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		inner := []string{}
		for _, part := range lines[run.open+2 : run.close+1] {
			inner = append(inner, strings.TrimPrefix(part, lead+"  "))
		}
		out = append(append(out, lines[at:run.open+2]...), notionMarkdownHeldUnder(lead, notionMarkdownVersion2HeldRunsBefore(inner))...)
		at = run.close + 1
	}
	return append(out, lines[at:]...)
}

// notionMarkdownFlowEmptyBlock is an empty paragraph's tag, a colored one's
// too, as Leafen reads an empty block; any other line as it is.
func notionMarkdownFlowEmptyBlock(trimmed string) string {
	if notionMarkdownEmptyParagraph.MatchString(trimmed) {
		return "<empty-block/>"
	}
	if colored := notionMarkdownEmptyColoredParagraph.FindStringSubmatch(trimmed); colored != nil {
		return "<empty-block/>" + notionMarkdownEmptyBlockColor(notionMarkdownAttributes(colored[1]))
	}
	return trimmed
}

// notionMarkdownFlowGoesOn is a line ending in a backslash gone on with the
// lines after it, and the last of them.
func notionMarkdownFlowGoesOn(lines []string, index int, trimmed string) (string, int) {
	for strings.HasSuffix(trimmed, `\`) && !strings.HasSuffix(trimmed, `\\`) && index+1 < len(lines) &&
		strings.TrimSpace(lines[index+1]) != "" {
		index++
		trimmed = strings.TrimSuffix(trimmed, `\`) + "<br>" + strings.TrimSpace(lines[index])
	}
	return trimmed, index
}

// notionMarkdownHeldUnderLevel is how far in the blocks between the marks
// opening at line stand, read at depth inside the list items open: a level
// further in than the line holding them, which stands as far in as the mark.
func notionMarkdownHeldUnderLevel(line string, depth int, items []notionMarkdownListItem) int {
	if tabs := len(line) - len(strings.TrimLeft(line, "\t")); tabs > 0 {
		return depth + tabs + 1
	}
	column := len(line) - len(strings.TrimLeft(line, " "))
	for len(items) > 0 && column < items[len(items)-1].content {
		items = items[:len(items)-1]
	}
	if len(items) > 0 {
		return items[len(items)-1].depth + 2
	}
	return depth + 1
}
