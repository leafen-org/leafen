package app

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/yuin/goldmark/ast"
)

// The inline database a table of pictures becomes
// (workspace_import_markdown_picture_tables.go), and the table of one a
// converted document brings, which htmlImportImageTables.ts writes: its first
// cell's mark is [](leafen-table:database), with "header-row" when its first
// row names the columns; its last column holds each row's pictures and the
// others its words. Its table is "Show All", in the table's order, as a ZIP's
// database's (workspaceImportZipViewName).

// workspaceImportMarkdownDatabase is what an inline database brings besides
// its block: its data source, properties and view, staged before the
// block, and its rows, staged after it.
type workspaceImportMarkdownDatabase struct {
	setup, rows []graphOperation
}

// workspaceImportDatabaseColumnName is a column's name by its number: "1열",
// "2열" …; "Column 1" … in English.
func workspaceImportDatabaseColumnName(locale string, number int) string {
	if locale == workspaceImportLocaleKorean {
		return strconv.Itoa(number) + "열"
	}
	return "Column " + strconv.Itoa(number)
}

func workspaceImportDatabaseFilesName(locale string) string {
	if locale == workspaceImportLocaleKorean {
		return "파일"
	}
	return "Files"
}

// database reads a table its mark makes an inline database into it
// (pictureDatabase).
func (reader *workspaceImportMarkdownReader) database(rows [][]ast.Node, marks workspaceImportTableMarks, width, indent int) bool {
	// As many columns as a table can hold (table).
	if width > maxGraphTableWidth {
		return false
	}
	texts := width - 1
	names, body := []string(nil), rows
	if marks.row && len(rows) > 0 {
		names, body = make([]string, texts), rows[1:]
		for column := range min(texts, len(rows[0])) {
			names[column] = reader.plain(rows[0][column])
		}
	}
	cells := make([][]pictureTableCell, len(body))
	for row := range body {
		cells[row] = make([]pictureTableCell, texts)
		for column, cell := range body[row] {
			if column < texts {
				cells[row][column].plain, cells[row][column].spans = reader.inline(cell)
			} else {
				cells[row][0].files = reader.databaseFiles(cell)
			}
		}
	}
	return reader.pictureDatabase(names, cells, texts, indent)
}

// workspaceImportDatabaseColumn is a property of an inline database a table
// becomes, its settings none when config is.
type workspaceImportDatabaseColumn struct {
	id, name, valueType string
	config              json.RawMessage
}

func newWorkspaceImportDatabaseColumn(name, valueType string) workspaceImportDatabaseColumn {
	return workspaceImportDatabaseColumn{id: security.RandomString(15), name: name, valueType: valueType, config: json.RawMessage(`{}`)}
}

// addDatabase adds the block of an inline database of these columns, in this
// order, and these rows, each its values by their column's id; false when
// the database can't be made of them.
func (reader *workspaceImportMarkdownReader) addDatabase(columns []workspaceImportDatabaseColumn, rows []map[string]graphRowValue, indent int) bool {
	dataSourceID, viewID := security.RandomString(15), security.RandomString(15)
	database := &workspaceImportMarkdownDatabase{setup: []graphOperation{{
		Kind: graphOperationKindUpsertDataSource, DataSource: &graphDataSource{ID: dataSourceID},
	}}}
	propertyIDs := make([]string, len(columns))
	for index, column := range columns {
		propertyIDs[index] = column.id
		database.setup = append(database.setup, graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
			ID: column.id, DataSourceID: dataSourceID, Type: column.valueType, Name: column.name,
			Position: workspaceImportPosition(index), Config: column.config,
		}})
	}
	rowIDs := make([]string, len(rows))
	for index, values := range rows {
		rowIDs[index] = security.RandomString(15)
		database.rows = append(database.rows, graphOperation{Kind: graphOperationKindUpsertRow, Row: &graphDatabaseRow{
			ID: rowIDs[index], DataSourceID: dataSourceID, Position: workspaceImportPosition(index), Values: values,
		}})
	}
	// The table shows its columns in the table's order and its rows in the
	// document's (importViewBase).
	settings := importViewBase(rowIDs)
	settings["propertyOrder"] = propertyIDs
	config, _ := json.Marshal(settings)
	database.setup = append(database.setup, graphOperation{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
		ID: viewID, DataSourceID: dataSourceID, Type: graphViewTypeTable,
		Name: workspaceImportZipViewName, Position: workspaceImportPosition(0), Config: config,
	}})
	content, _ := json.Marshal(map[string]string{"dataSourceId": dataSourceID, "viewId": viewID})
	staged := make([]workspaceImportStagedItem, 0, len(database.setup)+len(database.rows)+1)
	for _, operation := range append(append([]graphOperation{}, database.setup...), database.rows...) {
		staged = append(staged, stagedWorkspaceImportOperation(operation))
	}
	if normalizeWorkspaceImportCSVItems(staged) != nil {
		return false
	}
	reader.list.blocks = append(reader.list.blocks, workspaceImportParsedBlock{
		Type: graphBlockTypeInlineDatabase, Content: content, Indent: indent, Database: database,
	})
	return true
}

