//go:build !leafen_noapps

package app

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// What is in a shared file, as the README of its repository tells whoever
// comes by: its tables with their properties, where those lead, their views,
// and what runs by itself. Leafen writes it of the file's own bytes, by the
// look the window before an import shows (bringin.Service.Look), when its maker
// asks for the list (take_links_submission.go); the review's check writes it
// again and holds the README to it. It is there to be read about: what is
// decided on is the file's own (share_check_files.go).
//
// A name in it is whatever the file says, so none is let be anything but one:
// on a line of its own making, between backticks no name can end.

const (
	readmeInsideHeading = "## What is in it"
	// readmeInsideMost is how many lines of names are written in all, the rest counted.
	readmeInsideMost = 600
	readmeNameMost   = 80
	readmeStepsMost  = broughtStepsMost
)

// readmeName writes a name of the file's for Markdown to show as it is: in a
// table, where a bar ends a cell even between backticks, with that kept from it.
func readmeName(name string) string {
	name = meant.OneLine(name, readmeNameMost)
	if name == "" {
		return "(no name)"
	}
	longest, run := 0, 0
	for _, letter := range name {
		if run++; letter != '`' {
			run = 0
		}
		longest = max(longest, run)
	}
	if strings.HasPrefix(name, "`") || strings.HasSuffix(name, "`") {
		name = " " + name + " "
	}
	fence := strings.Repeat("`", longest+1)
	return fence + name + fence
}

// readmeCell keeps a bar in a table's cell. One after a backslash is moved off
// it: some that draw Markdown take the two backslashes for one kept, and the
// bar for the cell's end.
func readmeCell(text string) string {
	return strings.NewReplacer(`\|`, `\ \|`, "|", `\|`).Replace(text)
}

func readmeTold(told bringin.Told) string {
	words := told.Words
	said := strings.Builder{}
	for _, name := range told.Names {
		before, after, _ := strings.Cut(words, "%s")
		said.WriteString(before + readmeName(name))
		words = after
	}
	return said.String() + words
}

type readmeInside struct {
	strings.Builder
	left int
}

// some is how many of a list are written, and says after it how many weren't.
func (writing *readmeInside) some(n int) (int, func(one, many string)) {
	shown := min(n, writing.left)
	writing.left -= shown
	return shown, func(one, many string) {
		switch rest := n - shown; {
		case rest == 1:
			fmt.Fprintf(writing, "And 1 more %s.\n\n", one)
		case rest > 1:
			fmt.Fprintf(writing, "And %d more %s.\n\n", rest, many)
		}
	}
}

// sharedReadmeInside is the part of the README that says what is in a file.
func sharedReadmeInside(about bringin.About, parts []sharedListPart) string {
	writing := &readmeInside{left: readmeInsideMost}
	writing.WriteString(readmeInsideHeading + "\n\n")
	heading := "### "
	for _, part := range parts {
		if len(parts) > 1 {
			title := ""
			if at := slices.IndexFunc(about.Parts, func(one bringin.Part) bool { return one.N == part.N }); at >= 0 {
				title = about.Parts[at].Title
			}
			fmt.Fprintf(writing, "### %s\n\n", readmeName(title))
			heading = "#### "
		}
		if counted := countedSaid(part.Holds.Counts); counted[1] != "" {
			fmt.Fprintf(writing, "%s.\n\n", counted[1])
		}
		tables, more := writing.some(len(part.Holds.Inside.Tables))
		for _, table := range part.Holds.Inside.Tables[:tables] {
			writing.table(heading, table)
		}
		more("table", "tables")
		writing.runs(part.Holds.Inside.Runs)
	}
	return strings.TrimRight(writing.String(), "\n") + "\n"
}

