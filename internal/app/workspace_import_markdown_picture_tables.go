package app

import (
	"cmp"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	extensionast "github.com/yuin/goldmark/extension/ast"
)

// A table holding a picture in any cell is an inline database at its place,
// where each picture is a file of its row: a table's cell holds words alone,
// and an image written there read as its Markdown. A Markdown file's own
// table and a converted HTML document's (workspace_import_markdown_database.go)
// become one alike. One without a picture stays a table, and one of a single
// column is its cells' blocks (columnTable).
//
//   - The first row names the columns, a column whose name is taken with
//     " 1", " 2" … after it, the title's taken first, and a nameless one its
//     number; a table of one row is a database of that row, its columns all
//     named by their numbers.
//   - The pictures of a row's cells, in order, are its files, in a column
//     after the others, "파일" (Files): an uploaded one, or the address
//     written, named by it, a relative one too. A cell's words are the rest,
//     the spaces around the picture kept.
//   - Every row is a row, an empty one too.
//   - A column's type is the one its words read as, as a CSV's that names no
//     types (inferWorkspaceImportCSVType, workspaceImportCSVOptionsType),
//     whatever their bold or code: a column of numbers with its best one in
//     bold is a column of numbers. One holding a link to another address than
//     its words, a mention or an equation is text, as a number, a date or an
//     option would lose it. Text keeps its formatting.
//   - The title is the first text column without formatting; when no column
//     is one, a new empty one, "제목" (Title), stands before the others.
//   - The pictures in the row that names the columns have no row to be files
//     of, so they stand right before the database.

// pictureTable reads a table holding a picture into its database. It says
// whether the table holds one, and whether the database fits.
func (reader *workspaceImportMarkdownReader) pictureTable(rows [][]ast.Node, width, indent int) (bool, bool) {
	if !reader.holdsCellPicture(rows) {
		return false, true
	}
	// As many columns as a table can hold (table).
	if width > maxGraphTableWidth {
		return true, false
	}
	names, body := []string(nil), rows
	if len(rows) > 1 {
		names, body = make([]string, width), rows[1:]
		for column, cell := range rows[0] {
			for _, image := range reader.takeCellPictures(cell) {
				alone := ast.NewParagraph()
				alone.AppendChild(alone, image)
				if !reader.block(alone, indent) {
					return true, false
				}
			}
			names[column] = reader.plain(cell)
		}
	}
	cells := make([][]pictureTableCell, len(body))
	for row := range body {
		cells[row] = make([]pictureTableCell, width)
		for column, cell := range body[row] {
			cells[row][column] = reader.pictureTableCell(cell)
		}
	}
	return true, reader.pictureDatabase(names, cells, width, indent)
}

// pictureDatabase adds the database of a table's rows, its cells read into
// their words and pictures; names are the words its first row names its
// columns by, nil for a table of one row, which names none.
func (reader *workspaceImportMarkdownReader) pictureDatabase(names []string, cells [][]pictureTableCell, width, indent int) bool {
	filesName := workspaceImportDatabaseColumnName(reader.locale, width+1)
	if names != nil {
		filesName = workspaceImportDatabaseFilesName(reader.locale)
	}
	named := make([]string, width)
	for column := range named {
		if names != nil {
			named[column] = strings.TrimSpace(strings.ReplaceAll(names[column], "\n", " "))
		}
		named[column] = cmp.Or(named[column], workspaceImportDatabaseColumnName(reader.locale, column+1))
	}
	types, formats, title := pictureTableTypes(cells, width)
	taken := map[string]bool{}
	distinct := func(name string) string {
		if utf8.RuneCountInString(name) > maxGraphIdentifierLength {
			name = strings.TrimSpace(string([]rune(name)[:maxGraphIdentifierLength]))
		}
		name = distinctDatabasePropertyName(name, taken)
		taken[name] = true
		return name
	}
	var titled workspaceImportDatabaseColumn
	if title >= 0 {
		titled = newWorkspaceImportDatabaseColumn(distinct(named[title]), graphValueTypeTitle)
	} else {
		titled = newWorkspaceImportDatabaseColumn(distinct(workspaceImportDatabaseTitleName(reader.locale)), graphValueTypeTitle)
	}
	columns := make([]workspaceImportDatabaseColumn, 0, width+2)
	if title < 0 {
		columns = append(columns, titled)
	}
	values := make([]map[string]graphRowValue, len(cells))
	for row := range values {
		values[row] = map[string]graphRowValue{}
	}
	for index := range width {
		column := titled
		if index != title {
			column = newWorkspaceImportDatabaseColumn(distinct(named[index]), types[index])
		}
		config, ok := reader.pictureTableColumn(column, formats[index], cells, index, values)
		if !ok {
			return false
		}
		column.config = config
		columns = append(columns, column)
	}
	files := newWorkspaceImportDatabaseColumn(distinct(filesName), graphValueTypeFiles)
	for row := range cells {
		items := []graphFileValueItem{}
		for _, cell := range cells[row] {
			items = append(items, cell.files...)
		}
		if value, held := workspaceImportDatabaseFiles(items); held {
			values[row][files.id] = value
		}
		if title < 0 {
			values[row][titled.id], _ = workspaceImportDatabaseWords("", nil, graphValueTypeTitle)
		}
	}
	return reader.addDatabase(append(columns, files), values, indent)
}

// pictureTableCell is a cell's words and the pictures among them.
type pictureTableCell struct {
	plain string
	spans []graphTextSpan
	files []graphFileValueItem
}

