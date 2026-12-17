package app

import (
	"encoding/json"
	"regexp"
	"strings"

	cjkfriendly "github.com/tats-u/goldmark-cjk-friendly/v2"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extensionast "github.com/yuin/goldmark/extension/ast"
)

// Imported Markdown is read by goldmark as CommonMark with GitHub's tables,
// strikethrough, task lists, bold, italic and strikethrough marks beside
// Korean, Chinese and Japanese words read as Notion reads them (seen
// 2026-11-29 through its API: "**1월 15일(금)**까지" bold — the CJK-friendly
// amendment to CommonMark's flanking rule, goldmark-cjk-friendly), the bare
// addresses Notion's Markdown import
// links (workspaceImportLinkify) and $…$ and $$…$$ equations
// (workspace_import_markdown_math.go), <aside> blocks
// (workspace_import_markdown_aside.go) and <br> line breaks
// (workspace_import_markdown_breaks.go), and its syntax tree becomes blocks and
// text spans directly (a block's words: workspace_import_markdown_inline.go).
// What the tree means in Leafen stays Leafen's: which
// links are kept (workspaceImportLinkTarget), page and file references, a
// lone image or file line as its own block, and the import's size bounds.
var workspaceImportMarkdown = goldmark.New(goldmark.WithExtensions(workspaceImportTables{}, cjkfriendly.CJKFriendlyEmphasisAndStrikethrough,
	extension.TaskList, workspaceImportLinkify, workspaceImportMathExtension{}, workspaceImportAsideExtension{}, workspaceImportBreakLines{}))

// workspaceImportLinkify links the bare addresses in imported Markdown's
// words that Notion's Markdown and text import links (seen 2026-11-13): a
// web address with http:// or https:// in any case, a host without a dot
// (localhost:3000) too, a mailto: address and a bare mail address, ending
// before the punctuation that ends a sentence; a www. address without a
// scheme and a bare domain stay words. An ftp:// one stays words too, as
// Leafen's links take web, mail and phone addresses only.
var workspaceImportLinkify = extension.NewLinkify(
	extension.WithLinkifyAllowedProtocols([]string{"http:", "https:", "mailto:", "HTTP:", "HTTPS:", "MAILTO:", "Http:", "Https:", "Mailto:"}),
	extension.WithLinkifyURLRegexp(regexp.MustCompile(`(?i)^(?:https?://[-a-z0-9@:%._+~#=]{1,256}(?:[/#?][-a-z0-9@:%_+.~#$!?&/=();,'">^{}\[\]`+"`"+`]*)?|mailto:[a-z0-9.!#$%&'*+/=?^_`+"`"+`{|}~-]+@[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)+)`)),
	extension.WithLinkifyWWWRegexp(regexp.MustCompile(`^www\.[^\s\S]`)),
)

type workspaceImportMarkdownReader struct {
	source []byte
	list   workspaceImportBlockList
	// locale names what the import names itself, a database's columns
	// (workspace_import_markdown_database.go).
	locale string
	// reading is how the dates in a table's cells are read when the table
	// becomes a database (workspace_import_markdown_picture_tables.go).
	reading *workspaceImportCSVReading
	// placed holds the sub-pages a document has put in place, through all
	// its parts: a sub-page named again is a mention.
	placed map[string]bool
	// named holds the sub-pages its words name inline
	// (workspace_import_field_pages.go).
	named map[string]bool
	// inlineDatabases holds the sub-pages put in place that are databases
	// to turn inline there (workspace_import_inline_databases.go).
	inlineDatabases map[string]bool
	// liftFrom is the item's or quote's first block whose words are being
	// read, and lifted the math blocks taken out of them (openingWithMath).
	liftFrom ast.Node
	lifted   *[]string
	// liftAll lifts every math block out of those words, words before it
	// or none: a list item's later paragraph's (itemLaterParts).
	liftAll bool
	// pictureFrom is a list item's first paragraph whose words are being
	// read, and pictures the images taken out of them
	// (workspace_import_markdown_item_pictures.go).
	pictureFrom ast.Node
	pictures    *[]workspaceImportPicture
	// pictureQuote takes the pictures out of a quote's first words, all
	// their paragraphs' and headings' (quotePictures).
	pictureQuote bool
}

func (reader *workspaceImportMarkdownReader) children(parent ast.Node, indent int) bool {
	for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
		if !reader.block(node, indent) {
			return false
		}
	}
	return true
}