func (writing *readmeInside) table(heading string, table bringin.Table) {
	fmt.Fprintf(writing, "%s%s\n\n", heading, readmeName(table.Name))
	columns, more := writing.some(len(table.Columns))
	if columns > 0 {
		writing.WriteString("| Name | Type | Connected to |\n| --- | --- | --- |\n")
		for _, column := range table.Columns[:columns] {
			fmt.Fprintf(writing, "| %s | %s | %s |\n", readmeCell(readmeName(column.Name)), column.Type, readmeCell(readmeTold(column.Leads)))
		}
		writing.WriteString("\n")
	}
	more("column", "columns")
	views, more := writing.some(len(table.Views))
	if views > 0 {
		said := []string{}
		for _, view := range table.Views[:views] {
			said = append(said, fmt.Sprintf("%s (%s)", readmeName(view.Name), view.Type))
		}
		fmt.Fprintf(writing, "Views: %s\n\n", strings.Join(said, ", "))
	}
	more("view", "views")
	writing.runs(table.Runs)
}

func (writing *readmeInside) runs(runs []bringin.Run) {
	shown, more := writing.some(len(runs))
	if shown > 0 {
		writing.WriteString("Runs by itself:\n\n")
		for _, run := range runs[:shown] {
			does := []string{readmeTold(run.Starts)}
			for _, step := range run.Does[:min(len(run.Does), readmeStepsMost)] {
				does = append(does, readmeTold(step))
			}
			switch rest := max(len(run.Does)-readmeStepsMost, 0) + run.More; {
			case len(run.Does) == 0:
				does = append(does, "does nothing yet")
			case rest == 1:
				does = append(does, "and takes 1 more step")
			case rest > 1:
				does = append(does, fmt.Sprintf("and takes %d more steps", rest))
			}
			off := ""
			if run.Off {
				off = " (turned off)"
			}
			fmt.Fprintf(writing, "- %s%s: %s\n", readmeName(run.Name), off, strings.Join(does, ", "))
		}
		writing.WriteString("\n")
	}
	more("thing that runs by itself", "things that run by themselves")
}

// readme holds the README at path, of the repository the file is in, to what is
// in the file.
func (looks *shareLook) readme(path string) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		looks.found(shareFoundReadme, "README.md", "it wasn't at its address")
		return nil
	}
	if err != nil {
		return err
	}
	if line, how := readmeDiffers(string(raw), looks.report.Readme); how != "" {
		looks.found(shareFoundReadme, fmt.Sprintf("README.md line %d", line), how+"; what it has to say is readme in this report")
	}
	return nil
}

// readmeDiffers is the first line of a README where the part that says what is
// in the file, which is there once, isn't what the file has, and how it differs.
func readmeDiffers(readme, has string) (int, string) {
	lines, line, within, first, last := []string{}, 0, false, 0, 1
	for words := range strings.Lines(has) {
		if words = strings.TrimSpace(words); words != "" {
			lines = append(lines, words)
		}
	}
	said := func(words string) string { return fmt.Sprintf("%q", appOneLine(words, readmeNameMost)) }
	for words := range strings.Lines(readme) {
		line++
		words = strings.TrimSpace(words)
		if strings.HasPrefix(words, "# ") || strings.HasPrefix(words, "## ") {
			if within = words == readmeInsideHeading; within && first == 0 {
				first = line
			}
		}
		if !within || words == "" {
			continue
		}
		if len(lines) == 0 {
			return line, said(words) + " isn't of the file"
		}
		if words != lines[0] {
			return line, said(words) + " isn't " + said(lines[0])
		}
		lines, last = lines[1:], line
	}
	if len(lines) > 0 {
		return last, said(lines[0]) + " is missing"
	}
	if !readmeHeads(readme) {
		return first, said(readmeInsideHeading) + " is in a comment, code or a list, and isn't drawn as a heading"
	}
	return 0, ""
}

// readmeHeads says whether what is in the file is drawn under its heading: its
// lines may all be there and be in a comment, or in code that wasn't closed.
func readmeHeads(readme string) bool {
	source := []byte(readme)
	for block := goldmark.DefaultParser().Parse(text.NewReader(source)).FirstChild(); block != nil; block = block.NextSibling() {
		if heading, ok := block.(*ast.Heading); ok && heading.Level == 2 && "## "+string(heading.Lines().Value(source)) == readmeInsideHeading {
			return true
		}
	}
	return false
}
