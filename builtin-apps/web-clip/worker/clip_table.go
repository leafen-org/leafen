package main

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// A table becomes a table markdown reads, its first row as the head, a
// line break in a cell kept (lineBreak) and, in one of more than one column,
// a cell's blocks on lines (cellText). One of a single column is read as
// Leafen's own HTML import reads one, as a layout rather than a table: each
// row is its cell's blocks and a rule after them, an empty cell the rule
// alone (columnTable) — but in a list item or a quote, whose markdown
// reading gives such a table's cells to the item's or the quote's words, it
// stays a table.

// table writes a table.
func (writer *markdownWriter) table(node *html.Node, prefix string) {
	rows := tableRows(node)
	column := len(rows) > 0
	for _, row := range rows {
		column = column && len(row) <= 1
	}
	if column && prefix == "" && !writer.item {
		writer.columnTable(rows, prefix)
		return
	}
	width := 0
	for _, row := range rows {
		width = max(width, len(row))
	}
	lines := []string{}
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		cells := make([]string, width)
		for index, cell := range row {
			if width > 1 {
				cells[index] = tableCell(cellText(cell))
			} else {
				cells[index] = tableCell(markedLines(inlines(cell)))
			}
		}
		lines = append(lines, "| "+strings.Join(cells, " | ")+" |")
		if len(lines) == 1 {
			lines = append(lines, "|"+strings.Repeat(" --- |", width))
		}
	}
	writer.block(prefix, tableBlock, strings.Join(lines, "\n"))
}

// tableRows is a table's rows, each its cells (<td> and <th>); a table
// inside a cell keeps its own.
func tableRows(node *html.Node) [][]*html.Node {
	rows := [][]*html.Node{}
	var walk func(*html.Node)
	walk = func(at *html.Node) {
		for child := at.FirstChild; child != nil; child = child.NextSibling {
			if child.Type != html.ElementNode {
				continue
			}
			if child.DataAtom != atom.Tr {
				walk(child)
				continue
			}
			cells := []*html.Node{}
			for cell := child.FirstChild; cell != nil; cell = cell.NextSibling {
				if cell.Type == html.ElementNode && (cell.DataAtom == atom.Td || cell.DataAtom == atom.Th) {
					cells = append(cells, cell)
				}
			}
			rows = append(rows, cells)
		}
	}
	walk(node)
	return rows
}

// columnTable writes a table of one column: each row its cell's blocks
// (cellBlocks) and a rule.
func (writer *markdownWriter) columnTable(rows [][]*html.Node, prefix string) {
	for _, row := range rows {
		if len(row) == 1 {
			writer.cellBlocks(row[0], prefix)
		}
		writer.block(prefix, ruleBlock, "---")
	}
}

// cellBlocks writes a cell of a one-column table: its words, and a
// paragraph's in it, a paragraph for each text and each element among them,
// inline code a code block, a <br> between them none; its other blocks as
// they are.
func (writer *markdownWriter) cellBlocks(cell *html.Node, prefix string) {
	for child := cell.FirstChild; child != nil; child = child.NextSibling {
		switch {
		case child.Type == html.ElementNode && left[child.DataAtom]:
		case child.Type == html.ElementNode && child.DataAtom == atom.P:
			writer.cellBlocks(child, prefix)
		case child.Type == html.ElementNode && blockish[child.DataAtom]:
			writer.element(child, prefix)
		case child.Type == html.ElementNode && (child.DataAtom == atom.Code || child.DataAtom == atom.Tt):
			writer.block(prefix, codeBlock, fenced(textContent(child)))
		case child.Type == html.ElementNode && child.DataAtom == atom.Br:
		default:
			writer.block(prefix, wordsBlock, inline(child))
		}
	}
}
