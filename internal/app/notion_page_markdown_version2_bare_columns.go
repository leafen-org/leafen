package app

import (
	"regexp"
	"strconv"
	"strings"
)

// A page may hold a column out of any list (Markdown's <column> standing
// alone makes one), which its "v2" Markdown writes as <column>…</column>,
// an empty one <column></column> (bareColumn). A "v2" write refuses a
// <column> no <columns> holds; but the page's own such columns, written
// back as they were read, are read as the columns they are, so a page
// holding one is still written to (a change elsewhere on it, or more added
// at its end) and keeps them where they stand with their blocks in them.
// They are told by number: a write holding no more of them than the page
// held reads them all as columns; one holding more makes a new one, and is
// refused as any bare column is. The blocks the page's lines hold under
// them are kept the same way (notion_page_markdown_version2_held_runs.go).

var (
	notionMarkdownBareColumnOpening = regexp.MustCompile(`^<column(?:[ \t][^<>]*)?>$`)
	notionMarkdownBareColumnEmpty   = regexp.MustCompile(`^(<column(?:[ \t][^<>]*)?>)</column>$`)
	notionMarkdownBareColumnsOpen   = regexp.MustCompile(`^<columns(?:[ \t][^<>]*)?>$`)
)

// notionMarkdownBareColumn is where a column no <columns> holds stands in
// Markdown's lines: its opening line and its closing one, the same for one
// closed on its line. With under set it is the blocks a line holds under
// it instead (notionMarkdownVersion2HeldRuns): open is that line, a blank
// line after it, and its blocks' lines run to close.
type notionMarkdownBareColumn struct {
	open, close int
	under       bool
}

// notionMarkdownBareColumns are the columns no <columns> holds in Markdown's
// lines, in the order they open, those in code left out.
func notionMarkdownBareColumns(lines []string) []notionMarkdownBareColumn {
	found := []notionMarkdownBareColumn{}
	// stack holds the tags open around a line: "columns", a list's "column",
	// or the line a bare column opened at.
	stack, fence := []string{}, ""
	inList := func() bool { return len(stack) > 0 && stack[len(stack)-1] == "columns" }
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, "`~") == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = notionMarkdownFenceOf(trimmed)
			continue
		}
		switch {
		case notionMarkdownBareColumnsOpen.MatchString(trimmed):
			stack = append(stack, "columns")
		case trimmed == "</columns>" && inList():
			stack = stack[:len(stack)-1]
		case notionMarkdownBareColumnEmpty.MatchString(trimmed):
			if !inList() {
				found = append(found, notionMarkdownBareColumn{open: index, close: index})
			}
		case notionMarkdownBareColumnOpening.MatchString(trimmed):
			if inList() {
				stack = append(stack, "column")
			} else {
				stack = append(stack, strconv.Itoa(index))
				found = append(found, notionMarkdownBareColumn{open: index, close: -1})
			}
		case trimmed == "</column>" && len(stack) > 0 && stack[len(stack)-1] != "columns":
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if opened, err := strconv.Atoi(top); err == nil {
				for at := range found {
					if found[at].open == opened {
						found[at].close = index
					}
				}
			}
		}
	}
	closed := found[:0]
	for _, column := range found {
		if column.close >= 0 {
			closed = append(closed, column)
		}
	}
	return closed
}