// workspaceImportDatabaseWords is words as a title or text column's value;
// none for a text cell holding nothing.
func workspaceImportDatabaseWords(plain string, spans []graphTextSpan, valueType string) (graphRowValue, bool) {
	if plain == "" && valueType != graphValueTypeTitle {
		return graphRowValue{}, false
	}
	bound := maxGraphTextCharacters
	if valueType == graphValueTypeTitle {
		bound = maxGraphTitleRunes
	}
	// Words past what a cell holds keep their first characters, plain.
	if within := graphTextWithin(plain, bound); within != plain || len(spans) > workspaceImportMaxBlockSpans {
		plain, spans = within, nil
	}
	encoded, _ := json.Marshal(plain)
	return graphRowValue{Type: valueType, Value: encoded, Spans: spans}, true
}

// workspaceImportDatabaseFiles is files as a files column's value; none for
// no files.
func workspaceImportDatabaseFiles(items []graphFileValueItem) (graphRowValue, bool) {
	if len(items) == 0 {
		return graphRowValue{}, false
	}
	encoded, _ := json.Marshal(items)
	return graphRowValue{Type: graphValueTypeFiles, Value: encoded}, true
}

// databaseFiles are the pictures a files cell holds, in order.
func (reader *workspaceImportMarkdownReader) databaseFiles(cell ast.Node) []graphFileValueItem {
	items := []graphFileValueItem{}
	_ = ast.Walk(cell, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		image, ok := node.(*ast.Image)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		if item, ok := reader.databaseFile(image); ok {
			items = append(items, item)
		}
		return ast.WalkSkipChildren, nil
	})
	return items
}

// databaseFile is a picture as a file of its row: an uploaded one by its
// file, named by its words or else "image", one that didn't come in by its
// name, and any other as the address it is written at, named by that
// address; none for a text color's mark and an address no file is kept at.
func (reader *workspaceImportMarkdownReader) databaseFile(image *ast.Image) (graphFileValueItem, bool) {
	address := strings.TrimSpace(reader.text(image.Destination, false))
	if strings.HasPrefix(address, workspaceImportTextColorMark) {
		return graphFileValueItem{}, false
	}
	if fileID, uploaded := strings.CutPrefix(address, workspaceImportFileReference); uploaded {
		return graphFileValueItem{
			FileID: fileID, Name: graphTextWithin(firstNonempty(strings.TrimSpace(reader.plain(image)), "image"), maxGraphExternalFileNameRunes),
			ContentType: "application/octet-stream", SHA256: strings.Repeat("0", 64),
		}, workspaceImportReferenceIDPattern.MatchString(fileID)
	}
	if encoded, missing := strings.CutPrefix(address, workspaceImportMissingFileReference); missing {
		if name, err := url.PathUnescape(encoded); err == nil {
			address = strings.TrimSpace(name)
		}
	}
	return graphFileValueItem{
		Source: graphExternalFileSource, URL: address, Name: graphTextWithin(address, maxGraphExternalFileNameRunes),
	}, validGraphStoredFileAddress(address)
}

// workspaceImportMarkdownDatabaseOperation reports whether a staged Markdown
// item's operation is one an inline database brings beside its block.
func workspaceImportMarkdownDatabaseOperation(operation *graphOperation) bool {
	if operation == nil {
		return false
	}
	switch operation.Kind {
	case graphOperationKindUpsertDataSource:
		return operation.DataSource != nil
	case graphOperationKindUpsertProperty:
		return operation.Property != nil
	case graphOperationKindUpsertView:
		return operation.View != nil
	case graphOperationKindUpsertRow:
		return operation.Row != nil
	}
	return false
}
