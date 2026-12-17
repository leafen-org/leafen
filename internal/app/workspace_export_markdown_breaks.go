package app

import (
	"regexp"
	"strings"
)

// A table's cell has one line in Markdown, so a line break in it is written
// as a <br> (tableMarkdown), which every Markdown tool and Leafen's import
// read as a line break (workspace_import_markdown_breaks.go). Two things
// would not come back from that as they were:
//
//   - words that spell a <br> themselves, in a cell or anywhere else, so
//     theirs is escaped, \<br>, which reads as its letters;
//   - inline code over several lines in a cell, as code holds a <br> as its
//     letters: each of its lines is code of its own, the breaks between
//     them outside it. An equation's line end there is a space, which is
//     the same in TeX.

var workspaceExportMarkdownSpelledBreak = regexp.MustCompile(`(?i)(\\*)(<br\s*/?>)`)

// workspaceExportMarkdownWords is words outside code as Markdown writes
// them: a <br> they spell escaped, a backslash right before it too.
func workspaceExportMarkdownWords(words string) string {
	return workspaceExportMarkdownSpelledBreak.ReplaceAllString(words, `${1}${1}\${2}`)
}

// workspaceExportMarkdownCellRuns is a cell's runs as one line of Markdown
// can hold them.
func workspaceExportMarkdownCellRuns(runs []workspaceExportTextRun) []workspaceExportTextRun {
	cell := make([]workspaceExportTextRun, 0, len(runs))
	for _, run := range runs {
		run.Equation = strings.ReplaceAll(run.Equation, "\n", " ")
		if !run.Code || !strings.Contains(run.Text, "\n") {
			cell = append(cell, run)
			continue
		}
		for index, line := range strings.Split(run.Text, "\n") {
			if index > 0 {
				cell = append(cell, workspaceExportTextRun{Text: "\n"})
			}
			if line != "" {
				part := run
				part.Text = line
				cell = append(cell, part)
			}
		}
	}
	return cell
}