// notionMarkdownVersion2InputKeeping reads a "v2" write's Markdown as
// notionMarkdownVersion2Input does, keeping what the page's Markdown before
// it, before, held (notionMarkdownVersion2KeepingOf): its bare columns read
// as columns, and the blocks its lines hold under them read under them.
func notionMarkdownVersion2InputKeeping(markdown, before string) (string, []notionMarkdownWarning, error) {
	markdown = strings.ReplaceAll(strings.ReplaceAll(markdown, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(markdown, "\n")
	keeping := notionMarkdownVersion2KeepingOf(lines, before)
	spans := keeping.spans(lines)
	if len(spans) == 0 {
		return notionMarkdownVersion2Input(markdown)
	}
	if read, warnings, kept, err := notionMarkdownVersion2KeptSpans(lines, spans, keeping); kept {
		return read, warnings, err
	}
	return notionMarkdownVersion2Input(markdown)
}

// notionMarkdownVersion2KeptColumnMark stands for what is kept while the
// rest is read; no text a write sends holds these characters.
func notionMarkdownVersion2KeptColumnMark(number int) string {
	return "\U000FFFF6" + strconv.Itoa(number) + "\U000FFFF7"
}

// notionMarkdownVersion2Kept is what a mark stands for: a column's lines as
// read, or the blocks under a line, read, to stand under it
// (notionMarkdownHeldUnder).
type notionMarkdownVersion2Kept struct {
	read  string
	under bool
}

// notionMarkdownVersion2KeptSpans reads lines with what they keep (spans):
// each outermost bare column stands as a line of its own while the rest is
// read, and is then put back, its tag as written and its blocks read as
// "v2" blocks are; the blocks a line holds under it stand so in their own
// place, the line read with the rest, and come back read the same way,
// marked to stand under it (notionMarkdownHeldUnder). kept is false when a
// line standing for one didn't come back, which reads the Markdown as any
// other.
func notionMarkdownVersion2KeptSpans(
	lines []string, spans []notionMarkdownBareColumn, keeping notionMarkdownVersion2Keeping,
) (string, []notionMarkdownWarning, bool, error) {
	written, held, warnings, at := []string{}, []notionMarkdownVersion2Kept{}, []notionMarkdownWarning{}, 0
	for _, column := range spans {
		if column.open < at {
			continue
		}
		line := lines[column.open]
		lead := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		if column.under {
			inner := []string{}
			for _, part := range lines[column.open+2 : column.close+1] {
				inner = append(inner, strings.TrimPrefix(part, lead+"  "))
			}
			read, said, ok, err := notionMarkdownVersion2KeptRead(inner, keeping)
			if !ok || err != nil {
				return "", nil, ok, err
			}
			warnings = append(warnings, said...)
			written = append(append(written, lines[at:column.open+1]...), "", lead+notionMarkdownVersion2KeptColumnMark(len(held)), "")
			held, at = append(held, notionMarkdownVersion2Kept{read: read, under: true}), column.close+1
			continue
		}
		opening := strings.TrimSpace(line)
		if match := notionMarkdownBareColumnEmpty.FindStringSubmatch(opening); match != nil {
			opening = match[1]
		}
		inner := []string{}
		for _, part := range lines[min(column.open+1, column.close):column.close] {
			inner = append(inner, strings.TrimPrefix(part, lead))
		}
		kept := []string{lead + opening + "</column>"}
		if strings.TrimSpace(strings.Join(inner, "")) != "" {
			read, said, ok, err := notionMarkdownVersion2KeptRead(inner, keeping)
			if !ok || err != nil {
				return "", nil, ok, err
			}
			warnings = append(warnings, said...)
			kept = []string{lead + opening}
			for _, part := range strings.Split(read, "\n") {
				kept = append(kept, lead+part)
			}
			kept = append(kept, lead+"</column>")
		}
		written = append(append(written, lines[at:column.open]...), "", lead+notionMarkdownVersion2KeptColumnMark(len(held)), "")
		held, at = append(held, notionMarkdownVersion2Kept{read: strings.Join(kept, "\n")}), column.close+1
	}
	written = append(written, lines[at:]...)
	read, said, err := notionMarkdownVersion2Input(strings.Join(written, "\n"))
	if err != nil {
		return "", nil, true, err
	}
	out, returned := strings.Split(read, "\n"), 0
	for index, line := range out {
		trimmed := strings.TrimSpace(line)
		for number, kept := range held {
			if trimmed != notionMarkdownVersion2KeptColumnMark(number) {
				continue
			}
			out[index], returned = kept.read, returned+1
			if kept.under {
				// Between the marks that read them under the line before.
				out[index] = strings.Join(notionMarkdownHeldUnder(line[:len(line)-len(strings.TrimLeft(line, " \t"))], strings.Split(kept.read, "\n")), "\n")
			}
		}
	}
	if returned != len(held) {
		return "", nil, false, nil
	}
	return strings.Join(out, "\n"), append(said, warnings...), true, nil
}

// notionMarkdownVersion2KeptRead reads the lines a kept column or line holds
// as "v2" blocks, what they keep in turn kept too; ok as in
// notionMarkdownVersion2KeptSpans.
func notionMarkdownVersion2KeptRead(inner []string, keeping notionMarkdownVersion2Keeping) (string, []notionMarkdownWarning, bool, error) {
	if nested := keeping.spans(inner); len(nested) > 0 {
		return notionMarkdownVersion2KeptSpans(inner, nested, keeping)
	}
	read, said, err := notionMarkdownVersion2Input(strings.Join(inner, "\n"))
	return read, said, true, err
}