func (reader *workspaceImportMarkdownReader) block(node ast.Node, indent int) bool {
	empty := json.RawMessage(`{}`)
	switch node := node.(type) {
	case *ast.Heading:
		// Its pictures stand after it (workspace_import_markdown_pictures.go).
		kinds := []string{graphBlockTypeHeading1, graphBlockTypeHeading2, graphBlockTypeHeading3, graphBlockTypeHeading4}
		color := reader.takeColorMark(node)
		pictures := reader.allPictures(node)
		plain, spans := reader.inline(node)
		return reader.list.add(kinds[min(max(node.Level, 1), len(kinds))-1], plain, spans, withNotionMarkdownBlockColor(empty, color), indent) &&
			reader.addPictures(pictures, indent)
	case *ast.Paragraph, *ast.TextBlock:
		reader.endParagraphAtBreak(node)
		if held, fits := reader.displayMathParagraph(node, indent); held {
			return fits
		}
		if captioned, fits := reader.caption(node, indent); captioned {
			return fits
		}
		if kind, content, linked := reader.webBlock(node); linked {
			return reader.list.add(kind, "", nil, content, indent)
		}
		if reader.pageLine(node, indent) {
			return true
		}
		if kind, content, media := reader.media(node); media {
			return reader.list.add(kind, "", nil, content, indent)
		}
		if parted, fits := reader.pictureParagraph(node, indent); parted {
			return fits
		}
		color := reader.takeColorMark(node)
		// A paragraph holding only the spaces mark is an empty one, as a
		// converted export marks its empty paragraph's line.
		blank := workspaceImportOnlyMark(node, workspaceImportSpacesMark)
		plain, spans := reader.inline(node)
		if strings.TrimSpace(plain) == "" && !blank {
			return true
		}
		if blank {
			plain, spans = "", nil
		}
		return reader.list.add(graphBlockTypeParagraph, plain, spans, withNotionMarkdownBlockColor(empty, color), indent)
	case *ast.List:
		for item := node.FirstChild(); item != nil; item = item.NextSibling() {
			if !reader.listItem(item, node.IsOrdered(), indent) {
				return false
			}
		}
		return true
	case *ast.Blockquote:
		// A quote's first block's words are its words, and its color mark its
		// color; what follows is inside it.
		color := ""
		if first, ok := node.FirstChild().(*ast.Paragraph); ok {
			color = reader.takeColorMark(first)
			reader.endParagraphAtBreak(first)
		}
		var plain string
		var spans []graphTextSpan
		var rest ast.Node
		var lifted []string
		pictures := reader.quotePictures(func() {
			lifted = reader.openingWithMath(node.FirstChild(), func() { plain, spans, rest = reader.openingWords(node.FirstChild(), true) })
		})
		if _, listed := node.FirstChild().(*ast.List); listed {
			// The words of a list end without the spaces of an item left
			// with none ("> - ![](a)" is a quote "•" holding the picture).
			plain, spans = workspaceImportSpansText(workspaceImportTrimEndSpans(workspaceImportPlainSpans(plain, spans)))
		}
		var column ast.Node
		if table, ok := node.FirstChild().(*extensionast.Table); ok {
			if plain, spans, pictures, rest = reader.tableOpening(table); workspaceImportColumnTable(table) {
				column = table
			}
		}
		if !reader.list.add(graphBlockTypeQuote, plain, spans, withNotionMarkdownBlockColor(empty, color), indent) ||
			!reader.addPictures(pictures, indent+1) || !reader.liftedEquations(lifted, indent+1) {
			return false
		}
		if rest, column = reader.columnAfterWords(rest, column); column != nil && !reader.joinColumnTable(column, indent) {
			return false
		}
		for ; rest != nil; rest = rest.NextSibling() {
			if !reader.block(rest, indent+1) {
				return false
			}
		}
		return true
	case *ast.ThematicBreak:
		return reader.list.add(graphBlockTypeDivider, "", nil, empty, indent)
	case *ast.FencedCodeBlock:
		info := ""
		if node.Info != nil {
			info = string(node.Info.Segment.Value(reader.source))
		}
		content, _ := json.Marshal(map[string]string{"language": importedCodeLanguage(info)})
		return reader.list.add(graphBlockTypeCode, reader.lines(node), nil, content, indent)
	case *ast.CodeBlock:
		content, _ := json.Marshal(map[string]string{"language": ""})
		return reader.list.add(graphBlockTypeCode, reader.lines(node), nil, content, indent)
	case *ast.HTMLBlock:
		// HTML is kept as the text it was written as.
		raw := reader.lines(node)
		if node.HasClosure() {
			raw += string(node.ClosureLine.Value(reader.source))
		}
		if raw = strings.TrimSpace(raw); raw == "" {
			return true
		}
		return reader.list.add(graphBlockTypeParagraph, raw, nil, empty, indent)
	case *extensionast.Table:
		return reader.table(node, indent)
	case *workspaceImportAside:
		return reader.aside(node, indent)
	}
	return reader.children(node, indent)
}

