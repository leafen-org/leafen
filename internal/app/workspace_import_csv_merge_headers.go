package app

import (
	"cmp"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// A CSV merged into a database without saying where each column goes pairs
// its columns with the database's properties as Notion's "CSV와 병합" does
// before anyone changes a choice in its column window (seen 2026-12-01 in
// two tabs, and so the merge window's first choices, csvMergeImportModel.ts
// defaultCSVMergeChoices): a column fills the property its header names,
// letter case and the spaces around the header aside — the spaces inside
// it count ("Start  Day" doesn't name "Start Day", nor "NoteText" "Note
// Text"); while no header names the title property, the first other column
// read as text fills it; every other column makes a new property named as
// its header, of the type its values read as by the rule a CSV sent without
// its columns' types takes (inferWorkspaceImportCSVType; the window, which
// shows its choices first, reads a column by a looser rule of its own), text
// when no new property takes that type. A property no header names is left
// empty in the new rows. So an agent's one call with the CSV alone puts its
// rows where a person pressing "가져오기" at once would.

// workspaceCSVMergeColumnsByHeader is, for each of a CSV's columns in
// order, the property it fills, and the new properties among them. The
// first record names the columns, a blank or repeated name as a new
// database's columns are named (workspaceImportCSVHeaders, in locale); the
// records after it give a new property's type, a select's names counted in
// those of sample, the records the CSV's first bytes hold
// (workspaceImportCSVOptionSample).
func workspaceCSVMergeColumnsByHeader(
	records, sample [][]string,
	locale string,
	stored []workspaceCSVMergeProperty,
) ([]string, []workspaceCSVMergeNewProperty, error) {
	width := 0
	for _, record := range records {
		width = max(width, len(record))
	}
	if width > maxWorkspaceCSVMergeColumns {
		return nil, nil, workspaceImportInvalid(fmt.Sprintf("the CSV has %d columns, over %d", width, maxWorkspaceCSVMergeColumns))
	}
	headers := workspaceImportCSVHeaders(records[0], width, locale)
	properties := make([]workspaceCSVMergeProperty, 0, len(stored))
	for _, property := range stored {
		if _, writable := workspaceCSVMergeWritable[property.Type]; writable {
			properties = append(properties, property)
		}
	}
	used := map[string]bool{}
	columns := make([]string, width)
	// A column goes to the property of its very words first, "Note " beside a
	// "Note" being another's name, then to one whose name reads the same. A
	// blank header names none, a title with no name neither.
	for _, matches := range []func(index int, name string) bool{
		func(index int, name string) bool {
			return name != "" && index < len(records[0]) && comparedText(records[0][index]) == comparedText(name)
		},
		func(index int, name string) bool {
			return strings.ToLower(strings.TrimSpace(comparedText(name))) == strings.ToLower(strings.TrimSpace(comparedText(headers[index])))
		},
	} {
		for index := range headers {
			for _, property := range properties {
				if columns[index] == "" && !used[property.ID] && matches(index, property.Name) {
					columns[index], used[property.ID] = property.ID, true
				}
			}
		}
	}
	types := make([]string, width)
	for index := range width {
		values := []string{}
		for _, record := range records[1:] {
			if index < len(record) && strings.TrimSpace(record[index]) != "" {
				values = append(values, strings.TrimSpace(record[index]))
			}
		}
		types[index], _ = inferWorkspaceImportCSVType(values)
		if types[index] == graphValueTypeRichText {
			types[index] = cmp.Or(workspaceImportCSVOptionsType(records[1:], sample[min(len(sample), 1):], index, workspaceCSVMergeNewOptionNameRunes), types[index])
		}
		if _, made := workspaceCSVMergeNewTypes[types[index]]; !made {
			types[index] = graphValueTypeRichText
		}
	}
	for _, property := range properties {
		if property.Type != graphValueTypeTitle || used[property.ID] {
			continue
		}
		for index := range width {
			if columns[index] == "" && types[index] == graphValueTypeRichText {
				columns[index], used[property.ID] = property.ID, true
				break
			}
		}
		break
	}
	created := []workspaceCSVMergeNewProperty{}
	for index := range width {
		if columns[index] != "" {
			continue
		}
		config := map[string]any{}
		if types[index] == graphValueTypeNumber {
			// As a new database's number column, and Notion's new one ("number").
			config["numberFormat"] = "number"
		}
		property := workspaceCSVMergeNewProperty{
			ID: security.RandomString(15), Name: headers[index], Type: types[index], Config: config,
		}
		columns[index] = property.ID
		created = append(created, property)
	}
	return columns, created, nil
}