func (reader *workspaceImportMarkdownReader) pictureTableCell(cell ast.Node) pictureTableCell {
	read := pictureTableCell{}
	for _, image := range reader.takeCellPictures(cell) {
		if item, ok := reader.databaseFile(image); ok {
			read.files = append(read.files, item)
		}
	}
	read.plain, read.spans = reader.inline(cell)
	return read
}

// pictureTableTypes are the columns' types and, for a number, formats, and
// the column that is the title, -1 for none.
func pictureTableTypes(cells [][]pictureTableCell, width int) ([]string, []string, int) {
	words := make([][]string, len(cells))
	for row := range cells {
		words[row] = make([]string, width)
		for column, cell := range cells[row] {
			words[row][column] = cell.plain
		}
	}
	types, formats, title := make([]string, width), make([]string, width), -1
	for column := range width {
		values, formatted, held := []string{}, false, false
		for row := range cells {
			if value := strings.TrimSpace(words[row][column]); value != "" {
				values = append(values, value)
			}
			for _, span := range cells[row][column].spans {
				leads := span.Mention != "" || span.Link != "" && !workspaceImportBareLink(span)
				held = held || leads || span.Equation != ""
				formatted = formatted || leads || span.Bold || span.Italic || span.Strikethrough || span.Underline || span.Code ||
					span.Color != "" || span.Background != ""
			}
		}
		if !held {
			types[column], formats[column] = inferWorkspaceImportCSVType(values)
		}
		if types[column] == "" || types[column] == graphValueTypeFiles {
			types[column] = graphValueTypeRichText
		}
		if types[column] == graphValueTypeRichText && !held {
			types[column] = cmp.Or(workspaceImportCSVOptionsType(words, words, column, 0), types[column])
		}
		if title < 0 && types[column] == graphValueTypeRichText && !formatted {
			title = column
		}
	}
	return types, formats, title
}

// workspaceImportBareLink is whether a link's words are its own address.
func workspaceImportBareLink(span graphTextSpan) bool {
	return span.Link == workspaceImportLinkTarget(workspaceImportAutoLinkAddress(span.Text)) || span.Link == "mailto:"+span.Text
}

// pictureTableColumn puts a column's cells into the rows' values, and gives
// its settings: a number's format and the options its cells name.
func (reader *workspaceImportMarkdownReader) pictureTableColumn(
	column workspaceImportDatabaseColumn, format string, cells [][]pictureTableCell, index int, values []map[string]graphRowValue,
) (json.RawMessage, bool) {
	typed := &workspaceCSVMergeColumn{
		property: workspaceCSVMergeProperty{ID: column.id, Type: column.valueType, Config: "{}"},
		clock:    reader.reading.importerClock(), newDatabase: true,
	}
	if column.valueType == graphValueTypeDate {
		words := make([]string, len(cells))
		for row := range cells {
			words[row] = cells[row][index].plain
		}
		typed.dayOrder = reader.reading.dayOrder(column.name, words, "")
	}
	for row := range cells {
		cell := cells[row][index]
		if column.valueType == graphValueTypeTitle || column.valueType == graphValueTypeRichText {
			if value, ok := workspaceImportDatabaseWords(cell.plain, cell.spans, column.valueType); ok {
				values[row][column.id] = value
			}
			continue
		}
		if strings.TrimSpace(cell.plain) == "" {
			continue
		}
		read := typed.value
		if format == "percent" {
			read = func(text string) (json.RawMessage, bool) { return workspaceImportCSVPercentValue(text, typed.marks) }
		}
		if value, ok := read(strings.TrimSpace(cell.plain)); ok {
			values[row][column.id] = graphRowValue{Type: column.valueType, Value: value}
		}
	}
	config := map[string]any{}
	if column.valueType == graphValueTypeNumber {
		config["numberFormat"] = cmp.Or(format, "number")
	}
	if len(typed.added) > 0 {
		var err error
		if config, err = appendWorkspaceCSVMergeOptions(config, typed.added); err != nil {
			return nil, false
		}
	}
	encoded, err := json.Marshal(config)
	return encoded, err == nil
}

// holdsCellPicture says whether a table's cells hold a picture, right in
// their words or in emphasis, a strikethrough or a link.
func (reader *workspaceImportMarkdownReader) holdsCellPicture(rows [][]ast.Node) bool {
	for _, row := range rows {
		for _, cell := range row {
			held := false
			_ = ast.Walk(cell, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
				if image, ok := node.(*ast.Image); ok && entering {
					_, held = reader.databaseFile(image)
				}
				if held {
					return ast.WalkStop, nil
				}
				return ast.WalkContinue, nil
			})
			if held {
				return true
			}
		}
	}
	return false
}

// takeCellPictures takes the pictures out of a cell's words and gives their
// images; one that makes no file stays its words.
func (reader *workspaceImportMarkdownReader) takeCellPictures(parent ast.Node) []*ast.Image {
	images := []*ast.Image{}
	var next ast.Node
	for child := parent.FirstChild(); child != nil; child = next {
		next = child.NextSibling()
		switch inner := child.(type) {
		case *ast.Image:
			if _, ok := reader.databaseFile(inner); ok {
				parent.RemoveChild(parent, inner)
				images = append(images, inner)
			}
		case *ast.Emphasis, *extensionast.Strikethrough, *ast.Link:
			images = append(images, reader.takeCellPictures(inner)...)
		}
	}
	return images
}

// workspaceImportDatabaseTitleName is the name of a title column the import
// adds to a database it makes of a table.
func workspaceImportDatabaseTitleName(locale string) string {
	if locale == workspaceImportLocaleKorean {
		return "제목"
	}
	return "Title"
}
