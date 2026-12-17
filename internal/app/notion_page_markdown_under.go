package app

import "strings"

// What a block holds, written under its own lines. One that takes no blocks
// (graphLeafBlockTypes) may hold some still, put there before blocks were kept
// out of such or as it turned into one: its page shows them under it, and so
// its Markdown writes them there. Written back, they stay held by it
// (notion_page_markdown_leaf_lines.go), or come right after code and an
// equation, whose last line ends them. Left out, an agent reading the page
// never saw them (2026-12-13: a code block's).

// under writes a line and the blocks under it a few columns in: under a
// list item at once, its paragraphs as <p> tags (seen 2026-10-29), and under
// another block after a blank line, so they don't read as more of its text.
func (w *notionMarkdownWriter) under(block workspaceExportMarkdownBlock, prefix, line, in string, item bool) []string {
	w.rendered = append(w.rendered, block.ID)
	return w.withUnder(block, prefix, []string{prefix + line}, in, item)
}

// withUnder is a block's lines with the blocks it holds under them (under).
func (w *notionMarkdownWriter) withUnder(block workspaceExportMarkdownBlock, prefix string, lines []string, in string, item bool) []string {
	children := w.children[block.ID]
	if item {
		for _, child := range children {
			w.underItem[child.ID] = true
		}
	}
	inner := w.flow(children, prefix+in)
	if len(inner) == 0 {
		return lines
	}
	if !item {
		lines = append(lines, "")
	}
	return append(lines, inner...)
}

// apiUnder writes a block's line and the blocks under it.
func (w *notionMarkdownWriter) apiUnder(block workspaceExportMarkdownBlock, depth int, line string) []string {
	w.rendered = append(w.rendered, block.ID)
	return w.apiWithUnder(block, depth, strings.Repeat("\t", depth)+line)
}

// apiWithUnder is a block's lines with the blocks it holds under them, a tab
// further in.
func (w *notionMarkdownWriter) apiWithUnder(block workspaceExportMarkdownBlock, depth int, lines ...string) []string {
	return append(lines, w.apiFlow(w.children[block.ID], depth+1)...)
}
