package app

import "strconv"

// A page's columns in its Markdown: a list's as <columns> around a
// <column> each, its share of the row a ratio, and one a page holds out of
// any list as its own <column>.

func (w *notionMarkdownWriter) columns(block workspaceExportMarkdownBlock, prefix string) ([]string, bool) {
	for _, column := range w.children[block.ID] {
		if column.Type != graphBlockTypeColumn {
			return nil, false
		}
	}
	lines := []string{prefix + "<columns>"}
	w.rendered = append(w.rendered, block.ID)
	for _, column := range w.children[block.ID] {
		w.visited[column.ID] = true
		w.rendered = append(w.rendered, column.ID)
		// Its share of the row, a percentage, as Notion's ratio.
		opening := "<column>"
		if width, ok := column.Content["width"].(float64); ok && width > 0 && width < 100 {
			opening = `<column ratio="` + strconv.FormatFloat(width, 'f', -1, 64) + `">`
		}
		held := append(append([]string{prefix + opening}, w.flow(w.children[column.ID], prefix)...), prefix+"</column>")
		lines = append(lines, w.marked(column.ID, column.Type, prefix, held)...)
	}
	return append(lines, prefix+"</columns>"), true
}

// bareColumn writes a column a page holds out of any list.
func (w *notionMarkdownWriter) bareColumn(block workspaceExportMarkdownBlock, prefix string) []string {
	w.rendered = append(w.rendered, block.ID)
	opening := "<column>"
	if width, ok := block.Content["width"].(float64); ok && width > 0 && width < 100 {
		opening = `<column ratio="` + strconv.FormatFloat(width, 'f', -1, 64) + `">`
	}
	inner := w.flow(w.children[block.ID], prefix)
	if len(inner) == 0 {
		return []string{prefix + opening + "</column>"}
	}
	return append(append([]string{prefix + opening}, inner...), prefix+"</column>")
}
