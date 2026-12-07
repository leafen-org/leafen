package app

import (
	"encoding/csv"
	"regexp"
	"strings"
	"unicode/utf8"
)

// A CSV column of a few names over and over is a select, as Notion's CSV
// window reads one when no other type takes it (seen 2026-12-05, twice, in
// fresh tabs; the window's own reading is web/src/lib/csvOptionColumns.ts):
// the rows the file's first 20 KiB hold decide, at most the first hundred —
// the last of them as far as those bytes reach, cut off there mid-row or
// mid-name, as Notion's window reads only so much of a file (seen 2026-12-06
// in its new-database and merge windows, two tabs: rows of about 1.1 KB gave
// 19 rows, of 1.2 KB 17, rows of 1,000 Korean letters 7 — the bytes, not the
// letters, count — and a 19 KB file all its hundred). Few differ when they
// number fewer than the square root of those written — 2 in 5, 3 in 10, 4 in
// 20, 7 in 50, 9 in 100, never 10 in 100 or 3 in 9 — the same in another
// letter case once. A column where a cell lists more than one name is a
// multi-select when the names its cells' commas part are few ("Red, Blue"
// two, the spaces around a comma aside); else, or with no cell listing more,
// it is a select when its filled cells, each whole, are few: one cell of
// twelve new names among a hundred of two, or a hundred cells of three lists
// of fifteen names, is a select of whole cells (seen 2026-12-06 in its
// new-database window, two tabs; a hundred cells of twelve such lists, or
// each with its own second name, stay text). Notion's import of such a select
// then fails whole; Leafen's keeps each cell as one option. Spaces at a
// cell's ends count as written: " Open" and "Open " are names of their own.
// A name's length doesn't count for a new database, whose option keeps its
// name whole however long, as Notion's import keeps one
// (workspaceCSVMergeColumn.option); a merge's new property takes no option
// longer than a merge's new option may be (workspaceCSVMergeNewOptionNameRunes),
// so a column holding one, in any row, stays text there, its words kept
// whole. A CSV sent without its columns' types, one in a ZIP and one merged
// by its headers read a column so once no other type takes it
// (inferWorkspaceImportCSVType), which reads every row.

const (
	workspaceImportCSVOptionSampleRows  = 100
	workspaceImportCSVOptionSampleBytes = 20 * 1024
)

var workspaceImportCSVNameSeparator = regexp.MustCompile(`\s*,\s*`)

// workspaceImportCSVOptionSample is the records the first
// workspaceImportCSVOptionSampleBytes of a CSV hold, read with its delimiter,
// the header among them and the last as far as those bytes reach; a record
// the cut leaves unreadable ends them.
func workspaceImportCSVOptionSample(value string) [][]string {
	reader := csv.NewReader(strings.NewReader(value[:min(len(value), workspaceImportCSVOptionSampleBytes)]))
	reader.FieldsPerRecord = -1
	reader.Comma = newWorkspaceImportCSVReader(value).Comma
	records := [][]string{}
	for {
		record, err := reader.Read()
		if err != nil {
			return records
		}
		if workspaceImportCSVRowHasValue(record) {
			records = append(records, record)
		}
	}
}

// workspaceImportCSVCellNames are the names a cell's commas part.
func workspaceImportCSVCellNames(cell string) []string {
	names := []string{}
	for _, name := range workspaceImportCSVNameSeparator.Split(cell, -1) {
		if strings.TrimSpace(name) != "" {
			names = append(names, name)
		}
	}
	return names
}

// workspaceImportCSVOptionsType is the type a column of few names takes, its
// names and cells counted in the sample's rows (workspaceImportCSVOptionSample,
// its header aside) and every row read for what keeps it text (a row too
// short for the column a blank cell): a select or a multi-select, or "" when
// it isn't one or, longestName above 0, an option it would make from any row
// is longer than that.
func workspaceImportCSVOptionsType(rows, sample [][]string, column, longestName int) string {
	for _, row := range rows {
		// A cell mentioning a page an export's import brings keeps its
		// mention as text (workspace_import_csv_mentions.go).
		if column < len(row) && workspaceImportCSVMentionPattern.MatchString(row[column]) {
			return ""
		}
	}
	names, wholes := map[string]bool{}, map[string]bool{}
	written, filled, listed := 0, 0, false
	for _, row := range sample[:min(len(sample), workspaceImportCSVOptionSampleRows)] {
		if column >= len(row) {
			continue
		}
		parts := workspaceImportCSVCellNames(row[column])
		if len(parts) == 0 {
			continue
		}
		listed = listed || len(parts) > 1
		written += len(parts)
		filled++
		wholes[strings.ToLower(row[column])] = true
		for _, name := range parts {
			names[strings.ToLower(name)] = true
		}
	}
	optionType, options := "", workspaceImportCSVCellNames
	switch {
	case listed && len(names)*len(names) < written:
		optionType = graphValueTypeMultiSelect
	case filled > 0 && len(wholes)*len(wholes) < filled:
		optionType, options = graphValueTypeSelect, workspaceImportCSVWholeCellOption
	default:
		return ""
	}
	if longestName > 0 {
		for _, row := range rows {
			if column >= len(row) {
				continue
			}
			for _, option := range options(row[column]) {
				if utf8.RuneCountInString(strings.TrimSpace(option)) > longestName {
					return ""
				}
			}
		}
	}
	return optionType
}

// workspaceImportCSVWholeCellOption is the option a select makes of a cell:
// the whole cell, its commas kept.
func workspaceImportCSVWholeCellOption(cell string) []string {
	if len(workspaceImportCSVCellNames(cell)) == 0 {
		return nil
	}
	return []string{cell}
}
