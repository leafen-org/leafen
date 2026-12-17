package listdoc

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/richtext"
)

// WriteCSV writes a list's items as a table: its columns' names, then a line
// to each item, a subtask's after its own item.
func WriteCSV(to io.Writer, columns []Column, items []Item, names Names) error {
	writer := csv.NewWriter(to)
	line := []string{}
	for _, column := range columns {
		line = append(line, safe(column.Name))
	}
	if err := writer.Write(line); err != nil {
		return err
	}
	for _, item := range items {
		line = line[:0]
		for _, column := range columns {
			line = append(line, safe(column.words(item, names)))
		}
		if err := writer.Write(line); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

// words is an item's cell as a CSV has it.
func (column Column) words(item Item, names Names) string {
	switch column.Type {
	case "created_by", "last_edited_by":
		by := item.CreatedBy
		if column.Type == "last_edited_by" {
			by = item.UpdatedBy
		}
		if name := names.Users[by]; name != "" {
			return name
		}
		return by
	case "created_time", "last_edited_time":
		at := item.CreatedAt
		if column.Type == "last_edited_time" {
			at = item.UpdatedAt
		}
		return time.Unix(at, 0).UTC().Format(time.RFC3339)
	}
	return column.Text(item.Cells[column.ID], names)
}

// safe keeps a spreadsheet from running a cell's words as a formula.
func safe(words string) string {
	if words != "" && strings.ContainsRune("=+-@\t\r", rune(words[0])) {
		if _, err := strconv.ParseFloat(words, 64); err != nil && !phoneWords.MatchString(words) {
			return "'" + words
		}
	}
	return words
}

// ReadCSV reads a table as a list: its first line names the columns, and
// each column takes the type all of its cells fit — a number, a day, a
// checkbox, an email or web address — or words. The first column is the
// items' names.
func ReadCSV(from io.Reader) ([]Column, []map[string]json.RawMessage, error) {
	reader := csv.NewReader(from)
	reader.FieldsPerRecord, reader.LazyQuotes = -1, true
	lines, err := reader.ReadAll()
	if err != nil {
		return nil, nil, bad("invalid_csv", "%v", err)
	}
	if len(lines) == 0 || len(lines[0]) == 0 {
		return nil, nil, bad("invalid_csv", "no columns")
	}
	if len(lines)-1 > MostRows {
		return nil, nil, bad("over_row_maximum", "a list has at most %d items", MostRows)
	}
	head := lines[0]
	head[0] = strings.TrimPrefix(head[0], "\xef\xbb\xbf")
	columns := []Column{}
	for i, name := range head {
		if name = strings.TrimSpace(name); name == "" {
			name = "Column " + strconv.Itoa(i+1)
		}
		if utf8.RuneCountInString(name) > MostTitle {
			name = string([]rune(name)[:MostTitle])
		}
		column := Column{Key: "column_" + strconv.Itoa(i+1), Name: name, Type: "text", Primary: i == 0}
		if i > 0 {
			column.Type = kindOf(lines[1:], i)
		}
		columns = append(columns, column)
	}
	if columns, err = Columns(columns); err != nil {
		return nil, nil, err
	}
	rows := []map[string]json.RawMessage{}
	for _, line := range lines[1:] {
		row := map[string]json.RawMessage{}
		for i, words := range line {
			words = strings.TrimSpace(words)
			if i >= len(columns) || words == "" {
				continue
			}
			value, err := columns[i].fromWords(words)
			if err != nil {
				return nil, nil, err
			}
			if len(value) > 0 {
				row[columns[i].ID] = value
			}
		}
		rows = append(rows, row)
	}
	return columns, rows, nil
}

// kindOf is the type every cell of a CSV's column fits.
func kindOf(lines [][]string, at int) string {
	fits := []string{"number", "date", "checkbox", "email", "link"}
	some := false
	for _, line := range lines {
		if at >= len(line) || strings.TrimSpace(line[at]) == "" {
			continue
		}
		some = true
		words := strings.TrimSpace(line[at])
		fits = slices.DeleteFunc(fits, func(kind string) bool {
			_, err := (Column{Type: kind}).fromWords(words)
			return err != nil
		})
	}
	if !some || len(fits) == 0 {
		return "text"
	}
	return fits[0]
}

// fromWords reads a CSV's cell as its column holds it.
func (column Column) fromWords(words string) (json.RawMessage, error) {
	var given any
	switch name := column.Holds(); name {
	case "number":
		number, err := strconv.ParseFloat(strings.ReplaceAll(words, ",", ""), 64)
		if err != nil {
			return nil, bad("invalid_csv", "%q is no number", words)
		}
		given = []float64{number}
	case "checkbox":
		switch strings.ToUpper(words) {
		case "TRUE":
			given = true
		case "FALSE":
			given = false
		default:
			return nil, bad("invalid_csv", "%q is no checkbox", words)
		}
	case "link":
		if !strings.HasPrefix(words, "http://") && !strings.HasPrefix(words, "https://") {
			return nil, bad("invalid_csv", "%q is no address", words)
		}
		given = []Link{{URL: words}}
	case "rich_text":
		return readText(json.RawMessage(richtext.Of(words)))
	default:
		given = []string{words}
	}
	raw, err := json.Marshal(given)
	if err != nil {
		return nil, err
	}
	return column.Read(map[string]json.RawMessage{column.Holds(): raw}, Places{})
}
