package app

import (
	"regexp"
	"slices"
	"strings"
)

// A page's "v2" Markdown writes the blocks some lines hold two spaces further
// in, after a blank line (notionMarkdownWriter.under): an <unknown/> line's
// — an old template block's, a breadcrumb's, any block Markdown can't
// write — a divider's, a file's and a link to a page's. A "v2" write reads
// such indented lines as blocks of their own where the line stands, so the
// first write anywhere on a page holding one moved its blocks out of it. The
// page's own such lines, written back as they were read, keep their blocks
// under them: a write holding no more lines holding blocks, each as written,
// than the page's Markdown before it held keeps them all, as the page's bare
// columns are kept (notion_page_markdown_version2_bare_columns.go); a line a
// write gives indented lines the page's didn't hold is read as any other.
// Kept blocks come back between marks that read them under their line
// (notion_page_markdown_held_under.go), and the page's Markdown before the
// write reads its own so too, so each stays the block it was.

var (
	// notionMarkdownVersion2MediaLine is a file's, a PDF's, a video's, a
	// sound's or a picture's tag on its line, closed in itself or around its
	// caption, or the closing tag a caption over lines ends in.
	notionMarkdownVersion2MediaLine = regexp.MustCompile(
		`^(?:<(?:file|pdf|video|audio|image)(?:[ \t][^<>]*)?(?:/>|>.*</(?:file|pdf|video|audio|image)>)|</(?:file|pdf|video|audio|image)>)$`)
	notionMarkdownVersion2EquationOpen = regexp.MustCompile(`^<equation(?:[ \t][^<>]*)?>$`)
)

// notionMarkdownVersion2Holder tells a line "v2" writes a block's blocks
// under (trimmed).
func notionMarkdownVersion2Holder(trimmed string) bool {
	return trimmed == "---" || notionMarkdownUnknownPattern.MatchString(trimmed) ||
		notionMarkdownLinkToPagePattern.MatchString(trimmed) || notionMarkdownVersion2MediaLine.MatchString(trimmed) ||
		notionMarkdownImagePattern.MatchString(trimmed)
}

// notionMarkdownVersion2HeldRuns are the blocks lines hold under them, each
// a line holding blocks, a blank line, and the lines two spaces further in
// than it up to the last before one that isn't (blank lines between them
// too): open is the line, close the last of its blocks' lines, under set.
// Lines in code and equations hold none.
func notionMarkdownVersion2HeldRuns(lines []string) []notionMarkdownBareColumn {
	found, fence, equation := []notionMarkdownBareColumn{}, "", ""
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case fence != "":
			if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, "`~") == "" {
				fence = ""
			}
			continue
		case equation != "":
			if trimmed == equation {
				equation = ""
			}
			continue
		case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
			fence = notionMarkdownFenceOf(trimmed)
			continue
		case trimmed == "$$":
			equation = "$$"
			continue
		case notionMarkdownVersion2EquationOpen.MatchString(trimmed):
			equation = "</equation>"
			continue
		}
		if index+2 >= len(lines) || strings.TrimSpace(lines[index+1]) != "" || !notionMarkdownVersion2Holder(trimmed) {
			continue
		}
		in, end := line[:len(line)-len(strings.TrimLeft(line, " \t"))]+"  ", -1
		for at := index + 2; at < len(lines); at++ {
			if strings.TrimSpace(lines[at]) == "" {
				continue
			}
			if !strings.HasPrefix(lines[at], in) {
				break
			}
			end = at
		}
		if end >= 0 {
			found = append(found, notionMarkdownBareColumn{open: index, close: end, under: true})
		}
	}
	return found
}

// notionMarkdownVersion2Keeping is what a "v2" write keeps of the page's
// own: its bare columns, and the blocks under the lines holders names.
type notionMarkdownVersion2Keeping struct {
	columns bool
	holders map[string]bool
}

// notionMarkdownVersion2KeepingOf is what a write's lines keep of the page's
// Markdown before them: its bare columns when they are no more than before's,
// and the blocks under each line holding them, by the line as written, when
// it holds them no more often than in before.
func notionMarkdownVersion2KeepingOf(lines []string, before string) notionMarkdownVersion2Keeping {
	keeping := notionMarkdownVersion2Keeping{holders: map[string]bool{}}
	columns, runs := notionMarkdownBareColumns(lines), notionMarkdownVersion2HeldRuns(lines)
	if len(columns) == 0 && len(runs) == 0 {
		return keeping
	}
	previous := strings.Split(strings.ReplaceAll(strings.ReplaceAll(before, "\r\n", "\n"), "\r", "\n"), "\n")
	keeping.columns = len(columns) > 0 && len(columns) <= len(notionMarkdownBareColumns(previous))
	if len(runs) == 0 {
		return keeping
	}
	held, holds := map[string]int{}, map[string]int{}
	for _, run := range notionMarkdownVersion2HeldRuns(previous) {
		held[strings.TrimSpace(previous[run.open])]++
	}
	for _, run := range runs {
		holds[strings.TrimSpace(lines[run.open])]++
	}
	for line, count := range holds {
		keeping.holders[line] = count <= held[line]
	}
	return keeping
}

// spans are what lines keep, in the order they open.
func (keeping notionMarkdownVersion2Keeping) spans(lines []string) []notionMarkdownBareColumn {
	spans := []notionMarkdownBareColumn{}
	if keeping.columns {
		spans = notionMarkdownBareColumns(lines)
	}
	if len(keeping.holders) > 0 {
		for _, run := range notionMarkdownVersion2HeldRuns(lines) {
			if keeping.holders[strings.TrimSpace(lines[run.open])] {
				spans = append(spans, run)
			}
		}
	}
	slices.SortStableFunc(spans, func(a, b notionMarkdownBareColumn) int { return a.open - b.open })
	return spans
}