func (reader *workspaceImportMarkdownReader) lines(node ast.Node) string {
	return strings.TrimSuffix(string(node.Lines().Value(reader.source)), "\n")
}

// media reads a paragraph holding only an image (a web address, an uploaded
// file or one that didn't come in), drawn at the width a mark after it
// names, or a file's link into its block.
func (reader *workspaceImportMarkdownReader) media(paragraph ast.Node) (string, json.RawMessage, bool) {
	width := takeWorkspaceImportWidthMark(paragraph)
	only := paragraph.FirstChild()
	if only == nil || only.NextSibling() != nil {
		return "", nil, false
	}
	label := strings.TrimSpace(reader.plain(only))
	switch node := only.(type) {
	case *ast.Image:
		return reader.picture(node, width)
	case *ast.Link:
		fileID, uploaded := strings.CutPrefix(string(node.Destination), workspaceImportFileReference)
		if !uploaded || !workspaceImportReferenceIDPattern.MatchString(fileID) {
			return workspaceImportMissingFile(string(node.Destination), label, false)
		}
		if label == "" {
			label = "file"
		}
		return graphBlockTypeFile, workspaceImportManagedFileContent(fileID, label), true
	}
	return "", nil, false
}

// picture reads an image into its block: an uploaded file's, a web
// address's or one that didn't come in, drawn at the width a mark names.
func (reader *workspaceImportMarkdownReader) picture(node *ast.Image, width string) (string, json.RawMessage, bool) {
	label := strings.TrimSpace(reader.plain(node))
	destination := string(node.Destination)
	if fileID, uploaded := strings.CutPrefix(destination, workspaceImportFileReference); uploaded {
		if !workspaceImportReferenceIDPattern.MatchString(fileID) {
			return "", nil, false
		}
		if label == "" {
			label = "image"
		}
		content := workspaceImportManagedImageContent(fileID, label, strings.TrimSpace(string(node.Title)))
		return graphBlockTypeImage, withWorkspaceImportImageWidth(content, width), true
	}
	kind, content, image := workspaceImportImageOrMissing(destination, label)
	return kind, withWorkspaceImportImageWidth(content, width), image
}

// table is a GitHub table's block, with a header row unless its mark names
// its headers, and its rows; one of a single column without a mark is its
// cells' blocks (columnTable), one its mark makes a database that
// database (workspace_import_markdown_database.go), and one without a mark
// holding a picture a database too
// (workspace_import_markdown_picture_tables.go).
func (reader *workspaceImportMarkdownReader) table(table *extensionast.Table, indent int) bool {
	marks := workspaceImportTableHeaders(table)
	rows := [][]ast.Node{}
	width := 0
	for row := table.FirstChild(); row != nil; row = row.NextSibling() {
		cells := []ast.Node{}
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			cells = append(cells, cell)
		}
		rows = append(rows, cells)
		width = max(width, len(cells))
	}
	if width <= 1 && !marks.marked {
		return reader.columnTable(rows, indent)
	}
	if marks.database && width > 1 {
		return reader.database(rows, marks, width, indent)
	}
	if !marks.marked {
		if held, fits := reader.pictureTable(rows, width, indent); held {
			return fits
		}
	}
	// Every column and every cell's text, as Notion reads a Markdown table;
	// a table past what a row can hold refuses the import.
	width = max(width, minGraphTableWidth)
	if width > maxGraphTableWidth {
		return false
	}
	tableContent, _ := json.Marshal(graphTableBlockContent{TableWidth: width, HasColumnHeader: marks.row, HasRowHeader: marks.column})
	reader.list.blocks = append(reader.list.blocks, workspaceImportParsedBlock{Type: graphBlockTypeTable, Content: tableContent, Indent: indent})
	for _, row := range rows {
		cells := make([][]graphTextSpan, width)
		for column := range cells {
			cells[column] = []graphTextSpan{}
			if column >= len(row) {
				continue
			}
			plain, spans := reader.inline(row[column])
			if plain == "" {
				continue
			}
			if spans == nil {
				spans = []graphTextSpan{{Text: plain}}
			}
			cells[column] = spans
		}
		rowContent, _ := json.Marshal(graphTableRowBlockContent{Cells: cells})
		reader.list.blocks = append(reader.list.blocks, workspaceImportParsedBlock{Type: graphBlockTypeTableRow, Content: rowContent, Indent: indent + 1})
	}
	return true
}
