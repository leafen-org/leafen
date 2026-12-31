package app

import (
	"io"
	"strings"
)

// workspaceImportCSVReader reads a CSV's records as the import window reads
// them to show them (web/src/lib/csvImportModel.ts readCSVRecords): a field
// that begins with a quote may hold delimiters, line breaks and doubled
// quotes, one left open to the file's end the rest of it; a quote anywhere
// else is a letter of its field, as in 5" and in a word said "so". Any text is
// read so: a stricter reader refused, as it was brought, a file the window
// had shown well.
type workspaceImportCSVReader struct {
	text  string
	Comma byte
}

func newWorkspaceImportCSVRecords(text string, comma byte) *workspaceImportCSVReader {
	return &workspaceImportCSVReader{text: strings.TrimPrefix(text, "\ufeff"), Comma: comma}
}

// Read is the next record, a blank line's of one empty field, or io.EOF once there is none.
func (reader *workspaceImportCSVReader) Read() ([]string, error) {
	text := reader.text
	if text == "" {
		return nil, io.EOF
	}
	record := []string{}
	field := strings.Builder{}
	quoted := false
	for index := 0; index < len(text); index++ {
		character := text[index]
		switch {
		case quoted && character == '"' && index+1 < len(text) && text[index+1] == '"':
			field.WriteByte('"')
			index++
		case quoted && character == '"':
			quoted = false
		case quoted:
			field.WriteByte(character)
		case character == '"' && field.Len() == 0:
			quoted = true
		case character == reader.Comma:
			record = append(record, field.String())
			field.Reset()
		case character == '\n' || character == '\r':
			if character == '\r' && index+1 < len(text) && text[index+1] == '\n' {
				index++
			}
			reader.text = text[index+1:]
			return append(record, field.String()), nil
		default:
			field.WriteByte(character)
		}
	}
	reader.text = ""
	return append(record, field.String()), nil
}
